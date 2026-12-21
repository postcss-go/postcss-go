package processor

import (
	"context"
	"errors"
	"testing"

	"github.com/postcss-go/postcss-go/internal/ast"
	"github.com/postcss-go/postcss-go/internal/result"
)

func TestTrackedWalkRevisitsAndFilters(t *testing.T) {
	trace := []string{}
	plugin := Plugin{
		Name:    "tracked",
		Tracked: true,
		Visitor: Visitor{
			Once: func(*ast.Root, *result.Result) error {
				trace = append(trace, "once")
				return nil
			},
			Root: func(*ast.Root, *result.Result) error {
				trace = append(trace, "root")
				return nil
			},
			Rule: func(rule *ast.Rule, _ *result.Result) error {
				trace = append(trace, "rule:"+rule.Selector)
				if rule.Selector == "a" {
					rule.Selector = "b"
					ast.MarkDirty(rule)
				}
				return nil
			},
			Declaration: func(*ast.Declaration, *result.Result) error {
				trace = append(trace, "decl")
				return nil
			},
			DeclarationProp: map[string]func(*ast.Declaration, *result.Result) error{
				"color": func(*ast.Declaration, *result.Result) error {
					trace = append(trace, "color")
					return nil
				},
			},
			AtRule: func(at *ast.AtRule, _ *result.Result) error {
				trace = append(trace, "at:"+at.Name)
				return nil
			},
			AtRuleNamed: map[string]func(*ast.AtRule, *result.Result) error{
				"media": func(*ast.AtRule, *result.Result) error {
					trace = append(trace, "media")
					return nil
				},
			},
			Comment: func(*ast.Comment, *result.Result) error {
				trace = append(trace, "comment")
				return nil
			},
			RuleExit:        func(*ast.Rule, *result.Result) error { trace = append(trace, "rule-exit"); return nil },
			DeclarationExit: func(*ast.Declaration, *result.Result) error { return nil },
			AtRuleExit:      func(*ast.AtRule, *result.Result) error { return nil },
			CommentExit:     func(*ast.Comment, *result.Result) error { return nil },
			RootExit:        func(*ast.Root, *result.Result) error { return nil },
			OnceExit:        func(*ast.Root, *result.Result) error { trace = append(trace, "once-exit"); return nil },
		},
	}
	got, err := New(plugin).Process("/* c */ a{color:red} @media screen { b{color:blue} }")
	if err != nil {
		t.Fatal(err)
	}
	if got.CSS == "" {
		t.Fatal("empty css")
	}
	joined := ""
	for _, item := range trace {
		joined += item + ","
	}
	if !containsAll(joined, "once", "root", "rule:a", "rule:b", "decl", "color", "media", "comment", "once-exit") {
		t.Fatalf("trace %v", trace)
	}
}

func TestTrackedWalkStopsWhenNodeDetached(t *testing.T) {
	plugin := Plugin{
		Name:    "remove",
		Tracked: true,
		Visitor: Visitor{
			Declaration: func(decl *ast.Declaration, _ *result.Result) error {
				decl.Remove()
				return nil
			},
			DeclarationExit: func(*ast.Declaration, *result.Result) error {
				t.Fatal("exit should not run after removal")
				return nil
			},
		},
	}
	got, err := New(plugin).Process("a{color:red}")
	if err != nil {
		t.Fatal(err)
	}
	if got.CSS != "a{}" && got.CSS != "a {}" && got.CSS != "a{\n}" {
		if got.CSS != "a{}" {
			// formatting may keep braces; declaration must be gone
			if containsAll(got.CSS, "color") {
				t.Fatalf("declaration remained: %q", got.CSS)
			}
		}
	}
}

