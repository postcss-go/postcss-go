package asthandle

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/postcss-go/postcss-go/internal/ast"
	"github.com/postcss-go/postcss-go/pkg/plugins/discardempty"
)

func TestNativeTrackedJournal(t *testing.T) {
	s, _, err := Parse("a{color:red}b{color:blue}")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	root, _ := s.lookup(s.root)
	rule := root.(*ast.Root).Nodes[0].(*ast.Rule)
	decl := rule.Nodes[0].(*ast.Declaration)
	changed, err := s.captureNative(true, func() error {
		decl.Value = "green"
		ast.MarkDirty(decl)
		rule.Append(ast.NewDeclaration("width", "1px"))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(changed) != 4 {
		t.Fatalf("changed %v, want root/rule/decl/new child", changed)
	}
	if s.Identity(rule.Nodes[1]) == 0 {
		t.Fatal("new child not interned")
	}
	changed, err = s.captureNative(true, func() error { return nil })
	if err != nil || len(changed) != 0 {
		t.Fatalf("no-op: %v %v", changed, err)
	}
	clone := rule.Clone().(*ast.Rule)
	changed, err = s.captureNative(true, func() error { ast.MarkDirty(clone); return nil })
	if err != nil || len(changed) != 0 {
		t.Fatal("clone inherited observer")
	}
	s.Close()
	ast.MarkDirty(decl) // retained nodes must not call into a closed session
}

func TestNativePluginQueryLifecycle(t *testing.T) {
	s, root, err := Parse("a{} b{color:red}")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	if _, err := s.Query(root, "nativePlugin", `{`); err == nil {
		t.Fatal("invalid json should fail")
	}
	if _, err := s.Query(root, "nativePlugin", `{"action":"validate","specs":[{"name":"missing"}]}`); err == nil {
		t.Fatal("unknown plugin should fail validation")
	}
	if _, err := s.Query(root, "nativePlugin", `{"action":"validate","specs":[{"name":"@postcss-go/discard-empty"}]}`); err != nil {
		t.Fatal(err)
	}

	prepared, err := s.Query(root, "nativePlugin", `{"action":"prepare","spec":{"name":"`+discardempty.Name+`"}}`)
	if err != nil {
		t.Fatal(err)
	}
	var payload struct {
		ID     uint32   `json:"id"`
		Events []string `json:"events"`
	}
	if err := json.Unmarshal([]byte(prepared), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.ID == 0 || len(payload.Events) == 0 {
		t.Fatalf("prepare payload %s", prepared)
	}
	event := payload.Events[0]
	invoked, err := s.Query(root, "nativePlugin", `{"action":"invoke","id":`+itoa(payload.ID)+`,"event":"`+event+`"}`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(invoked, "changed") && invoked == "" {
		t.Fatal(invoked)
	}
	if _, err := s.Query(root, "nativePlugin", `{"action":"invoke","id":999,"event":"`+event+`"}`); err == nil {
		t.Fatal("invalid instance should fail")
	}
	if _, err := s.Query(root, "nativePlugin", `{"action":"release","id":`+itoa(payload.ID)+`}`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Query(root, "nativePlugin", `{"action":"nope"}`); err == nil {
		t.Fatal("unknown action should fail")
	}

	ruleHandle := s.Identity(mustLookup(t, s, root).(*ast.Root).Nodes[0])
	if _, err := s.Query(ruleHandle, "nativePlugin", `{"action":"prepare","spec":{"name":"`+discardempty.Name+`"}}`); err == nil {
		t.Fatal("prepare requires a root")
	}
	if _, err := s.Query(root, "nativePlugin", `{"action":"prepare","spec":{"name":"missing"}}`); err == nil {
		t.Fatal("prepare unknown plugin")
	}
	prepared, err = s.Query(root, "nativePlugin", `{"action":"prepare","spec":{"name":"`+discardempty.Name+`"}}`)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(prepared), &payload); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Query(root, "nativePlugin", `{"action":"invoke","id":`+itoa(payload.ID)+`,"event":"Missing"}`); err == nil {
		t.Fatal("invoke missing event")
	}
}

func TestNativePluginCaptureFailures(t *testing.T) {
	s, root, err := Parse("a{color:red}")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.nextPlugin = ^uint32(0)
	if _, err := s.Query(root, "nativePlugin", `{"action":"prepare","spec":{"name":"`+discardempty.Name+`"}}`); err == nil {
		t.Fatal("plugin ids exhausted")
	}

	closed, closedRoot, err := Parse("a{}")
	if err != nil {
		t.Fatal(err)
	}
	closed.Close()
	if _, err := closed.captureNative(false, func() error { return nil }); err == nil {
		t.Fatal("closed legacy capture")
	}
	_ = closedRoot

	live, liveRoot, err := Parse("a{color:red}")
	if err != nil {
		t.Fatal(err)
	}
	defer live.Close()
	live.slots[0] = slotRecord{live: true, node: mustLookup(t, live, liveRoot)}
	if _, err := live.captureNative(false, func() error { return nil }); err == nil {
		t.Fatal("invalid snapshot handle")
	}
	delete(live.slots, 0)
	rec := live.slots[uint32(liveRoot)]
	rec.live = false
	live.slots[uint32(liveRoot)] = rec
	if _, err := live.captureNative(false, func() error { return nil }); err == nil {
		t.Fatal("stale root capture")
	}
	rec.live = true
	live.slots[uint32(liveRoot)] = rec
	if _, err := live.captureNative(false, func() error {
		mustLookup(t, live, liveRoot).(*ast.Root).Append(ast.NewRule("c"))
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	dead, deadRoot, err := Parse("a{} b{}")
	if err != nil {
		t.Fatal(err)
	}
	defer dead.Close()
	rule := mustLookup(t, dead, deadRoot).(*ast.Root).Nodes[0]
	ruleID := dead.Identity(rule)
	deadRec := dead.slots[uint32(ruleID)]
	deadRec.live = false
	dead.slots[uint32(ruleID)] = deadRec
	if _, err := dead.captureNative(false, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := dead.captureNative(false, func() error {
		dead.slots[0] = slotRecord{live: true, node: mustLookup(t, dead, deadRoot)}
		return nil
	}); err == nil {
		t.Fatal("invalid live snapshot handle")
	}
	delete(dead.slots, 0)
	live.nextNode = ^uint32(0)
	if _, err := live.captureNative(false, func() error {
		mustLookup(t, live, liveRoot).(*ast.Root).Append(ast.NewRule("d"))
		return nil
	}); err == nil {
		t.Fatal("legacy intern exhausted")
	}

	tracked, trackedRoot, err := Parse("a{}")
	if err != nil {
		t.Fatal(err)
	}
	defer tracked.Close()
	tracked.nextNode = ^uint32(0)
	if _, err := tracked.captureNative(true, func() error {
		node, _ := tracked.lookup(trackedRoot)
		rootNode := node.(*ast.Root)
		rootNode.Append(ast.NewRule("b"))
		ast.MarkDirty(rootNode)
		return nil
	}); err == nil {
		t.Fatal("intern exhausted")
	}
}

func TestCaptureNativeLegacySnapshotDiff(t *testing.T) {
	s, _, err := Parse("a{color:red}")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	root, _ := s.lookup(s.root)
	decl := root.(*ast.Root).Nodes[0].(*ast.Rule).Nodes[0].(*ast.Declaration)
	changed, err := s.captureNative(false, func() error {
		decl.Value = "blue"
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(changed) == 0 {
		t.Fatal("legacy capture should report changed handles")
	}
	if _, err := s.captureNative(false, func() error { return errSentinel }); err == nil {
		t.Fatal("capture should surface callback errors")
	}
}

var errSentinel = errString("boom")

type errString string

func (e errString) Error() string { return string(e) }

func mustLookup(t *testing.T, s *Session, handle Handle) ast.Node {
	t.Helper()
	node, err := s.lookup(handle)
	if err != nil {
		t.Fatal(err)
	}
	return node
}

func itoa(v uint32) string {
	if v == 0 {
		return "0"
	}
	digits := []byte{}
	for v > 0 {
		digits = append([]byte{byte('0' + v%10)}, digits...)
		v /= 10
	}
	return string(digits)
}
