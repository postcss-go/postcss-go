package imports

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/postcss-go/postcss-go/internal/processor"
	"github.com/postcss-go/postcss-go/internal/result"
)

func writeFiles(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, css := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(css), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func process(dir, css string) (*result.Result, error) {
	return processor.New(Plugin()).Process(css, processor.Options{From: filepath.Join(dir, "input.css")})
}

// inOrder fails unless every part occurs in css, in the given order.
func inOrder(t *testing.T, css string, parts ...string) {
	t.Helper()
	rest := css
	for _, part := range parts {
		i := strings.Index(rest, part)
		if i < 0 {
			t.Fatalf("missing or misordered %q in %q", part, css)
		}
		rest = rest[i+len(part):]
	}
}

func TestExternalImportsStayValid(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"a.css":      ".a{x:y}",
		"rem.css":    `@import url(https://x/y.css); .rem{x:y}`,
		"own.css":    `@import url(https://x/y.css) print;`,
		"layers.css": `@layer q, r; @import url(https://x/l.css) layer(q);`,
	})
	got, err := process(dir, `@import "a.css" screen; @import "https://x/z.css";`)
	if err != nil {
		t.Fatal(err)
	}
	inOrder(t, got.CSS, `@import "https://x/z.css";`, "@media screen", ".a")

	got, err = process(dir, `@import "a.css"; @import "rem.css" screen;`)
	if err != nil {
		t.Fatal(err)
	}
	inOrder(t, got.CSS, `@import url(https://x/y.css) screen;`, ".a", "@media screen", ".rem")
	if strings.Count(got.CSS, "@import") != 1 {
		t.Fatalf("css %q", got.CSS)
	}

	got, err = process(dir, `@import "a.css"; @import "layers.css";`)
	if err != nil {
		t.Fatal(err)
	}
	inOrder(t, got.CSS, "@import url(https://x/l.css) layer(q);", ".a")

	for _, css := range []string{`@import "own.css" screen;`, `@import "rem.css" layer;`} {
		if _, err := process(dir, css); err == nil {
			t.Fatalf("%s: expected unmergeable condition error", css)
		}
	}
}

func TestConditionKeywords(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.css": ".a{x:y}"})
	for css, want := range map[string]string{
		`@import "a.css" LAYER(x);`:                     "@layer x",
		"@import \"a.css\" Layer\tscreen;":              "@media screen",
		`@import "a.css" layer /**/ screen;`:            "@layer",
		`@import "a.css" SUPPORTS(display: grid);`:      "@supports (display: grid)",
		"@import \"a.css\" supports(NOT\t(display:x));": "@supports NOT",
	} {
		got, err := process(dir, css)
		if err != nil {
			t.Fatalf("%s: %v", css, err)
		}
		if !strings.Contains(got.CSS, want) || strings.Contains(got.CSS, "@media LAYER") || strings.Contains(got.CSS, "@media SUPPORTS") {
			t.Fatalf("%s: %q", css, got.CSS)
		}
	}
}

func TestPackageMainMustBeCSS(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"node_modules/js/package.json":  `{"main":"index.js"}`,
		"node_modules/js/index.js":      "module.exports = {}",
		"node_modules/js/index.css":     ".index{a:b}",
		"node_modules/css/package.json": `{"main":"main.css"}`,
		"node_modules/css/main.css":     ".main{a:b}",
	})
	got, err := process(dir, `@import "js"; @import "css";`)
	if err != nil {
		t.Fatal(err)
	}
	inOrder(t, got.CSS, ".index", ".main")
	if strings.Contains(got.CSS, "module") {
		t.Fatalf("css %q", got.CSS)
	}
}

func TestDeduplicationAndExpansionLimit(t *testing.T) {
	files := map[string]string{"f20.css": ".leaf{a:b}"}
	chains := map[string]string{"f20.css": ".leaf{a:b}"}
	for i := 0; i < 20; i++ {
		next := `@import "f` + strconv.Itoa(i+1) + `.css"`
		files["f"+strconv.Itoa(i)+".css"] = next + ";" + next + ";"
		chains["f"+strconv.Itoa(i)+".css"] = next + " screen;" + next + " print;"
	}
	got, err := process(writeFiles(t, files), `@import "f0.css";`)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(got.CSS, ".leaf") != 1 || len(got.AllMessages()) != 21 {
		t.Fatalf("css %q, %d messages", got.CSS, len(got.AllMessages()))
	}
	if _, err := process(writeFiles(t, chains), `@import "f0.css";`); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("expected expansion limit, got %v", err)
	}
}

func TestCharsetAndLateImports(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"a.css":     ".a{x:y}",
		"cs.css":    `@charset "utf-8"; .cs{x:y}`,
		"latin.css": `@charset "latin1";`,
	})
	got, err := process(dir, `.first{a:b} @import "a.css";`)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got.CSS, ".a{") || len(got.Warnings()) != 1 {
		t.Fatalf("late import: %q %v", got.CSS, got.Warnings())
	}
	got, err = process(dir, `@import "a.css"; @import "cs.css" screen;`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(got.CSS, `@charset "utf-8";`) || strings.Count(got.CSS, "@charset") != 1 {
		t.Fatalf("charset %q", got.CSS)
	}
	if _, err := process(dir, `@import "cs.css"; @import "latin.css";`); err == nil {
		t.Fatal("expected charset conflict")
	}
}
