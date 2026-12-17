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
