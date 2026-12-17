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
