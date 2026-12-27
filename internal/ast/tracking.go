package ast

// MarkDirty requests a visitor revisit and propagates to ancestors. Direct
// assignment to legacy exported fields must be followed by MarkDirty.
func (n *BaseNode) MarkDirty() {
	n.clean = false
	n.revision++
	if n.mutationObserver != nil {
		n.mutationObserver()
	}
	if n.parent != nil {
		MarkDirty(n.parent)
	}
}
func (n *BaseNode) MarkClean()       { n.clean = true }
func (n *BaseNode) IsClean() bool    { return n.clean }
func (n *BaseNode) Revision() uint64 { return n.revision }

func MarkDirty(node Node) {
	if n, ok := node.(interface{ MarkDirty() }); ok {
		n.MarkDirty()
	}
}
func MarkClean(node Node) {
	if n, ok := node.(interface{ MarkClean() }); ok {
		n.MarkClean()
	}
}
func IsClean(node Node) bool {
	if n, ok := node.(interface{ IsClean() bool }); ok {
		return n.IsClean()
	}
	return false
}
func Revision(node Node) uint64 {
	if n, ok := node.(interface{ Revision() uint64 }); ok {
		return n.Revision()
	}
	return 0
}

// SetMutationObserver installs a session-local dirty journal callback. Clones do
// not inherit observers. The session clears callbacks before releasing nodes.
func (n *BaseNode) SetMutationObserver(observer func()) { n.mutationObserver = observer }
