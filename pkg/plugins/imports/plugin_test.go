package imports

import (
	"context"
	"github.com/postcss-go/postcss-go/internal/processor"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestImportsConditionsAndDependencies(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "part.css")
	if err := os.WriteFile(file, []byte(".a{color:red}"), 0600); err != nil {
		t.Fatal(err)
	}
	r, err := processor.New(Plugin()).Process(`@import "part.css" layer(base) supports(display:grid) screen;`, processor.Options{From: filepath.Join(dir, "input.css")})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"@layer base", "@supports (display:grid)", "@media screen", ".a"} {
		if !strings.Contains(r.CSS, s) {
			t.Fatalf("missing %s: %s", s, r.CSS)
		}
	}
	realFile, _ := filepath.EvalSymlinks(file)
	if len(r.AllMessages()) != 1 || r.AllMessages()[0].File != realFile {
		t.Fatalf("messages: %#v", r.AllMessages())
	}
	if err := os.WriteFile(file, []byte(`@import "part.css";`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := processor.New(Plugin()).Process(`@import "part.css";`, processor.Options{From: filepath.Join(dir, "input.css")}); err == nil {
		t.Fatal("expected cycle error")
	}
}

func TestImportsDescriptorAndURLForms(t *testing.T) {
	d := Descriptor()
	if d.Name != Name || !d.RequiresFilesystem {
		t.Fatalf("descriptor %#v", d)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "part.css"), []byte(".b{color:blue}"), 0600); err != nil {
		t.Fatal(err)
	}
	cases := []string{
		`@import url("part.css");`,
		`@import url(part.css);`,
		`@import 'part.css' layer;`,
		`@import "part.css" supports(display: grid);`,
		`@import "https://example.com/x.css";`,
		`@import "//cdn/x.css";`,
	}
	for _, css := range cases {
		_, err := processor.New(Plugin()).Process(css, processor.Options{From: filepath.Join(dir, "input.css")})
		if err != nil && !strings.Contains(css, "https://") && !strings.Contains(css, "//cdn") {
			t.Fatalf("%s: %v", css, err)
		}
	}
	if _, err := processor.New(Plugin()).Process(`@import "missing.css";`, processor.Options{From: filepath.Join(dir, "input.css")}); err == nil {
		t.Fatal("missing import")
	}
}

func TestImportsNodeModulesAndIndex(t *testing.T) {
	dir := t.TempDir()
	pkg := filepath.Join(dir, "node_modules", "theme")
	if err := os.MkdirAll(pkg, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkg, "package.json"), []byte(`{"style":"theme.css"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkg, "theme.css"), []byte(".theme{color:green}"), 0600); err != nil {
		t.Fatal(err)
	}
	indexDir := filepath.Join(dir, "node_modules", "idx")
	if err := os.MkdirAll(indexDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(indexDir, "index.css"), []byte(".idx{color:black}"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := processor.New(Plugin()).Process(`@import "theme"; @import "idx";`, processor.Options{From: filepath.Join(dir, "input.css")})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got.CSS, ".theme") || !strings.Contains(got.CSS, ".idx") {
		t.Fatalf("css %q", got.CSS)
	}
}

func TestImportsInvalidTargetsAndConditions(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "part.css"), []byte(".a{color:red}"), 0600); err != nil {
		t.Fatal(err)
	}
	from := processor.Options{From: filepath.Join(dir, "input.css")}
	for _, css := range []string{
		`@import url("part.css";`,
		`@import "part.css" supports(display:grid;`,
		`@import "part";`,
		`@import "part\\.css";`,
		`@import "unclosed;`,
		`@import url(part.css;`,
		`@import url(part.css) extra;`,
		`@import part.css;`,
	} {
		_, _ = processor.New(Plugin()).Process(css, from)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := processor.New(Plugin()).Process(`@import "part.css"; .b{color:blue}`, processor.Options{From: from.From, Context: ctx})
	if err == nil {
		t.Fatal("expected cancelled import")
	}
}
