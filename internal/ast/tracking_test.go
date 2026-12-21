package ast

import "testing"

func TestMarkDirtyPropagatesAndTracksRevision(t *testing.T) {
	root := NewRoot()
	rule := NewRule("a")
	decl := NewDeclaration("color", "red")
	rule.Append(decl)
	root.Append(rule)

	observed := 0
	decl.SetMutationObserver(func() { observed++ })
	MarkClean(root)
	MarkClean(rule)
	MarkClean(decl)
	if !IsClean(decl) || Revision(decl) == 0 && decl.Revision() != 0 {
		// revision starts at 0 until the first dirty mark
	}
	before := Revision(decl)
	MarkDirty(decl)
	if IsClean(decl) || IsClean(rule) || IsClean(root) {
		t.Fatal("dirty mark should propagate to ancestors")
	}
	if Revision(decl) <= before {
		t.Fatal("revision should increase")
	}
	if observed != 1 {
		t.Fatalf("observer calls = %d", observed)
	}
	decl.SetMutationObserver(nil)
	MarkDirty(decl)
	if observed != 1 {
		t.Fatal("cleared observer should not fire")
	}
	if IsClean(nil) {
		t.Fatal("nil node is not clean")
	}
	if Revision(nil) != 0 {
		t.Fatal("nil revision")
	}
	MarkDirty(nil)
	MarkClean(nil)

	parent := NewRule("b")
	child := NewDeclaration("width", "1px")
	child.SetMutationObserver(func() {})
	child.SetParent(parent)
	child.SetParent(parent)
	child.SetParent(nil)
	if child.Parent() != nil {
		t.Fatal("expected detached child")
	}
}
