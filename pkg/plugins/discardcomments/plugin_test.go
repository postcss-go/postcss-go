package discardcomments_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/postcss-go/postcss-go/internal/processor"
	"github.com/postcss-go/postcss-go/pkg/plugins/discardcomments"
)

func TestDiscardCommentsKeepsImportantComments(t *testing.T) {
	css := "/*! keep */\n/* drop */\na { color: red; /* nope */ }\n"
	got := process(t, css, discardcomments.Options{})
	if !strings.Contains(got, "/*! keep */") && !strings.Contains(got, "/* ! keep */") && !strings.Contains(got, "keep") {
		t.Fatalf("important comment missing: %q", got)
	}
	if strings.Contains(got, "drop") || strings.Contains(got, "nope") {
		t.Fatalf("regular comments should be removed: %q", got)
	}
	if !strings.Contains(got, "color") {
		t.Fatalf("declaration missing: %q", got)
	}
}

func TestDiscardCommentsRemoveAllAndFirst(t *testing.T) {
	css := "/*! one */\n/*! two */\n/* three */\n"
	all := process(t, css, discardcomments.Options{RemoveAll: true})
	if strings.Contains(all, "one") || strings.Contains(all, "two") || strings.Contains(all, "three") {
		t.Fatalf("removeAll should drop every comment: %q", all)
	}
	first := process(t, css, discardcomments.Options{RemoveAllButFirst: true})
	if !strings.Contains(first, "one") {
		t.Fatalf("first important comment should stay: %q", first)
	}
	if strings.Contains(first, "two") || strings.Contains(first, "three") {
		t.Fatalf("later comments should be removed: %q", first)
	}
}

func TestDiscardCommentsRewritesValuesWithoutTouchingStrings(t *testing.T) {
	css := `a { color: red /* drop */ blue; content: "/* keep */"; }`
	got := process(t, css, discardcomments.Options{})
	if strings.Contains(got, "drop") {
		t.Fatalf("value comment should be removed: %q", got)
	}
	if !strings.Contains(got, "/* keep */") {
		t.Fatalf("comment inside a string should stay: %q", got)
	}
	if !strings.Contains(got, "red") || !strings.Contains(got, "blue") {
		t.Fatalf("value text missing: %q", got)
	}
}

func TestDiscardCommentsSourceMapKeepsRemainingDeclaration(t *testing.T) {
	res, err := processor.New(discardcomments.Plugin(discardcomments.Options{})).Process(
		"/* drop */\na { color: red; }",
		processor.Options{
			From:                  "in.css",
			To:                    "out.css",
			Map:                   true,
			MapAnnotationDisabled: true,
			MapInline:             boolPtr(false),
		},
	)
	if err != nil {
		t.Fatalf("process: %v", err)
	}
	if strings.Contains(res.CSS, "drop") {
		t.Fatalf("comment leaked into css: %q", res.CSS)
	}
	var decoded map[string]any
	if err := json.Unmarshal([]byte(res.Map), &decoded); err != nil {
		t.Fatalf("map json: %v\n%s", err, res.Map)
	}
	sources, _ := decoded["sources"].([]any)
	if len(sources) == 0 || sources[0] != "in.css" {
		t.Fatalf("map sources = %#v", decoded["sources"])
	}
	if decoded["mappings"] == "" {
		t.Fatalf("expected mappings for the remaining rule: %#v", decoded["mappings"])
	}
}

func process(t *testing.T, css string, opts discardcomments.Options) string {
	t.Helper()
	res, err := processor.New(discardcomments.Plugin(opts)).Process(css)
	if err != nil {
		t.Fatalf("process: %v", err)
	}
	return res.CSS
}

func boolPtr(v bool) *bool { return &v }

func TestFirstImportantValueCommentIsNotScannedTwice(t *testing.T) {
	got := process(t, `a { color: red /*! first */ blue; } /*! second */`, discardcomments.Options{RemoveAllButFirst: true})
	if !strings.Contains(got, "first") || strings.Contains(got, "second") {
		t.Fatalf("first important comment policy: %q", got)
	}
}

func TestCommentFreeAtRuleSpacingIsPreserved(t *testing.T) {
	css := "@media  screen { a { color: red } }"
	if got := process(t, css, discardcomments.Options{}); got != css {
		t.Fatalf("comment-free input changed: %q", got)
	}
}

func TestSelectorCommentsDoNotIntroduceDescendantCombinator(t *testing.T) {
	got := process(t, `.a/* drop */.b { color: red }`, discardcomments.Options{})
	if got != `.a.b { color: red }` {
		t.Fatalf("compound selector changed: %q", got)
	}
}

func TestDiscardCommentsDescriptorAndEscapedComments(t *testing.T) {
	d := discardcomments.Descriptor()
	if d.Name != discardcomments.Name {
		t.Fatalf("descriptor %#v", d)
	}
	plugin, err := d.Factory(map[string]any{"removeAll": true, "removeAllButFirst": false, "remove": false})
	if err != nil {
		t.Fatal(err)
	}
	res, err := processor.New(plugin).Process("/*! keep */\n/* drop */\na { color: red; }", processor.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(res.CSS, "keep") || strings.Contains(res.CSS, "drop") {
		t.Fatalf("removeAll via factory: %q", res.CSS)
	}
	got := process(t, `@media /* drop */ screen { a { color: red !important /* keep? */; content: '/* x */'; } }`, discardcomments.Options{})
	if strings.Contains(got, "drop") {
		t.Fatalf("atrule comment remained: %q", got)
	}
	escaped := process(t, `a { content: "\\/* keep */"; }`, discardcomments.Options{})
	if !strings.Contains(escaped, "keep") {
		t.Fatalf("escaped comment marker: %q", escaped)
	}
	raw := process(t, ".a/*drop*/.b { color: red /*drop*/ blue !important /*drop*/; }\n@media /*drop*/ screen { a { color: red } }", discardcomments.Options{})
	if strings.Contains(raw, "drop") {
		t.Fatalf("raw comments remained: %q", raw)
	}
}
