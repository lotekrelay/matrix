package list

import (
	"fmt"
	"hash/fnv"
	"slices"
	"strconv"
	"strings"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/internal/uni"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// TreeProps holds the properties for component.Tree.
type TreeProps[T any, E widget.EntryShape[T]] struct {
	Collection[T, E]
	Children   func(item T) []T
	Leaf       func(item T) bool
	Expanded   state.Prop[[]string]
	Render     func(E) element.Node
	Branches   style.Frame
	OpenIcon   widget.Icon
	ClosedIcon widget.Icon
}

// Tree implements component.Tree.
func Tree[T any, E widget.EntryShape[T]](p TreeProps[T, E]) *element.Element {
	return widget.Render("Tree", p.Key, renderTree[T, E], p)
}

// renderTree forwards a fresh pointer to p so renderBranches sees a new
// dependency value on every parent render, since Children(item) may return
// updated results even when top-level props appear unchanged.
func renderTree[T any, E widget.EntryShape[T]](_ *state.Ctx, p TreeProps[T, E]) element.Node {
	return widget.Render("Branches", "", renderBranches[T, E], &p)
}

// node represents a visible flattened item in a [tree].
type node[T any] struct {
	item   T
	key    string
	index  int // Position among siblings.
	parent int // Parent's row index, or -1 for root items.
	depth  int
	open   bool
	last   bool   // True if this is the final sibling under its parent.
	before string // Ancestor guide markers: '|' for continuing branches, ' ' otherwise.

	below []T
	asked bool // True once Children has been evaluated and cached in below.
}

// tree holds the flattened list of visible nodes in display order.
type tree[T any] struct {
	children func(item T) []T
	leaf     func(item T) bool
	keyOf    func(item T) string
	nodes    []node[T]

	matching int // Count of nodes directly matching the active search query.
	lead     int // Row index of the first directly matching node.

	asked string // Single-entry cache for the last key passed to row.
	found int
}

// row returns the row index of key, or -1 if absent, checking hint index near first.
func (t *tree[T]) row(key string, near int) int {
	if key == "" {
		return -1
	}
	if near >= 0 && near < len(t.nodes) && t.nodes[near].key == key {
		return near
	}
	if key != t.asked {
		t.asked, t.found = key, slices.IndexFunc(t.nodes, func(n node[T]) bool { return n.key == key })
	}
	return t.found
}

// childrenOf lazily loads and caches the children of n.
func (t *tree[T]) childrenOf(n *node[T]) []T {
	if !n.asked {
		n.asked = true
		if t.children != nil && (t.leaf == nil || !t.leaf(n.item)) {
			n.below = t.children(n.item)
		}
	}
	return n.below
}

// isBranch reports whether n has or can have child items.
func (t *tree[T]) isBranch(n *node[T]) bool {
	if t.leaf != nil && !n.asked {
		return t.children != nil && !t.leaf(n.item)
	}
	return len(t.childrenOf(n)) > 0
}

// keyIn returns the key for the i-th child under parent. When keyOf is nil,
// keys use dotted index paths ("parent.i") so sibling indices stay unique across branches.
func (t *tree[T]) keyIn(item T, parent string, i int) string {
	if t.keyOf == nil && parent != "" {
		return parent + "." + strconv.Itoa(i)
	}
	return keyIn(t.keyOf, item, i)
}

// grow appends visible items and their expanded descendants to t.nodes.
// If shows is non-nil, it filters which keys appear and forces ancestor nodes
// open when matching descendants exist.
func (t *tree[T]) grow(
	items []T, parent, depth int, expanded map[string]bool, shows func(key string) (show, open bool),
) {
	above := ""
	if parent >= 0 {
		above = t.nodes[parent].key
	}
	last := -1
	for i, item := range items {
		n := node[T]{item: item, key: t.keyIn(item, above, i), index: i, parent: parent, depth: depth}
		n.open = expanded[n.key]
		if shows != nil {
			show, open := shows(n.key)
			if !show {
				continue
			}
			n.open = n.open || open
		}
		last = len(t.nodes)
		t.nodes = append(t.nodes, n)
		if n.open {
			below := t.childrenOf(&t.nodes[last])
			t.grow(below, last, depth+1, expanded, shows)
		}
	}
	if last >= 0 {
		t.nodes[last].last = true
	}
}

// connect computes the ancestor guide-line strings for every node.
func (t *tree[T]) connect() {
	for i := range t.nodes {
		n := &t.nodes[i]
		if n.parent < 0 {
			continue
		}
		up := &t.nodes[n.parent]
		if n.before = up.before; up.parent >= 0 {
			if up.last {
				n.before += " "
			} else {
				n.before += "|"
			}
		}
	}
}

// search walks roots to find items matching query and their ancestors, returning
// a predicate called in top-down order during [tree.grow].
func (t *tree[T]) search(roots []T, query string, textOf func(item T) string) func(key string) (show, open bool) {
	const matches, leads = 1, 2
	q, found, path := uni.NewQuery(query), make(map[string]int), make(map[string]bool)
	var visit func(items []T, above string) (some bool)
	visit = func(items []T, above string) (some bool) {
		for i, item := range items {
			key := t.keyIn(item, above, i)
			if path[key] {
				continue // Break reference cycles.
			}
			path[key] = true
			n := node[T]{item: item}
			how := 0
			if q.Matches(textIn(textOf, item)) {
				how = matches
			}
			if visit(t.childrenOf(&n), key) {
				how |= leads
			}
			delete(path, key)
			if how != 0 {
				found[key], some = how, true
			}
		}
		return some
	}
	visit(roots, "")
	return func(key string) (show, open bool) {
		if found[key]&matches != 0 {
			if t.matching++; t.matching == 1 {
				t.lead = len(t.nodes)
			}
		}
		return found[key] != 0, found[key]&leads != 0
	}
}

func renderBranches[T any, E widget.EntryShape[T]](c *state.Ctx, p *TreeProps[T, E]) element.Node {
	th := widget.UseTheme(c)
	expanded := state.UseBinding(c, p.Expanded)
	v := p.pane(c, "Tree")
	v.Props, v.rowRole = v.As("tree"), "treeitem"
	if p.Branches != "" && p.Branches != style.FrameHidden && p.Branches != style.FrameNone {
		v.pad = 0 // Keep branch guide lines continuous between rows.
	}
	if widget.Fills(&p.Style) {
		v.FlexGrow = 1
	}
	t := state.UseMemo(c, func() *tree[T] {
		t := &tree[T]{children: p.Children, leaf: p.Leaf, keyOf: p.ItemKey}
		open := make(map[string]bool)
		for _, key := range expanded.Get() {
			open[key] = true
		}
		var shows func(key string) (show, open bool)
		if v.search != "" {
			shows = t.search(p.Items, v.search, p.ItemText)
		}
		t.grow(p.Items, -1, 0, open, shows)
		t.connect()
		return t
	}, state.On(p, expanded.Get(), v.search))

	v.rows, v.found, v.lead, v.basis = len(t.nodes), t.matching, t.lead, t
	v.find = func(key string) int { return t.row(key, v.mem.near) }
	v.key = func(row int) string { return t.nodes[row].key }
	if p.Idle != nil {
		v.idle = func(row int) bool { return p.Idle(t.nodes[row].item) }
	}
	entry := func(row int, s style.State) widget.Entry[T] {
		n := &t.nodes[row]
		return p.entry(v, n.item, n.key, n.index, n.depth, s|style.Expanded.If(n.open && t.isBranch(n)))
	}
	p.tell(v, entry)
	toggle := func(row int) { t.toggle(&t.nodes[row], expanded) }
	activate := v.activate
	v.activate = func(row int) {
		toggle(row)
		if activate != nil {
			activate(row)
		}
	}
	v.keys = func(ev *event.KeyEvent, at int) bool { return t.press(v, ev, at, toggle) }

	b := branchesOf(p.Branches, p.OpenIcon, p.ClosedIcon)
	v.custom, v.look = p.Render != nil, style.Style{FlexDirection: style.Row}
	v.draw = func(row int, s style.State, _ style.Border) []element.Node {
		n, e := &t.nodes[row], entry(row, s)
		content := p.label(&e)
		if p.Render != nil {
			content = widget.Host("Content", widget.Props{Style: style.Style{FlexGrow: 1, MinWidth: style.Zero}},
				p.Render(widget.EntryAs[E](e)))
		}
		return []element.Node{b.draw(th, twig{
			before: n.before, depth: n.depth, last: n.last, branch: t.isBranch(n), open: n.open,
		}), content}
	}
	return v.render(c)
}

// toggle expands or collapses branch node n.
func (t *tree[T]) toggle(n *node[T], expanded state.Binding[[]string]) {
	if !t.isBranch(n) {
		return
	}
	expanded.Update(func(keys []string) []string { return toggled(keys, n.key) })
}

// toggled returns a copy of keys with key removed if present or appended if absent.
func toggled(keys []string, key string) []string {
	if i := slices.Index(keys, key); i >= 0 {
		return slices.Delete(slices.Clone(keys), i, i+1)
	}
	return append(slices.Clip(keys), key)
}

// press handles tree-specific keys for the selected row at: Space activates,
// Right expands or moves to the first child, and Left collapses or moves to the parent.
func (t *tree[T]) press(v *pane, ev *event.KeyEvent, at int, toggle func(row int)) bool {
	if ev.Mod != 0 || v.isIdle(at) {
		return false
	}
	n := &t.nodes[at]
	to := at
	switch ev.Key {
	case event.KeySpace:
		if !ev.Repeat {
			v.choose(at)
			v.activate(at)
		}
		return true
	case event.KeyRight:
		if t.isBranch(n) && !n.open {
			toggle(at)
			return true
		}
		if at+1 < len(t.nodes) && t.nodes[at+1].parent == at {
			to = at + 1
		}
	case event.KeyLeft:
		if t.isBranch(n) && n.open {
			toggle(at)
			return true
		}
		to = n.parent
	}
	if to < 0 || to == at || v.isIdle(to) {
		return false
	}
	v.choose(to)
	v.mem.reveal(to, v.margin, style.AlignAuto)
	return true
}

// branches holds the guide-line glyphs and expand/collapse icons drawn before tree rows.
type branches struct {
	across, down  string
	joint, corner string // Tee glyph for non-last children and corner glyph for the last child.
	open, closed  string
	step          int // Indent width per level: icon width plus 1 space, aligning child guides under parent icons.
}

func branchesOf(frame style.Frame, open, closed widget.Icon) *branches {
	b := &branches{open: open.Glyph(), closed: closed.Glyph()}
	if b.open == "" {
		b.open = widget.IconChevronDown.Glyph()
	}
	if b.closed == "" {
		b.closed = widget.IconChevronRight.Glyph()
	}
	b.step = max(text.Width(b.open), text.Width(b.closed)) + 1
	glyphs := []rune(string(frame))
	if len(glyphs) != 8 || frame == style.FrameHidden {
		return b
	}
	b.across, b.down, b.corner = string(glyphs[1]), string(glyphs[3]), string(glyphs[5])
	switch b.joint = b.down; b.down {
	case "│", "┆":
		b.joint = "├"
	case "┃":
		b.joint = "┣"
	case "║":
		b.joint = "╠"
	}
	return b
}

// twig captures the per-row inputs needed to render branch guides and disclosure icons.
type twig struct {
	before       string // Ancestor guide string copied from node.before.
	depth        int
	last         bool
	branch, open bool
}

// draw renders the guide lines and disclosure icon for a row, extending vertical
// guides down across all lines of multi-line rows.
func (b *branches) draw(th *style.Theme, t twig) element.Node {
	id := fnv.New64a()
	_, _ = fmt.Fprint(id, t, *b)
	return widget.Drawing("Branches", widget.Props{Style: style.Style{
		Width: style.Cells((t.depth + 1) * b.step), AlignSelf: style.Stretch, FlexShrink: style.Off, Ornament: style.On,
	}}, dom.Picture{Revision: id.Sum64(), Cells: func(g *graphics.Buffer) {
		put := func(level, y int, glyphs string, color style.Color) {
			g.Write(style.Point{X: level * b.step, Y: y}, text.Span{Text: glyphs, Ink: style.Ink{FG: color}})
		}
		if b.down != "" {
			for y := range g.H {
				for level, mark := range t.before {
					if mark == '|' {
						put(level, y, b.down, th.Border)
					}
				}
				if t.depth > 0 && y > 0 && !t.last {
					put(t.depth-1, y, b.down, th.Border)
				}
				if t.branch && t.open && y > 0 {
					put(t.depth, y, b.down, th.Border)
				}
			}
			if t.depth > 0 {
				turn, length := b.joint, b.step-1
				if t.last {
					turn = b.corner
				}
				if !t.branch {
					length += b.step - 1 // Extend horizontal connector into the unused icon slot for leaf nodes.
				}
				put(t.depth-1, 0, turn+strings.Repeat(b.across, length), th.Border)
			}
		}
		if t.branch {
			icon := b.closed
			if t.open {
				icon = b.open
			}
			put(t.depth, 0, icon, th.FGSecondary)
		}
	}})
}
