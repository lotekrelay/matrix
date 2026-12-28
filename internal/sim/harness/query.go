package harness

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/style"
)

const (
	maxListed = 20 // Elements that a message lists.
	maxQuoted = 60 // Characters of a text that it quotes.
)

// Query describes an element to look for. It has the fields of utility.Query, and those that are not set do not matter.
type Query struct {
	ID    string
	Role  string
	Label string
	Text  string
	State style.State
}

// Get returns the element that q describes. It fails the test if there is none, or more than one.
func (h *Harness) Get(q Query) *element.Host {
	h.Helper()
	found := h.Find(q)
	switch len(found) {
	case 0:
		h.Fatalf("there is no element with %v%s\n%s", q, h.gone(), h.candidates(q))
		return nil
	case 1:
		return found[0]
	}
	h.Fatalf("there are %d elements with %v:\n%s", len(found), q, list(found))
	return nil
}

// Find returns all elements that q describes, in the order of the tree. The text of an element is also in everything
// around it, so of elements inside of each other that q describes by their text only the innermost ones count.
func (h *Harness) Find(q Query) (found []*element.Host) {
	h.Helper()
	h.check()
	for _, host := range h.hosts() {
		if !q.describes(host) {
			continue
		}
		// What is around host comes right before it.
		for q.Text != "" && len(found) > 0 && found[len(found)-1].Contains(host) {
			found = found[:len(found)-1]
		}
		found = append(found, host)
	}
	return found
}

// ExpectText fails the test if want is not on the screen.
func (h *Harness) ExpectText(want string) {
	h.Helper()
	if !h.check() {
		return
	}
	if screen := h.Screen(); !strings.Contains(screen.String(), want) {
		h.Fatalf("%q is not on the screen%s\n%s", want, h.gone(), show(screen))
	}
}

// hosts returns all elements that are on the screen or can be scrolled there.
func (h *Harness) hosts() (hosts []*element.Host) {
	h.rt.Look(func() {
		tree := h.rt.Tree()
		tree.Walk(func(n *dom.Node) bool {
			if n != tree.Root() && n.Portal() == nil {
				if !n.Shown() {
					return false
				}
				hosts = append(hosts, n.Shell().(*element.Host))
			}
			return true
		})
	})
	return hosts
}

func (q *Query) describes(host *element.Host) bool {
	return (q.ID == "" || host.ID() == q.ID) &&
		(q.Role == "" || host.Role() == q.Role) &&
		(q.Label == "" || host.Label() == q.Label) &&
		host.State().Has(q.State) &&
		(q.Text == "" || strings.Contains(host.Text(), q.Text))
}

// String returns the fields that are set, for a message.
func (q Query) String() string {
	var parts []string
	add := func(name, value string) {
		if value != "" {
			parts = append(parts, fmt.Sprintf("%s %q", name, value))
		}
	}
	add("ID", q.ID)
	add("role", q.Role)
	add("label", q.Label)
	add("text", q.Text)
	if q.State != 0 {
		parts = append(parts, "state "+q.State.String())
	}
	if len(parts) == 0 {
		return "any properties"
	}
	return strings.Join(parts, ", ")
}

// candidates returns what may have been meant by q, which describes nothing: the elements that come closest to it, or
// else all that have a name, or else the screen.
func (h *Harness) candidates(q Query) string {
	type candidate struct {
		host  *element.Host
		score int
	}
	var near []candidate
	var named []*element.Host
	for _, host := range h.hosts() {
		if score := q.resemblance(host); score > 0 {
			near = append(near, candidate{host, score})
		}
		if host.ID() != "" || host.Role() != "" || host.Label() != "" {
			named = append(named, host)
		}
	}
	switch {
	case len(near) > 0:
		slices.SortStableFunc(near, func(a, b candidate) int { return cmp.Compare(b.score, a.score) })
		hosts := make([]*element.Host, len(near))
		for i, c := range near {
			hosts[i] = c.host
		}
		return "Similar ones:\n" + list(hosts)
	case len(named) > 0:
		return "There are only:\n" + list(named)
	}
	return show(h.Screen())
}

// resemblance returns how close host comes to what q describes, and 0 if they have nothing in common.
func (q *Query) resemblance(host *element.Host) (score int) {
	compare := func(want, got string) {
		switch {
		case want == "" || got == "":
		case got == want:
			score += 2
		case strings.Contains(strings.ToLower(got), strings.ToLower(want)),
			strings.Contains(strings.ToLower(want), strings.ToLower(got)):
			score++
		}
	}
	compare(q.ID, host.ID())
	compare(q.Role, host.Role())
	compare(q.Label, host.Label())
	if text := host.Text(); q.Text != "" && strings.Contains(strings.ToLower(text), strings.ToLower(q.Text)) {
		score++
	}
	if q.State != 0 && host.State().Has(q.State) {
		score++
	}
	return score
}

// list returns a line about each of hosts, unless there are too many.
func list(hosts []*element.Host) string {
	lines := make([]string, 0, min(len(hosts), maxListed)+1)
	for _, host := range hosts[:min(len(hosts), maxListed)] {
		lines = append(lines, describe(host))
	}
	if more := len(hosts) - maxListed; more > 0 {
		lines = append(lines, fmt.Sprintf("and %d more", more))
	}
	return indent(strings.Join(lines, "\n"), "  - ")
}

// describe returns what there is to know about host, in the words of a [Query].
func describe(host *element.Host) string {
	about := Query{ID: host.ID(), Role: host.Role(), Label: host.Label(), Text: host.Text(), State: host.State()}
	if text := []rune(about.Text); len(text) > maxQuoted {
		about.Text = string(text[:maxQuoted]) + "…"
	}
	line := host.Tag()
	if about != (Query{}) {
		line += " with " + about.String()
	}
	r := host.Layout().Bounds
	return line + fmt.Sprintf(", %dx%d at (%d,%d)", r.W, r.H, r.X, r.Y)
}
