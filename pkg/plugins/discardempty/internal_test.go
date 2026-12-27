package discardempty

import (
	"testing"

	"github.com/postcss-go/postcss-go/internal/ast"
)

func TestDiscardEmptyInternalBranches(t *testing.T) {
	root := ast.NewRoot()
	rule := ast.NewRule("a")
	kept := ast.NewDeclaration("color", "red")
	rule.Append(kept)
	root.Append(rule)
	removed := ast.NewRule("gone")
	rule.Append(removed)
	removed.Remove()
	rule.Nodes = append(rule.Nodes, removed)
	discardEmpty(root, nil, map[string]struct{}{})

	if _, ok := subtree(root); !ok {
		t.Fatal("root subtree")
	}
	charset := ast.NewAtRule("charset", "")
	charset.Block = false
	if !shouldDiscard(charset, nil, false, false, false, "", map[string]struct{}{}) {
		t.Fatal("empty charset")
	}
	parts := layerPathParts(`a\.b.c`)
	if len(parts) < 2 {
		t.Fatalf("parts %v", parts)
	}
}
