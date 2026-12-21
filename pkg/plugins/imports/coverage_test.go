package imports

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/postcss-go/postcss-go/internal/ast"
	"github.com/postcss-go/postcss-go/internal/processor"
	"github.com/postcss-go/postcss-go/internal/result"
)

func TestDescriptorFactory(t *testing.T) {
	plugin, err := Descriptor().Factory(nil)
	if err != nil || plugin.Name != Name {
		t.Fatalf("factory %#v %v", plugin, err)
	}
}

func TestParseTargetAndConditionErrors(t *testing.T) {
	if _, _, ok := parseTarget(""); ok {
		t.Fatal("empty target")
	}
	if _, _, ok := parseTarget(`"unclosed`); ok {
		t.Fatal("unclosed quote")
	}
	if _, _, ok := parseTarget(`url(part.css`); ok {
		t.Fatal("unclosed url")
	}
	if target, rest, ok := parseTarget(`url(part.css) extra`); !ok || target != "part.css" || rest != "extra" {
		t.Fatalf("url rest %q %q %v", target, rest, ok)
	}
	if _, _, ok := parseTarget(`url("part.css" screen)`); ok {
		t.Fatal("url missing closing paren after quotes")
	}
	if _, err := conditions(`supports(display:grid`); err == nil {
		t.Fatal("unclosed supports")
	}
	if _, err := conditions(`layer()`); err != nil {
		t.Fatal(err)
	}
	root, err := processor.ParseInput(".a{color:red}.b{color:blue}", processor.Options{From: "in.css"})
	if err != nil {
		t.Fatal(err)
	}
	if !sameInput(root.Nodes[0], root.Nodes[1]) {
		t.Fatal("same input")
	}
}

func TestLoadErrorPathsAndGroupedConditions(t *testing.T) {
	dir := t.TempDir()
	part := filepath.Join(dir, "part.css")
	if err := os.WriteFile(part, []byte(".a{color:red}.b{color:blue}"), 0600); err != nil {
		t.Fatal(err)
	}
	from := filepath.Join(dir, "input.css")
	got, err := processor.New(Plugin()).Process(`@import "part.css" screen;`, processor.Options{From: from})
	if err != nil {
		t.Fatal(err)
	}
	if got.CSS == "" {
		t.Fatal("empty grouped import")
	}

	broken := filepath.Join(dir, "broken.css")
	if err := os.WriteFile(broken, []byte("a {"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := processor.New(Plugin()).Process(`@import "broken.css";`, processor.Options{From: from}); err == nil {
		t.Fatal("invalid imported css")
	}

	secret := filepath.Join(dir, "secret.css")
	if err := os.WriteFile(secret, []byte(".s{color:red}"), 0000); err != nil {
		t.Fatal(err)
	}
	_, _ = processor.New(Plugin()).Process(`@import "secret.css";`, processor.Options{From: from})

	root, err := processor.ParseInput(`@import "part.css";`, processor.Options{From: from})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := load(root, &result.Result{Root: root, Context: ctx}, map[string]bool{}); err == nil {
		t.Fatal("cancelled load")
	}

	if _, _, ok := parseTarget(`""`); !ok {
		t.Fatal("empty quoted target is still a target")
	}

	if _, err := processor.New(Plugin()).Process(`@import "part.css" supports(display:grid;`, processor.Options{From: from}); err == nil {
		t.Fatal("invalid import condition")
	}
	conditioned, err := processor.ParseInput(`@import "part.css";`, processor.Options{From: from})
	if err != nil {
		t.Fatal(err)
	}
	conditioned.Nodes[0].(*ast.AtRule).Params = `"part.css" supports(display:grid`
	if err := load(conditioned, &result.Result{Root: conditioned}, map[string]bool{}); err == nil {
		t.Fatal("load invalid condition")
	}
	link := filepath.Join(dir, "link.css")
	if err := os.Symlink(filepath.Join(dir, "missing-target.css"), link); err != nil {
		t.Fatal(err)
	}
	if _, err := processor.New(Plugin()).Process(`@import "link.css";`, processor.Options{From: from}); err == nil {
		t.Fatal("dangling symlink")
	}
}
