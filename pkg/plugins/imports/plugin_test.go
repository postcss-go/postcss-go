package imports

import (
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
