// Package late is behind event.Listen, which adds listeners to elements that are on the screen already. It is a package
// of its own because package dispatch, which calls the listeners, builds on package event.
package late

import (
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/internal/runtime/handle"
)

// Owner is the Owner of a [dom.Tree] and of its [fiber.Root], as far as this package needs it.
type Owner interface {
	// Do runs fn on the goroutine that has the tree, and waits for it.
	Do(fn func())

	// Listen has listeners, an *event.Listeners, hear the events of whatever nodes returns, until remove is called.
	Listen(nodes func() []*dom.Node, listeners any) (remove func())
}

// Listen is event.Listen. It takes the listeners as an *event.Listeners.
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