func TestTrackedWalkDocumentAndListenerErrors(t *testing.T) {
	doc := ast.NewDocument()
	root := ast.NewRoot()
	root.Append(ast.NewRule("a"))
	doc.Append(root)
	_ = ast.Walk(doc, func(n ast.Node) error { ast.MarkDirty(n); return nil })
	seen := []string{}
	plugin := Plugin{
		Name:    "doc",
		Tracked: true,
		Visitor: Visitor{
			Document: func(*ast.Document, *result.Result) error {
				seen = append(seen, "document")
				return nil
			},
			DocumentExit: func(*ast.Document, *result.Result) error {
				seen = append(seen, "document-exit")
				return nil
			},
			Rule: func(*ast.Rule, *result.Result) error {
				return errors.New("rule failed")
			},
		},
	}
	res := &result.Result{Root: root}
	if err := walkTracked(doc, res, []Plugin{plugin}); err == nil {
		t.Fatal("expected listener error")
	}
	if len(seen) == 0 || seen[0] != "document" {
		t.Fatalf("seen %v", seen)
	}
}

func TestTrackedWalkHonorsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := New(Plugin{Name: "tracked", Tracked: true}).ProcessContext(ctx, "a{}", Options{})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel: %v", err)
	}
}

func TestParseInputKeepsSource(t *testing.T) {
	root, err := ParseInput("a{color:red}", Options{From: "in.css"})
	if err != nil {
		t.Fatal(err)
	}
	if root.Source() == nil || root.Source().Input == nil {
		t.Fatal("expected tracked source")
	}
	if _, err := ParseInput("a {", Options{}); err == nil {
		t.Fatal("expected parse error")
	}
	if _, err := ParseInput("a{}", Options{PreviousMapPath: "missing.css.map"}); err == nil {
		t.Fatal("expected previous map error")
	}
}

func TestTrackedWalkCancelsMidFlight(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	plugin := Plugin{
		Name:    "cancel",
		Tracked: true,
		Visitor: Visitor{
			Rule: func(*ast.Rule, *result.Result) error {
				cancel()
				return nil
			},
		},
	}
	_, err := New(plugin).Process("a{color:red}", Options{Context: ctx})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel: %v", err)
	}
}

func TestMergeVisitorsPrefersPrepared(t *testing.T) {
	called := false
	merged := MergeVisitors(Visitor{}, Visitor{Once: func(*ast.Root, *result.Result) error {
		called = true
		return nil
	}})
	if merged.Once == nil {
		t.Fatal("expected prepared once")
	}
	_ = merged.Once(ast.NewRoot(), &result.Result{})
	if !called {
		t.Fatal("prepared once")
	}
}

func TestFinishCancellationCheckpoints(t *testing.T) {
	cancelled, stop := context.WithCancel(context.Background())
	stop()
	if _, err := New().Process("a{}", Options{Context: cancelled}); !errors.Is(err, context.Canceled) {
		t.Fatalf("finish cancel: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	first := Plugin{Name: "prepare", Prepare: func(*result.Result) Visitor {
		cancel()
		return Visitor{}
	}}
	if _, err := New(first, Plugin{Name: "next"}).Process("a{}", Options{Context: ctx}); !errors.Is(err, context.Canceled) {
		t.Fatalf("prepare cancel: %v", err)
	}

	ctx, cancel = context.WithCancel(context.Background())
	once := Plugin{Name: "once", Visitor: Visitor{Once: func(*ast.Root, *result.Result) error {
		cancel()
		return nil
	}}}
	if _, err := New(once, Plugin{Name: "next"}).Process("a{}", Options{Context: ctx}); !errors.Is(err, context.Canceled) {
		t.Fatalf("once cancel: %v", err)
	}

	ctx, cancel = context.WithCancel(context.Background())
	tracked := Plugin{Name: "tracked", Tracked: true, Visitor: Visitor{Once: func(*ast.Root, *result.Result) error {
		cancel()
		return nil
	}}}
	if _, err := New(tracked).Process("a{color:red}", Options{Context: ctx}); !errors.Is(err, context.Canceled) {
		t.Fatalf("tracked loop cancel: %v", err)
	}

	ctx, cancel = context.WithCancel(context.Background())
	exit := Plugin{Name: "exit", Tracked: true, Visitor: Visitor{RootExit: func(*ast.Root, *result.Result) error {
		cancel()
		return nil
	}}}
	if _, err := New(exit).Process("a{color:red}", Options{Context: ctx}); !errors.Is(err, context.Canceled) {
		t.Fatalf("once-exit cancel: %v", err)
	}
}

