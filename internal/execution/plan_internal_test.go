package execution

import (
	"errors"
	"testing"

	"github.com/postcss-go/postcss-go/internal/ast"
	"github.com/postcss-go/postcss-go/internal/result"
)

func TestGuardDocumentAndStructuredErrors(t *testing.T) {
	doc := ast.NewDocument()
	res := &result.Result{}
	fail := guardDocument("docs", "Document", func(*ast.Document, *result.Result) error {
		return errors.New("doc")
	})
	if err := fail(doc, res); err == nil {
		t.Fatal("document error")
	}
	boom := guardDocument("docs", "Document", func(*ast.Document, *result.Result) error {
		panic("doc")
	})
	if err := boom(doc, res); err == nil {
		t.Fatal("document panic")
	}
	if guardDocument("docs", "Document", nil) != nil {
		t.Fatal("nil document guard")
	}
	ok := guardDocument("docs", "Document", func(*ast.Document, *result.Result) error {
		return nil
	})
	if err := ok(doc, res); err != nil {
		t.Fatal(err)
	}

	existing := NewError(CodePluginExecutionFailed, "inner")
	filled := pluginFailed("plug", "Once", existing)
	if filled.Plugin != "plug" || filled.Event != "Once" {
		t.Fatalf("filled %#v", filled)
	}
	panicked := nativePanic("plug", "Once", NewError(CodeNativePanic, "typed"))
	if panicked.Plugin != "plug" || panicked.Event != "Once" {
		t.Fatalf("panic %#v", panicked)
	}
	if jsonKind(true) != "boolean" || jsonKind(false) != "boolean" {
		t.Fatal(jsonKind(true), jsonKind(false))
	}
}
