package execution

import (
	"errors"
	"reflect"
	"testing"

	"github.com/postcss-go/postcss-go/internal/ast"
	"github.com/postcss-go/postcss-go/internal/pluginregistry"
	"github.com/postcss-go/postcss-go/internal/processor"
	"github.com/postcss-go/postcss-go/internal/result"
)

func TestPrepareInstanceErrorAndGuardPaths(t *testing.T) {
	parsed, err := processor.ParseInput("a{color:red}", processor.Options{})
	if err != nil {
		t.Fatal(err)
	}
	previous := Builtin()
	defer SetBuiltin(previous)

	registry := pluginregistry.New()
	if err := registry.Register(pluginregistry.Descriptor{
		Name: "prepare-panic", Version: "1", Modes: []string{"native"}, Synchronous: true,
		Factory: func(map[string]any) (processor.Plugin, error) {
			return processor.Plugin{Prepare: func(*result.Result) processor.Visitor { panic("prepare") }}, nil
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(pluginregistry.Descriptor{
		Name: "factory-fail", Version: "1", Modes: []string{"native"}, Synchronous: true,
		Factory: func(map[string]any) (processor.Plugin, error) {
			return processor.Plugin{}, errors.New("factory")
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(pluginregistry.Descriptor{
		Name: "mixed", Version: "1", Modes: []string{"native"}, Synchronous: true,
		Factory: func(map[string]any) (processor.Plugin, error) {
			return processor.Plugin{Visitor: processor.Visitor{
				Rule: func(*ast.Rule, *result.Result) error { return nil },
			}}, nil
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(pluginregistry.Descriptor{
		Name: "nil-map", Version: "1", Modes: []string{"native"}, Synchronous: true,
		Factory: func(map[string]any) (processor.Plugin, error) {
			return processor.Plugin{Tracked: true, Visitor: processor.Visitor{
				DeclarationProp: map[string]func(*ast.Declaration, *result.Result) error{"color": nil},
				AtRuleNamed:     map[string]func(*ast.AtRule, *result.Result) error{"media": nil},
			}}, nil
		},
	}); err != nil {
		t.Fatal(err)
	}
	registry.Freeze()
	SetBuiltin(registry)

	if _, err := PrepareInstance(Spec{Name: "prepare-panic"}, parsed); err == nil {
		t.Fatal("prepare panic")
	}
	if _, err := PrepareInstance(Spec{Name: "factory-fail"}, parsed); err == nil {
		t.Fatal("factory fail")
	}
	if _, err := PrepareInstance(Spec{Name: "mixed"}, parsed); err == nil {
		t.Fatal("untracked mixed hooks")
	}
	instance, err := PrepareInstance(Spec{Name: "nil-map"}, parsed)
	if err != nil {
		t.Fatal(err)
	}
	if len(instance.Events()) != 0 {
		t.Fatalf("nil map hooks %v", instance.Events())
	}

	failing := &Instance{
		Plugin: processor.Plugin{Name: "invoke"},
		Result: &result.Result{Root: parsed},
		hooks: map[string]reflect.Value{
			"Rule": reflect.ValueOf(func(*ast.Rule, *result.Result) error { return errors.New("rule") }),
			"Root": reflect.ValueOf(func(*ast.Root, *result.Result) error { panic("root") }),
			"Once": reflect.ValueOf(func(*ast.Root, *result.Result) error {
				return NewError(CodePluginExecutionFailed, "already")
			}),
			"Boom": reflect.ValueOf(func(*ast.Root, *result.Result) error { panic(NewError(CodeNativePanic, "typed")) }),
		},
	}
	rule := parsed.Nodes[0].(*ast.Rule)
	if err := failing.Invoke("Rule", rule); err == nil {
		t.Fatal("hook error")
	}
	if err := failing.Invoke("Root", parsed); err == nil {
		t.Fatal("hook panic")
	}
	if err := failing.Invoke("Once", parsed); err == nil {
		t.Fatal("structured hook error")
	}
	if err := failing.Invoke("Boom", parsed); err == nil {
		t.Fatal("typed panic")
	}
}
