package discardcomments

import (
	"strings"
	"testing"

	"github.com/postcss-go/postcss-go/internal/ast"
)

func TestCommentScanAndRawRewrites(t *testing.T) {
	tokens := parseComments(`a\b 'c\'d' "e\"f" /* open`)
	if len(tokens) == 0 {
		t.Fatal("expected tokens")
	}
	if commentRemains("ok") {
		t.Fatal("no comment")
	}
	if !commentRemains("/*! keep */") {
		t.Fatal("comment remains")
	}
	_ = splitSpaces(`a(b c) d) e`)

	remover := newRemover(Options{})
	decl := ast.NewDeclaration("color", "red")
	ast.SetRawValue(decl, "value", ast.RawValue{Value: "red", Raw: "red /* drop */"})
	decl.Important = true
	ast.SetRawString(decl, "important", "!important /* keep? */")
	processDeclaration(decl, remover)
	if decl.Value == "" {
		t.Fatal("value cleared")
	}

	kept := ast.NewDeclaration("color", "blue")
	kept.Important = true
	ast.SetRawString(kept, "important", "!important /*! keep */")
	processDeclaration(kept, newRemover(Options{}))

	rule := ast.NewRule(".a")
	ast.SetRawValue(rule, "selector", ast.RawValue{Value: ".a", Raw: ".a/*drop*/.b"})
	processRule(rule, newRemover(Options{}))

	plain := ast.NewRule(".a/*drop*/.b")
	processRule(plain, newRemover(Options{}))

	at := ast.NewAtRule("media", "screen")
	ast.SetRawString(at, "afterName", " /*drop*/ ")
	ast.SetRawValue(at, "params", ast.RawValue{Value: "screen", Raw: "/*drop*/ screen"})
	processAtRule(at, newRemover(Options{}))

	spaced := ast.NewAtRule("media", "screen /*drop*/")
	processAtRule(spaced, newRemover(Options{}))

	emptyAfter := ast.NewAtRule("media", "screen")
	ast.SetRawString(emptyAfter, "afterName", "/*drop*/")
	processAtRule(emptyAfter, newRemover(Options{RemoveAll: true}))

	keptAfter := ast.NewAtRule("media", "screen")
	ast.SetRawString(keptAfter, "afterName", " print /*drop*/")
	processAtRule(keptAfter, newRemover(Options{}))
	if got, _ := ast.LookupRawString(keptAfter, "afterName"); !strings.Contains(got, "print") {
		t.Fatalf("afterName %q", got)
	}
}
