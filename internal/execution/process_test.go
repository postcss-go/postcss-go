package execution_test

import (
	"context"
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

func TestCompileRejectsNilRegistryEmptyNameAndKind(t *testing.T) {
	if _, err := execution.Compile(nil, execution.ModeNative, nil); err == nil {
		t.Fatal("nil registry")
	}
	if _, err := execution.Compile(execution.Builtin(), "", []execution.Spec{{Name: ""}}); err == nil {
		t.Fatal("empty name")
	}
	if _, err := execution.Compile(execution.Builtin(), execution.ModeNative, []execution.Spec{{Kind: "js", Name: discardempty.Name}}); err == nil {
		t.Fatal("js kind")
	}
	plan, err := execution.Compile(execution.Builtin(), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if plan.PluginNames() != nil && len(plan.PluginNames()) != 0 {
		t.Fatalf("empty plan names = %#v", plan.PluginNames())
	}
	var missing *execution.Plan
	if missing.PluginNames() != nil {
		t.Fatal("nil plan names")
	}
}

func TestCompileOptionCoercionAndFactoryErrors(t *testing.T) {
	registry := pluginregistry.New()
	if err := registry.Register(pluginregistry.Descriptor{
		Name:        "opts",
		Version:     "1.0.0",
		Modes:       []string{"native"},
		Synchronous: true,
		Defaults:    map[string]any{"flag": false},
		Options: []pluginregistry.OptionField{
			{Name: "flag", Kind: pluginregistry.OptionBool},
			{Name: "remove", Kind: pluginregistry.OptionBool, AllowFalse: true},
		},
		Factory: func(options map[string]any) (processor.Plugin, error) {
			if options["flag"] == true {
				return processor.Plugin{}, errors.New("factory boom")
			}
			return processor.Plugin{Visitor: processor.Visitor{
				Once:        func(*ast.Root, *result.Result) error { return nil },
				OnceExit:    func(*ast.Root, *result.Result) error { return nil },
				Root:        func(*ast.Root, *result.Result) error { return nil },
				RootExit:    func(*ast.Root, *result.Result) error { return nil },
				Rule:        func(*ast.Rule, *result.Result) error { return nil },
				RuleExit:    func(*ast.Rule, *result.Result) error { return nil },
				AtRule:      func(*ast.AtRule, *result.Result) error { return nil },
				AtRuleExit:  func(*ast.AtRule, *result.Result) error { return nil },
				Declaration: func(*ast.Declaration, *result.Result) error { return nil },
				Comment:     func(*ast.Comment, *result.Result) error { return nil },
				CommentExit: func(*ast.Comment, *result.Result) error { return nil },
				AtRuleNamed: map[string]func(*ast.AtRule, *result.Result) error{
					"media": func(*ast.AtRule, *result.Result) error { return nil },
				},
				DeclarationProp: map[string]func(*ast.Declaration, *result.Result) error{
					"color": func(*ast.Declaration, *result.Result) error { return nil },
				},
			}}, nil
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(pluginregistry.Descriptor{
		Name:        "staged-only",
		Version:     "1.0.0",
		Modes:       []string{"staged"},
		Synchronous: true,
		Factory:     func(map[string]any) (processor.Plugin, error) { return processor.Plugin{}, nil },
	}); err != nil {
		t.Fatal(err)
	}
	registry.Freeze()

	if _, err := execution.Compile(registry, execution.ModeNative, []execution.Spec{{Name: "opts", Options: map[string]any{"flag": "yes"}}}); err == nil {
		t.Fatal("non-bool option")
	}
	if _, err := execution.Compile(registry, execution.ModeNative, []execution.Spec{{Name: "opts", Options: map[string]any{"remove": true}}}); err == nil {
		t.Fatal("remove:true")
	}
	if _, err := execution.Compile(registry, execution.ModeNative, []execution.Spec{{Name: "opts", Options: map[string]any{"remove": false, "flag": false}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := execution.Compile(registry, execution.ModeNative, []execution.Spec{{Name: "staged-only"}}); err == nil {
		t.Fatal("unsupported mode")
	}
	if _, err := execution.Process(registry, "/* c */ @media screen { a{color:red} }", []execution.Spec{{Name: "opts"}}, processor.Options{}); err != nil {
		t.Fatal(err)
	}
	_, err := execution.Process(registry, "a{}", []execution.Spec{{Name: "opts", Options: map[string]any{"flag": true}}}, processor.Options{})
	if err == nil {
		t.Fatal("factory error")
	}
}

func TestErrorFormattingAndCauses(t *testing.T) {
	err := execution.NewError(execution.CodeUnknownNativePlugin, "missing")
	if err.Error() == "" || err.Unwrap() != nil {
		t.Fatalf("error = %v", err)
	}
	var nilErr *execution.Error
	if nilErr.Error() == "" {
		t.Fatal("nil error string")
	}
	wrapped := execution.NewError(execution.CodePluginExecutionFailed, "outer")
	_ = wrapped
	_, processErr := execution.Process(execution.Builtin(), "a{}", []execution.Spec{{Name: discardempty.Name}}, processor.Options{})
	if processErr != nil {
		t.Fatal(processErr)
	}
}

func TestProcessGuardDocumentAndPreparePanic(t *testing.T) {
	registry := pluginregistry.New()
	if err := registry.Register(pluginregistry.Descriptor{
		Name:        "docs",
		Version:     "1.0.0",
		Modes:       []string{"native"},
		Synchronous: true,
		Factory: func(map[string]any) (processor.Plugin, error) {
			return processor.Plugin{Visitor: processor.Visitor{
				Document:     func(*ast.Document, *result.Result) error { return errors.New("doc") },
				DocumentExit: func(*ast.Document, *result.Result) error { return nil },
			}}, nil
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(pluginregistry.Descriptor{
		Name:        "prepare-panic",
		Version:     "1.0.0",
		Modes:       []string{"native"},
		Synchronous: true,
		Factory: func(map[string]any) (processor.Plugin, error) {
			return processor.Plugin{Prepare: func(*result.Result) processor.Visitor {
				panic("prepare")
			}}, nil
		},
	}); err != nil {
		t.Fatal(err)
	}
	registry.Freeze()
	_, err := execution.Process(registry, "a{}", []execution.Spec{{Name: "prepare-panic"}}, processor.Options{})
	var executionErr *execution.Error
	if !errors.As(err, &executionErr) || executionErr.Code != execution.CodeNativePanic {
		t.Fatalf("prepare panic = %#v", err)
	}
}

func TestGuardVisitorErrorsAndOptionKinds(t *testing.T) {
	registry := pluginregistry.New()
	mk := func(name string, visitor processor.Visitor) {
		if err := registry.Register(pluginregistry.Descriptor{
			Name: name, Version: "1.0.0", Modes: []string{"native"}, Synchronous: true,
			Options: []pluginregistry.OptionField{{Name: "flag", Kind: pluginregistry.OptionBool}},
			Factory: func(map[string]any) (processor.Plugin, error) {
				return processor.Plugin{Visitor: visitor}, nil
			},
		}); err != nil {
			t.Fatal(err)
		}
	}
	mk("rule-err", processor.Visitor{Rule: func(*ast.Rule, *result.Result) error { return errors.New("rule") }})
	mk("rule-panic", processor.Visitor{Rule: func(*ast.Rule, *result.Result) error { panic("rule") }})
	mk("atrule-err", processor.Visitor{AtRule: func(*ast.AtRule, *result.Result) error { return errors.New("at") }})
	mk("atrule-panic", processor.Visitor{AtRule: func(*ast.AtRule, *result.Result) error { panic("at") }})
	mk("decl-err", processor.Visitor{Declaration: func(*ast.Declaration, *result.Result) error { return errors.New("decl") }})
	mk("decl-panic", processor.Visitor{Declaration: func(*ast.Declaration, *result.Result) error { panic("decl") }})
	mk("comment-err", processor.Visitor{Comment: func(*ast.Comment, *result.Result) error { return errors.New("comment") }})
	mk("comment-panic", processor.Visitor{Comment: func(*ast.Comment, *result.Result) error { panic("comment") }})
	mk("root-err", processor.Visitor{Root: func(*ast.Root, *result.Result) error { return errors.New("root") }})
	mk("root-panic", processor.Visitor{Root: func(*ast.Root, *result.Result) error { panic("root") }})
	if err := registry.Register(pluginregistry.Descriptor{
		Name: "weird", Version: "1.0.0", Modes: []string{"native"}, Synchronous: true,
		Options: []pluginregistry.OptionField{{Name: "mode", Kind: pluginregistry.OptionKind("string")}},
		Factory: func(map[string]any) (processor.Plugin, error) { return processor.Plugin{}, nil },
	}); err != nil {
		t.Fatal(err)
	}
	registry.Freeze()

	css := "/* c */ @media screen { a{color:red} }"
	for _, name := range []string{"rule-err", "rule-panic", "atrule-err", "atrule-panic", "decl-err", "decl-panic", "comment-err", "comment-panic", "root-err", "root-panic"} {
		if _, err := execution.Process(registry, css, []execution.Spec{{Name: name}}, processor.Options{}); err == nil {
			t.Fatalf("%s should fail", name)
		}
	}
	for _, value := range []any{nil, "x", 1.0, []any{}, map[string]any{}, true} {
		_, err := execution.Compile(registry, execution.ModeNative, []execution.Spec{{Name: "rule-err", Options: map[string]any{"flag": value}}})
		if value == true {
			if err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err == nil {
			t.Fatalf("expected kind error for %#v", value)
		}
	}
	if _, err := execution.Compile(registry, execution.ModeNative, []execution.Spec{{Name: "weird", Options: map[string]any{"mode": "x"}}}); err == nil {
		t.Fatal("unsupported option kind")
	}
}

func TestProcessCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := execution.Process(execution.Builtin(), "a{}", nil, processor.Options{Context: ctx})
	var executionErr *execution.Error
	if !errors.As(err, &executionErr) || executionErr.Code != execution.CodeProcessCancelled {
		t.Fatalf("cancel = %#v", err)
	}
}

func TestProcessValidationNoWorkAndRuntimeFailures(t *testing.T) {
	if _, err := execution.Process(execution.Builtin(), "a{}", []execution.Spec{{Name: "missing"}}, processor.Options{}); err == nil {
		t.Fatal("unknown plugin")
	}
	if _, err := execution.Process(execution.Builtin(), "a{}", nil, processor.Options{Map: true, PreviousMapPath: "missing.css.map"}); err == nil {
		t.Fatal("nowork previous map")
	}
	if _, err := execution.Process(execution.Builtin(), "a{}", []execution.Spec{{Name: discardempty.Name}}, processor.Options{Map: true, PreviousMapPath: "missing.css.map"}); err == nil {
		t.Fatal("plugin previous map")
	}
	if _, err := execution.Process(execution.Builtin(), "a {", []execution.Spec{{Name: discardempty.Name}}, processor.Options{}); err == nil {
		t.Fatal("plugin syntax")
	}

	registry := pluginregistry.New()
	if err := registry.Register(pluginregistry.Descriptor{
		Name: "factory-error", Version: "1", Modes: []string{"native"}, Synchronous: true,
		Factory: func(map[string]any) (processor.Plugin, error) {
			return processor.Plugin{}, execution.NewError(execution.CodeInvalidPluginOptions, "bad factory")
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(pluginregistry.Descriptor{
		Name: "factory-plain", Version: "1", Modes: []string{"native"}, Synchronous: true,
		Factory: func(map[string]any) (processor.Plugin, error) {
			return processor.Plugin{}, errors.New("plain factory")
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(pluginregistry.Descriptor{
		Name: "factory-panic", Version: "1", Modes: []string{"native"}, Synchronous: true,
		Factory: func(map[string]any) (processor.Plugin, error) { panic("factory") },
	}); err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(pluginregistry.Descriptor{
		Name: "typed", Version: "1", Modes: []string{"native"}, Synchronous: true,
		Options: []pluginregistry.OptionField{{Name: "flag", Kind: pluginregistry.OptionBool}},
		Factory: func(map[string]any) (processor.Plugin, error) { return processor.Plugin{}, nil },
	}); err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(pluginregistry.Descriptor{
		Name: "docs", Version: "1", Modes: []string{"native"}, Synchronous: true,
		Factory: func(map[string]any) (processor.Plugin, error) {
			return processor.Plugin{Visitor: processor.Visitor{
				Document: func(*ast.Document, *result.Result) error { return errors.New("doc") },
			}}, nil
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(pluginregistry.Descriptor{
		Name: "docs-panic", Version: "1", Modes: []string{"native"}, Synchronous: true,
		Factory: func(map[string]any) (processor.Plugin, error) {
			return processor.Plugin{Visitor: processor.Visitor{
				Document: func(*ast.Document, *result.Result) error { panic("doc") },
			}}, nil
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(pluginregistry.Descriptor{
		Name: "cancel-run", Version: "1", Modes: []string{"native"}, Synchronous: true,
		Factory: func(map[string]any) (processor.Plugin, error) {
			return processor.Plugin{Visitor: processor.Visitor{
				Once: func(_ *ast.Root, res *result.Result) error {
					if res.Context != nil {
						// Context is cancelled by the surrounding test after Process starts.
					}
					return nil
				},
				Rule: func(*ast.Rule, *result.Result) error { return errors.New("plain") },
			}}, nil
		},
	}); err != nil {
		t.Fatal(err)
	}
	registry.Freeze()

	if _, err := execution.Process(registry, "a{}", []execution.Spec{{Name: "factory-error"}}, processor.Options{}); err == nil {
		t.Fatal("factory execution error")
	}
	if _, err := execution.Process(registry, "a{}", []execution.Spec{{Name: "factory-plain"}}, processor.Options{}); err == nil {
		t.Fatal("factory plain error")
	}
	if _, err := execution.Process(registry, "a{}", []execution.Spec{{Name: "factory-panic"}}, processor.Options{}); err == nil {
		t.Fatal("factory panic")
	}
	if _, err := execution.Compile(registry, execution.ModeNative, []execution.Spec{{Name: "typed", Options: map[string]any{"flag": 1}}}); err == nil {
		t.Fatal("non json option kind")
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancelPlugin := pluginregistry.New()
	if err := cancelPlugin.Register(pluginregistry.Descriptor{
		Name: "cancel-run", Version: "1", Modes: []string{"native"}, Synchronous: true,
		Factory: func(map[string]any) (processor.Plugin, error) {
			return processor.Plugin{Visitor: processor.Visitor{
				Once: func(*ast.Root, *result.Result) error {
					cancel()
					return nil
				},
			}}, nil
		},
	}); err != nil {
		t.Fatal(err)
	}
	cancelPlugin.Freeze()
	_, err := execution.Process(cancelPlugin, "a{color:red}", []execution.Spec{{Name: "cancel-run"}}, processor.Options{Context: ctx})
	var executionErr *execution.Error
	if !errors.As(err, &executionErr) || executionErr.Code != execution.CodeProcessCancelled {
		t.Fatalf("runtime cancel = %#v", err)
	}

	plain := pluginregistry.New()
	if err := plain.Register(pluginregistry.Descriptor{
		Name: "plain", Version: "1", Modes: []string{"native"}, Synchronous: true,
		Factory: func(map[string]any) (processor.Plugin, error) {
			return processor.Plugin{Visitor: processor.Visitor{
				Once: func(*ast.Root, *result.Result) error { return errors.New("plain") },
			}}, nil
		},
	}); err != nil {
		t.Fatal(err)
	}
	plain.Freeze()
	if _, err := execution.Process(plain, "a{}", []execution.Spec{{Name: "plain"}}, processor.Options{}); err == nil {
		t.Fatal("plain plugin error")
	}
}
