package discardempty_test

import (
	"strings"
	"testing"

	"github.com/postcss-go/postcss-go/internal/processor"
	"github.com/postcss-go/postcss-go/pkg/plugins/discardempty"
)

func TestDiscardEmptyRemovesEmptyRulesAtRulesAndNesting(t *testing.T) {
	input := "" +
		"a { color: red; }\n" +
		"b { }\n" +
		"c { d { } color: blue; }\n" +
		"e { f { } }\n" +
		"@media screen { }\n" +
		"@media print { g { color: green; } h { } }\n" +
		"@font-face { }\n" +
		"@import \"x.css\";\n" +
		"i { --empty: ; color: ; }\n" +
		"j { /* keep */ }\n"
	got := process(t, input)
	for _, want := range []string{"a { color: red; }", "color: blue", "color: green", "@import \"x.css\";", "--empty:"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %q", want, got)
		}
	}
	for _, absent := range []string{"b {", "@media screen", "@font-face", "color: ;", "f {", "h {"} {
		if strings.Contains(got, absent) {
			t.Fatalf("expected %q to be removed from %q", absent, got)
		}
	}
	if !strings.Contains(got, "j {") || !strings.Contains(got, "keep") {
		t.Fatalf("comment-only rules are not empty: %q", got)
	}
}

func TestDiscardEmptyLayerRules(t *testing.T) {
	got := process(t, "@layer a { .x { color: red; } }\n@layer a { }\n@layer b { }\n@layer { }")
	if !strings.Contains(got, "color: red") {
		t.Fatalf("non-empty layer should stay: %q", got)
	}
	if strings.Count(got, "@layer a") != 1 {
		t.Fatalf("empty repeat of a non-empty layer should be removed: %q", got)
	}
	if !strings.Contains(got, "@layer b") {
		t.Fatalf("empty named layer with no prior body should stay, matching upstream: %q", got)
	}
	if strings.Contains(got, "@layer {") {
		t.Fatalf("empty unnamed layer should be removed: %q", got)
	}
}

func TestDiscardEmptyDescriptorAndEscapedLayers(t *testing.T) {
	d := discardempty.Descriptor()
	if d.Name != discardempty.Name {
		t.Fatalf("descriptor %#v", d)
	}
	plugin, err := d.Factory(nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := processor.New(plugin).Process("@layer a\\.b { }\n@layer a\\.b { .x { color: red } }\n{ color: red }\n@media { }", processor.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.CSS, "color: red") {
		t.Fatalf("css %q", res.CSS)
	}
	layered := process(t, "@layer a.b { .x { color: red } }\n@charset;\n@media { color: blue }")
	if !strings.Contains(layered, "color: red") || !strings.Contains(layered, "color: blue") {
		t.Fatalf("layered %q", layered)
	}
}

func process(t *testing.T, css string) string {
	t.Helper()
	res, err := processor.New(discardempty.Plugin()).Process(css)
	if err != nil {
		t.Fatalf("process: %v", err)
	}
	return res.CSS
}
