package dom

// NewShell makes the public form of a node, which is what refs hold and events point at. The package that declares
// that form sets it, as nothing else can make one.
var NewShell func(n *Node) any

// Shell returns the public form of n. It is made when it is first asked for, and stays the same.
func (n *Node) Shell() any {
	if n.shell == nil && NewShell != nil {
		n.shell = NewShell(n)
	}
	return n.shell
}

// Tree returns the tree that n belongs to.
func (n *Node) Tree() *Tree {
	return n.tree
}
