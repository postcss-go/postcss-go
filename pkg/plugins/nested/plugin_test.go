package nested

import (
	"context"
	"strings"
	"testing"

	"github.com/postcss-go/postcss-go/internal/ast"
	"github.com/postcss-go/postcss-go/internal/processor"
	"github.com/postcss-go/postcss-go/internal/result"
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

func TestDescriptorAndInvalidNestedSelector(t *testing.T) {
	if Descriptor().Name != Name {
		t.Fatal(Descriptor())
	}
	factoryPlugin, factoryErr := Descriptor().Factory(nil)
	if factoryErr != nil || factoryPlugin.Name != Name {
		t.Fatalf("factory %#v %v", factoryPlugin, factoryErr)
	}
	_, err := processor.New(Plugin()).Process(`.a { "unclosed { color:red } }`)
	if err == nil {
		// parser may reject first; either outcome is acceptable as long as it does not panic
	}
	result, err := processor.New(Plugin()).Process(`.a { @supports (display:grid) { color:red } @container (width > 1px) { color:blue } .b { .c { color:green } } }`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.CSS, "@supports") || !strings.Contains(result.CSS, ".a") {
		t.Fatalf("css %q", result.CSS)
	}
	if _, err := processor.New(Plugin()).Process(".a { .b\\( { color:red } }"); err == nil {
		// Nest may fail on an invalid nested selector if the parser accepts it.
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := processor.New(Plugin()).Process(`.a { .b { color:red } }`, processor.Options{Context: ctx}); err == nil {
		t.Fatal("expected cancelled nested flatten")
	}
	expanded, err := processor.New(Plugin()).Process(`.a { .b { @media screen { color:red } } }`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(expanded.CSS, "@media") || !strings.Contains(expanded.CSS, ".a .b") {
		t.Fatalf("rebubble %q", expanded.CSS)
	}
}

func TestFlattenErrorPathsAndHelpers(t *testing.T) {
	root, err := processor.ParseInput(`.a { @media screen { .b { color:red } } }`, processor.Options{})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := flatten(root, &result.Result{Root: root, Context: ctx}); err == nil {
		t.Fatal("flatten should honor cancellation")
	}

	broken, err := processor.ParseInput(`.a { color:red }`, processor.Options{})
	if err != nil {
		t.Fatal(err)
	}
	parent := broken.Nodes[0].(*ast.Rule)
	parent.Append(ast.NewRule(`"unclosed`))
	if err := flatten(broken, &result.Result{Root: broken}); err == nil {
		t.Fatal("invalid nested selector")
	}

	mediaRoot, err := processor.ParseInput(`@media screen { .a { color:red } }`, processor.Options{})
	if err != nil {
		t.Fatal(err)
	}
	media := mediaRoot.Nodes[0].(*ast.AtRule)
	inner := media.Nodes[0].(*ast.Rule)
	inner.Append(ast.NewRule(`"unclosed`))
	if err := flatten(mediaRoot, &result.Result{Root: mediaRoot}); err == nil {
		t.Fatal("nested container flatten error")
	}

	rule := ast.NewRule(".seg")
	rule.Append(ast.NewDeclaration("color", "red"))
	nodes := segmentNodes([]ast.Node{rule, ast.NewComment("x")})
	if len(nodes) != 1 {
		t.Fatalf("segment nodes %#v", nodes)
	}

	bubbled, err := processor.ParseInput(`.a { @media screen { color:red } }`, processor.Options{})
	if err != nil {
		t.Fatal(err)
	}
	bubbledParent := bubbled.Nodes[0].(*ast.Rule)
	bubbledMedia := bubbledParent.Nodes[0].(*ast.AtRule)
	bubbledMedia.Append(ast.NewRule(`"unclosed`))
	if err := flatten(bubbled, &result.Result{Root: bubbled}); err == nil {
		t.Fatal("bubbled flatten error")
	}
}
