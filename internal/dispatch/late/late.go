// Package late implements event.Listen for attaching event listeners to mounted elements.
// It exists as a separate package to break the import cycle between event and dispatch.
package late

import (
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/internal/runtime/handle"
)

// Owner is the subset of a [dom.Tree] and fiber root owner required to register listeners.
type Owner interface {
	// Do runs fn synchronously on the goroutine that owns the tree.
	Do(fn func())

	// Listen attaches listeners (an *event.Listeners) to the nodes returned by nodes
	// until remove is called.
	Listen(nodes func() []*dom.Node, listeners any) (remove func())
}

// Listen attaches listeners (an *event.Listeners) to target and returns a
// function that removes them. It backs event.Listen.
func Listen(target element.Mounted, listeners any) (stop func()) {
	owner := ownerOf(target)
	if owner == nil {
		return func() {}
	}
	var remove func()
	owner.Do(func() {
		remove = owner.Listen(func() []*dom.Node { return nodesOf(target) }, listeners)
	})
	return func() {
		if remove != nil {
			owner.Do(remove)
		}
	}
}

func nodesOf(target element.Mounted) (nodes []*dom.Node) {
	for _, h := range target.Hosts() {
		if n := handle.NodeOf(h); n != nil {
			nodes = append(nodes, n)
		}
	}
	return nodes
}

func ownerOf(target element.Mounted) Owner {
	if target == nil {
		return nil
	}
	if nodes := nodesOf(target); len(nodes) > 0 {
		owner, _ := nodes[0].Tree().Owner.(Owner)
		return owner
	}
	if handle.FiberOf == nil {
		return nil
	}
	f := handle.FiberOf(target)
	if f == nil {
		return nil
	}
	owner, _ := f.Root().Owner().(Owner)
	return owner
}
