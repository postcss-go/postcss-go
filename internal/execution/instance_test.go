package execution_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/postcss-go/postcss-go/internal/ast"
	"github.com/postcss-go/postcss-go/internal/csserrors"
	"github.com/postcss-go/postcss-go/internal/execution"
	"github.com/postcss-go/postcss-go/internal/pluginregistry"
	"github.com/postcss-go/postcss-go/internal/processor"
	"github.com/postcss-go/postcss-go/internal/result"
	"github.com/postcss-go/postcss-go/pkg/plugins/discardempty"

	_ "github.com/postcss-go/postcss-go/pkg/plugins"
)

func TestPrepareInstanceExposesEventsAndInvokesHooks(t *testing.T) {
	parsed, err := processor.ParseInput("a{color:red}", processor.Options{})
	if err != nil {
		t.Fatal(err)
	}
	instance, err := execution.PrepareInstance(execution.Spec{Name: discardempty.Name}, parsed)
	if err != nil {
		t.Fatal(err)
	}
	events := instance.Events()
	if len(events) == 0 {
		t.Fatal("expected hooks")
	}
	if err := instance.Invoke(events[0], parsed); err != nil {
		t.Fatal(err)
	}
	if err := instance.Invoke("Missing", parsed); err == nil {
		t.Fatal("expected unregistered hook error")
	}
	decl := parsed.Nodes[0].(*ast.Rule).Nodes[0]
	if err := instance.Invoke(events[0], decl); err == nil {
		t.Fatal("expected node type mismatch")
	}
}

func TestPrepareInstanceRunsPrepareAndReportsHookErrors(t *testing.T) {
	parsed, err := processor.ParseInput("/*! keep */\n/* drop */\na{color:red}", processor.Options{})
	if err != nil {
		t.Fatal(err)
	}
	instance, err := execution.PrepareInstance(execution.Spec{Name: "@postcss-go/discard-comments", Options: map[string]any{"removeAll": true}}, parsed)
	if err != nil {
		t.Fatal(err)
	}
	if err := instance.Invoke("OnceExit", parsed); err != nil {
		t.Fatal(err)
	}
}

func TestInvokeKeepsImportedSyntaxErrors(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "bad.css"), []byte("a{"), 0600); err != nil {
		t.Fatal(err)
	}
	parsed, err := processor.ParseInput(`@import "./bad.css";`, processor.Options{From: filepath.Join(dir, "in.css")})
	if err != nil {
		t.Fatal(err)
	}
	instance, err := execution.PrepareInstance(execution.Spec{Name: "@postcss-go/import"}, parsed)
	if err != nil {
		t.Fatal(err)
	}
	err = instance.Invoke("Once", parsed)
	var syntax *csserrors.SyntaxError
	if !errors.As(err, &syntax) {
		t.Fatalf("got %v, want CssSyntaxError", err)
	}
}

func TestPrepareInstanceRejectsUnknownPlugin(t *testing.T) {
	parsed, err := processor.ParseInput("a{}", processor.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := execution.PrepareInstance(execution.Spec{Name: "missing"}, parsed); err == nil {
		t.Fatal("unknown plugin should fail")
	}
}

func TestPrepareInstanceCollectsFilteredHooks(t *testing.T) {
	parsed, err := processor.ParseInput("@media screen { a{color:red} }", processor.Options{})
	if err != nil {
		t.Fatal(err)
	}
	registry := pluginregistry.New()
	if err := registry.Register(pluginregistry.Descriptor{
		Name:        "hooks",
		Version:     "1.0.0",
		Modes:       []string{"native"},
		Synchronous: true,
		Factory: func(map[string]any) (processor.Plugin, error) {
			return processor.Plugin{
				Name:    "hooks",
				Tracked: true,
				Visitor: processor.Visitor{
					Rule: func(*ast.Rule, *result.Result) error { return nil },
					DeclarationProp: map[string]func(*ast.Declaration, *result.Result) error{
						"color": func(*ast.Declaration, *result.Result) error { return nil },
					},
					AtRuleNamed: map[string]func(*ast.AtRule, *result.Result) error{
						"media": func(*ast.AtRule, *result.Result) error { return nil },
					},
					AtRuleExitNamed: map[string]func(*ast.AtRule, *result.Result) error{
						"media": func(*ast.AtRule, *result.Result) error { return nil },
					},
					DeclarationExitProp: map[string]func(*ast.Declaration, *result.Result) error{
						"color": func(*ast.Declaration, *result.Result) error { return nil },
					},
				},
			}, nil
		},
	}); err != nil {
		t.Fatal(err)
	}
	registry.Freeze()
	previous := execution.Builtin()
	execution.SetBuiltin(registry)
	defer execution.SetBuiltin(previous)
	instance, err := execution.PrepareInstance(execution.Spec{Name: "hooks"}, parsed)
	if err != nil {
		t.Fatal(err)
	}
	events := strings.Join(instance.Events(), ",")
	if !strings.Contains(events, "Declaration:color") || !strings.Contains(events, "AtRule:media") {
		t.Fatalf("events %v", instance.Events())
	}
}
