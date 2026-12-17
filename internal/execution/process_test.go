package execution_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/postcss-go/postcss-go/internal/ast"
	"github.com/postcss-go/postcss-go/internal/csserrors"
	"github.com/postcss-go/postcss-go/internal/execution"
	"github.com/postcss-go/postcss-go/internal/pluginregistry"
	"github.com/postcss-go/postcss-go/internal/processor"
	"github.com/postcss-go/postcss-go/internal/result"
	"github.com/postcss-go/postcss-go/pkg/plugins/discardcomments"
	"github.com/postcss-go/postcss-go/pkg/plugins/discardempty"

	_ "github.com/postcss-go/postcss-go/pkg/plugins"
)

func TestCompileRejectsUnknownVersionModeAndOptionsBeforePrepare(t *testing.T) {
	prepared := 0
	registry := pluginregistry.New()
	if err := registry.Register(pluginregistry.Descriptor{
		Name:        "demo",
		Version:     "1.2.3",
		Modes:       []string{"native"},
		Synchronous: true,
		Options:     []pluginregistry.OptionField{{Name: "flag", Kind: pluginregistry.OptionBool}},
		Factory: func(map[string]any) (processor.Plugin, error) {
			return processor.Plugin{
				Name: "demo",
				Prepare: func(*result.Result) processor.Visitor {
					prepared++
					return processor.Visitor{}
				},
			}, nil
		},
	}); err != nil {
		t.Fatal(err)
	}
	registry.Freeze()

	cases := []execution.Spec{
		{Name: "missing"},
		{Name: "demo", Version: "9.9.9"},
		{Name: "demo", Options: map[string]any{"nope": true}},
		{Name: "demo", Options: map[string]any{"flag": "yes"}},
	}
	for _, spec := range cases {
		if _, err := execution.Compile(registry, execution.ModeNative, []execution.Spec{spec}); err == nil {
			t.Fatalf("expected validation error for %#v", spec)
		}
	}
	if _, err := execution.Compile(registry, execution.ModeCompat, nil); err == nil {
		t.Fatal("compat should be rejected")
	}
	if _, err := execution.Compile(registry, execution.ModeStaged, nil); err == nil {
		t.Fatal("staged should be rejected")
	}
	if prepared != 0 {
		t.Fatalf("validation called Prepare %d times", prepared)
	}
}

func TestProcessAttributesPluginFailureAndPanic(t *testing.T) {
	registry := pluginregistry.New()
	if err := registry.Register(pluginregistry.Descriptor{
		Name:        "boom",
		Version:     "1.0.0",
		Modes:       []string{"native"},
		Synchronous: true,
		Factory: func(map[string]any) (processor.Plugin, error) {
			return processor.Plugin{
				Visitor: processor.Visitor{
					OnceExit: func(*ast.Root, *result.Result) error {
						return errors.New("nope")
					},
				},
			}, nil
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(pluginregistry.Descriptor{
		Name:        "panic",
		Version:     "1.0.0",
		Modes:       []string{"native"},
		Synchronous: true,
		Factory: func(map[string]any) (processor.Plugin, error) {
			return processor.Plugin{
				Visitor: processor.Visitor{
					Once: func(*ast.Root, *result.Result) error {
						panic("explode")
					},
				},
			}, nil
		},
	}); err != nil {
		t.Fatal(err)
	}
	registry.Freeze()

	_, err := execution.Process(registry, "a{}", []execution.Spec{{Name: "boom"}}, processor.Options{})
	var executionErr *execution.Error
	if !errors.As(err, &executionErr) || executionErr.Code != execution.CodePluginExecutionFailed || executionErr.Plugin != "boom" || executionErr.Event != "OnceExit" {
		t.Fatalf("plugin failure = %#v", err)
	}

	_, err = execution.Process(registry, "a{}", []execution.Spec{{Name: "panic"}}, processor.Options{})
	if !errors.As(err, &executionErr) || executionErr.Code != execution.CodeNativePanic || executionErr.Plugin != "panic" {
		t.Fatalf("panic = %#v", err)
	}
}

func TestProcessKeepsSyntaxErrors(t *testing.T) {
	_, err := execution.Process(execution.Builtin(), "a {", []execution.Spec{{Name: discardempty.Name}}, processor.Options{})
	var syntax *csserrors.SyntaxError
	if !errors.As(err, &syntax) {
		t.Fatalf("expected css syntax error, got %v", err)
	}
	var executionErr *execution.Error
	if errors.As(err, &executionErr) {
		t.Fatal("syntax error was rewritten as a native plugin error")
	}
}

func TestBuiltinP1ChainMatchesDirectPlugins(t *testing.T) {
	css := "/*! keep */\n/* drop */\na { color: red; }\nb { }\n@media screen { }\n"
	direct, err := processor.New(
		discardcomments.Plugin(discardcomments.Options{}),
		discardempty.Plugin(),
	).Process(css, processor.Options{From: "in.css"})
	if err != nil {
		t.Fatal(err)
	}
	native, err := execution.Process(execution.Builtin(), css, []execution.Spec{
		{Name: discardcomments.Name, Version: discardcomments.Version},
		{Name: discardempty.Name},
	}, processor.Options{From: "in.css"})
	if err != nil {
		t.Fatal(err)
	}
	if native.CSS != direct.CSS {
		t.Fatalf("native css\n%s\ndirect css\n%s", native.CSS, direct.CSS)
	}
	if native.Diagnostics.Mode != "native" {
		t.Fatalf("diagnostics = %#v", native.Diagnostics)
	}
	if strings.Contains(native.CSS, "drop") || strings.Contains(native.CSS, "b {") {
		t.Fatalf("plugins did not run: %q", native.CSS)
	}
}

func TestEmptyNativePlanPreservesCSS(t *testing.T) {
	css := "/* keep */ a { color: red; }"
	output, err := execution.Process(execution.Builtin(), css, nil, processor.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if output.CSS != css {
		t.Fatalf("empty native plan should keep no-work css, got %q", output.CSS)
	}
	if output.Diagnostics.Mode != "native" || len(output.Diagnostics.Plugins) != 0 {
		t.Fatalf("diagnostics = %#v", output.Diagnostics)
	}
}

func TestAsyncPluginIsRejected(t *testing.T) {
	registry := pluginregistry.New()
	if err := registry.Register(pluginregistry.Descriptor{
		Name:        "later",
		Version:     "1.0.0",
		Modes:       []string{"native"},
		Synchronous: false,
		Factory: func(map[string]any) (processor.Plugin, error) {
			return processor.Plugin{}, nil
		},
	}); err != nil {
		t.Fatal(err)
	}
	_, err := execution.Compile(registry, execution.ModeNative, []execution.Spec{{Name: "later"}})
	var executionErr *execution.Error
	if !errors.As(err, &executionErr) || executionErr.Code != execution.CodeAsyncPluginInSyncProcess {
		t.Fatalf("async plugin error = %#v", err)
	}
}
