package nested

import (
	"strings"
	"testing"

	"github.com/postcss-go/postcss-go/internal/ast"
	"github.com/postcss-go/postcss-go/internal/processor"
	"github.com/postcss-go/postcss-go/internal/result"
)

func TestStatementAndUnwrappedAtRules(t *testing.T) {
	run := func(css string) string {
		got, err := processor.New(Plugin()).Process(css, processor.Options{})
		if err != nil {
			t.Fatalf("%s: %v", css, err)
		}
		return got.CSS
	}
	if got := run(`.a { @layer x, y; .b{c:d} }`); strings.Contains(got, "@layer x, y{") || strings.Contains(got, "@layer x, y {") {
		t.Fatalf("statement became block: %q", got)
	}
	if got := run(`.a { @media print; x:1 }`); !strings.HasPrefix(got, ".a {") {
		t.Fatalf("statement bubbled: %q", got)
	}
	for _, css := range []string{`.a { @font-face {font-family:x} }`, `.a { @keyframes k { to {x:1} } }`, `.a { @media print { @font-face {font-family:x} } }`} {
		if got := run(css); strings.Contains(got, ".a") {
			t.Fatalf("%s: not unwrapped: %q", css, got)
		}
	}
	if _, err := processor.New(Plugin()).Process(`.a { @at-root .b {x:1} }`, processor.Options{}); err == nil {
		t.Fatal("expected @at-root error")
	}
}

func TestLaterRuleListenersSeeFlattenedSelectors(t *testing.T) {
	prefix := processor.Plugin{Name: "prefix", Visitor: processor.Visitor{Rule: func(rule *ast.Rule, _ *result.Result) error {
		if !strings.HasPrefix(rule.Selector, ".p ") {
			rule.Selector = ".p " + rule.Selector
		}
		return nil
	}}}
	got, err := processor.New(Plugin(), prefix).Process(`a{ b{color:red} }`, processor.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got.CSS, ".p a b") || strings.Contains(got.CSS, ".p b") {
		t.Fatalf("css %q", got.CSS)
	}
}
