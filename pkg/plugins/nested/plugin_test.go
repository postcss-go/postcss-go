package nested

import (
	"github.com/postcss-go/postcss-go/internal/processor"
	"strings"
	"testing"
)

func TestExpand(t *testing.T) {
	for _, css := range []string{`.a { color:red; & .b {color:blue} color:green }`, `.a { @media screen { color:red; & .b {color:blue} } }`, `.a { & .b { & .c { color:red } } }`} {
		result, err := processor.New(Plugin()).Process(css)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(result.CSS, "&") {
			t.Fatalf("unexpanded %s", result.CSS)
		}
		if !strings.Contains(result.CSS, ".a .b") {
			t.Fatalf("selector missing %s", result.CSS)
		}
	}
}
func TestNoWork(t *testing.T) {
	css := `.a { color:red }`
	r, err := processor.New(Plugin()).Process(css)
	if err != nil || r.CSS != css {
		t.Fatalf("%v %#v", err, r)
	}
}
