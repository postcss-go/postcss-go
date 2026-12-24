package asthandle

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/postcss-go/postcss-go/internal/ast"
	"github.com/postcss-go/postcss-go/internal/processor"
	"github.com/postcss-go/postcss-go/internal/sourcemap"
)

func TestInputQueryAndImportedSnapshots(t *testing.T) {
	s, root, err := ParseWithOptions("a{color:red}", sourcemap.Options{From: "in.css", TrackSource: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	encoded, err := s.Query(root, "input", "")
	if err != nil {
		t.Fatal(err)
	}
	var input struct {
		CSS  string `json:"css"`
		File string `json:"file"`
	}
	if err := json.Unmarshal([]byte(encoded), &input); err != nil || filepath.Base(input.File) != "in.css" || input.CSS != "a{color:red}" {
		t.Fatalf("input %s %v", encoded, err)
	}

	bare := ast.NewRule("b")
	if err := s.internTree(bare); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Query(s.Identity(bare), "input", ""); err != nil || got != "null" {
		t.Fatalf("bare input %s %v", got, err)
	}

	imported, err := processor.ParseInput(".dep{color:blue}", processor.Options{From: "dep.css"})
	if err != nil {
		t.Fatal(err)
	}
	host := mustLookup(t, s, root).(*ast.Root)
	host.Append(imported.Nodes...)
	if err := s.internTree(host); err != nil {
		t.Fatal(err)
	}
	ids, err := s.Collect(root, false)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := s.ReadSnapshots(ids)
	if err != nil {
		t.Fatal(err)
	}
	var sawImported, sawOriginal bool
	for _, row := range rows {
		switch filepath.Base(row.InputFile) {
		case "dep.css":
			sawImported = true
		case ".", "":
			sawOriginal = true
		default:
			t.Fatalf("unexpected inputFile %q", row.InputFile)
		}
	}
	if !sawImported || !sawOriginal {
		t.Fatalf("imported=%v original=%v rows=%v", sawImported, sawOriginal, rows)
	}

	s.startObserving()
	s.startObserving()
	late := ast.NewDeclaration("width", "1px")
	if err := s.internTree(late); err != nil {
		t.Fatal(err)
	}
	if s.Identity(late) == 0 {
		t.Fatal("late node not interned")
	}
}
