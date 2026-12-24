package discardcomments

import "testing"

func TestUnquotedURLIsNotAComment(t *testing.T) {
	for input, comments := range map[string]int{
		"url(a/*b.png)":            0,
		"URL( a/*b.png )":          0,
		`url(a\)/*b.png)`:          0,
		"url(a.png) /* c */":       1,
		`url("a.png" /* c */)`:     1,
		"myurl(/* c */ a)":         1,
		"url(unterminated /* c */": 1,
	} {
		got := 0
		for _, token := range parseComments(input) {
			if token.kind == tokenComment {
				got++
			}
		}
		if got != comments {
			t.Errorf("%q: %d comments, want %d", input, got, comments)
		}
	}
}