func TestTrackedWalkFilteredCancellationAndDetach(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	first := Plugin{Name: "one", Tracked: true, Visitor: Visitor{
		Declaration: func(*ast.Declaration, *result.Result) error {
			cancel()
			return nil
		},
	}}
	second := Plugin{Name: "two", Tracked: true, Visitor: Visitor{
		DeclarationProp: map[string]func(*ast.Declaration, *result.Result) error{
			"color": func(*ast.Declaration, *result.Result) error { return nil },
		},
	}}
	if _, err := New(first, second).Process("a{color:red}", Options{Context: ctx}); !errors.Is(err, context.Canceled) {
		t.Fatalf("filtered cancel: %v", err)
	}

	plugin := Plugin{Name: "detach", Tracked: true, Visitor: Visitor{
		Declaration: func(*ast.Declaration, *result.Result) error { return nil },
		DeclarationProp: map[string]func(*ast.Declaration, *result.Result) error{
			"color": func(decl *ast.Declaration, _ *result.Result) error {
				decl.Remove()
				return nil
			},
		},
		DeclarationExit: func(*ast.Declaration, *result.Result) error {
			t.Fatal("exit after filtered detach")
			return nil
		},
	}}
	if _, err := New(plugin).Process("a{color:red}"); err != nil {
		t.Fatal(err)
	}

	ctx, cancel = context.WithCancel(context.Background())
	exit := Plugin{Name: "exit", Tracked: true, Visitor: Visitor{
		Declaration: func(*ast.Declaration, *result.Result) error { return nil },
		DeclarationExit: func(*ast.Declaration, *result.Result) error {
			cancel()
			return nil
		},
		DeclarationExitProp: map[string]func(*ast.Declaration, *result.Result) error{
			"color": func(*ast.Declaration, *result.Result) error { return nil },
		},
	}}
	if _, err := New(exit).Process("a{color:red}", Options{Context: ctx}); !errors.Is(err, context.Canceled) {
		t.Fatalf("exit cancel: %v", err)
	}

	filteredErr := Plugin{Name: "filtered-err", Tracked: true, Visitor: Visitor{
		DeclarationProp: map[string]func(*ast.Declaration, *result.Result) error{
			"color": func(*ast.Declaration, *result.Result) error { return errors.New("filtered") },
		},
	}}
	if _, err := New(filteredErr).Process("a{color:red}"); err == nil {
		t.Fatal("filtered error")
	}

	exitErr := Plugin{Name: "exit-err", Tracked: true, Visitor: Visitor{
		DeclarationExit: func(*ast.Declaration, *result.Result) error { return errors.New("exit") },
	}}
	if _, err := New(exitErr).Process("a{color:red}"); err == nil {
		t.Fatal("exit error")
	}

	exitDetach := Plugin{Name: "exit-detach", Tracked: true, Visitor: Visitor{
		DeclarationExit: func(decl *ast.Declaration, _ *result.Result) error {
			decl.Remove()
			return nil
		},
		DeclarationExitProp: map[string]func(*ast.Declaration, *result.Result) error{
			"color": func(*ast.Declaration, *result.Result) error {
				t.Fatal("filtered exit after detach")
				return nil
			},
		},
	}}
	if _, err := New(exitDetach).Process("a{color:red}"); err != nil {
		t.Fatal(err)
	}
}

func TestProcessContextRuns(t *testing.T) {
	got, err := New().ProcessContext(context.Background(), "a{color:red}", Options{})
	if err != nil || got.CSS == "" {
		t.Fatalf("%v %#v", err, got)
	}
}

func containsAll(haystack string, parts ...string) bool {
	for _, part := range parts {
		if !contains(haystack, part) {
			return false
		}
	}
	return true
}

func contains(haystack, needle string) bool {
	return len(haystack) >= len(needle) && (haystack == needle || len(needle) == 0 || (func() bool {
		for i := 0; i+len(needle) <= len(haystack); i++ {
			if haystack[i:i+len(needle)] == needle {
				return true
			}
		}
		return false
	})())
}
