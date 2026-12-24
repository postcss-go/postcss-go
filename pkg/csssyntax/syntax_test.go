package csssyntax

import "testing"

func TestRoundTripAndNesting(t *testing.T) {
	for _, input := range []string{`a:is(.x,.y), [data-x="&,()"]`, `calc(1px + var(--x, 2px)) /* c */`, `.x\,y`} {
		tokens, err := Parse(input)
		if err != nil || Stringify(tokens) != input {
			t.Fatalf("round trip %q: %v", input, err)
		}
	}
	got, err := Nest(".a, .b", `& + &, [data-x="&"] &`)
	if err != nil {
		t.Fatal(err)
	}
	expected := `.a + .a, [data-x="&"] .a, .b + .b, [data-x="&"] .b`
	if got != expected {
		t.Fatalf("got %s", got)
	}
	if _, err := Parse("foo("); err == nil {
		t.Fatal("accepted unclosed group")
	}
}

func TestLosslessFoundationCorpus(t *testing.T) {
	// Namespaced foundation coverage: lossless tokens, list split and nesting.
	// This is not a full selector/value semantic parser replacement.
	for _, input := range []string{
		`.btn:is(:hover, :focus-visible)`,
		`url("a,b(c)")`,
		`calc((1 + 2) * var(--x, 3px))`,
		`[data-x="a, b & c"]`,
		`.x /* keep */, .y`,
	} {
		tokens, err := Parse(input)
		if err != nil {
			t.Fatalf("parse %q: %v", input, err)
		}
		if Stringify(tokens) != input {
			t.Fatalf("round trip %q", input)
		}
	}
	parts, err := SplitList(`.a, [data="a,b"], .c`)
	if err != nil {
		t.Fatal(err)
	}
	if len(parts) != 3 || parts[1] != `[data="a,b"]` {
		t.Fatalf("split %v", parts)
	}
	nested, err := Nest(".card", `&__title, &:hover`)
	if err != nil {
		t.Fatal(err)
	}
	if nested != `.card__title, .card:hover` {
		t.Fatalf("nest %s", nested)
	}
}

func TestParseErrorsAndNestFallbacks(t *testing.T) {
	for _, input := range []string{`"unclosed`, `/* open`, `foo)`, `bar]`, `baz}`} {
		if _, err := Parse(input); err == nil {
			t.Fatalf("accepted %q", input)
		}
	}
	if _, err := SplitList(`"unclosed`); err == nil {
		t.Fatal("split unclosed")
	}
	if _, err := Nest(`"unclosed`, `.a`); err == nil {
		t.Fatal("nest parent")
	}
	if _, err := Nest(`.a`, `"unclosed`); err == nil {
		t.Fatal("nest child")
	}
	got, err := Nest(`.a`, `.b`)
	if err != nil || got != `.a .b` {
		t.Fatalf("implicit nest %q %v", got, err)
	}
	if _, err := Nest(`.a`, `:is(&`); err == nil {
		t.Fatal("nested parse")
	}
	tokens, err := Parse(`\:a`)
	if err != nil || Stringify(tokens) != `\:a` {
		t.Fatalf("escape %v %#v", err, tokens)
	}
	quoted, err := Parse(`"a\\b"`)
	if err != nil || Stringify(quoted) != `"a\\b"` {
		t.Fatalf("quoted escape %v %#v", err, quoted)
	}
	braces, err := Parse(`{&}`)
	if err != nil || Stringify(braces) != `{&}` {
		t.Fatalf("braces %v %#v", err, braces)
	}
	nested, err := Nest(`.a`, `:is(&)`)
	if err != nil || nested != `:is(.a)` {
		t.Fatalf("group nest %q %v", nested, err)
	}
	if _, end, err := parse(`x)`, 0, ')'); err != nil || end == 0 {
		t.Fatalf("partial parse end %d %v", end, err)
	}
	if _, err := Parse(`x)`); err == nil {
		t.Fatal("unexpected closing delimiter")
	}
}
