package asthandle

import (
	"github.com/postcss-go/postcss-go/internal/ast"
	"testing"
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
