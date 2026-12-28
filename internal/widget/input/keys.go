package input

import (
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/edit"
	typed "github.com/lotekrelay/matrix/internal/input"
	"github.com/lotekrelay/matrix/internal/runtime/handle"
)

// key does what a key does in every text field, and reports whether that is anything.
func (m *editor) key(ev *event.KeyEvent, readOnly bool) bool {
	if m.copyBy(ev, readOnly) {
		return true
	}
	if motion, ok := motionOf(ev); ok {
		extend := ev.Key != event.KeyRune && ev.Mod.Has(event.ModShift)
		m.act(func(e *edit.Editor) { ok = e.Move(motion, extend) })
		return ok
	}
	if ev.Matches("alt+a") {
		m.act(func(e *edit.Editor) { e.SelectUnit(edit.All) })
		return true
	}
	if readOnly {
		return false
	}
	change := changeOf(ev)
	if change != nil {
		m.act(change)
	}
	return change != nil
}

// motionOf returns where a key takes the caret. With Shift it selects on the way, except for the letters.
func motionOf(ev *event.KeyEvent) (m edit.Motion, ok bool) {
	ctrl := ev.Mod&^event.ModShift == event.ModCtrl
	if ev.Key != event.KeyRune && ev.Mod&^event.ModShift != 0 && !ctrl {
		return 0, false
	}
	switch ev.Key {
	case event.KeyLeft:
		return either(ctrl, edit.WordBack, edit.Back), true
	case event.KeyRight:
		return either(ctrl, edit.WordForward, edit.Forward), true
	case event.KeyHome:
		return either(ctrl, edit.TextStart, edit.LineStart), true
	case event.KeyEnd:
		return either(ctrl, edit.TextEnd, edit.LineEnd), true
	case event.KeyUp:
		return edit.RowUp, !ctrl
	case event.KeyDown:
		return edit.RowDown, !ctrl
	case event.KeyPageUp:
		return edit.PageUp, !ctrl
	case event.KeyPageDown:
		return edit.PageDown, !ctrl
	case event.KeyRune:
		return letterMotion(ev)
	}
	return 0, false
}

func either(first bool, a, b edit.Motion) edit.Motion {
	if first {
		return a
	}
	return b
}

func letterMotion(ev *event.KeyEvent) (m edit.Motion, ok bool) {
	switch {
	case ev.Mod == 0:
	case ev.Matches("ctrl+b"):
		return edit.Back, true
	case ev.Matches("ctrl+f"):
		return edit.Forward, true
	case ev.Matches("alt+b"):
		return edit.WordBack, true
	case ev.Matches("alt+f"):
		return edit.WordForward, true
	case ev.Matches("ctrl+a"):
		return edit.LineStart, true
	case ev.Matches("ctrl+e"):
		return edit.LineEnd, true
	}
	return 0, false
}

// changeOf returns what a key does to the text, or nil if it is not one for that.
func changeOf(ev *event.KeyEvent) func(e *edit.Editor) {
	if content := typed.Text(ev); content != "" {
		return func(e *edit.Editor) { e.Type(content) }
	}
	switch {
	case ev.Matches("ctrl+z"):
		return (*edit.Editor).Undo
	case ev.Matches("ctrl+y"), ev.Matches("ctrl+shift+z"):
		return (*edit.Editor).Redo
	}
	if motion, ok := deletionOf(ev); ok {
		return func(e *edit.Editor) { e.Delete(motion) }
	}
	return nil
}

// deletionOf returns up to where a key deletes the text.
func deletionOf(ev *event.KeyEvent) (m edit.Motion, ok bool) {
	switch {
	case ev.Matches("backspace"), ev.Matches("shift+backspace"):
		return edit.Back, true
	case ev.Matches("delete"), ev.Matches("shift+delete"), ev.Matches("ctrl+d"):
		return edit.Forward, true
	case ev.Matches("ctrl+w"), ev.Matches("ctrl+backspace"), ev.Matches("alt+backspace"):
		return edit.WordBack, true
	case ev.Matches("alt+d"), ev.Matches("ctrl+delete"):
		return edit.WordForward, true
	case ev.Matches("ctrl+u"):
		return edit.LineStart, true
	case ev.Matches("ctrl+k"):
		return edit.LineEnd, true
	}
	return 0, false
}

// copyBy copies or cuts the selection if ev is a key for that and there is one. What is masked is not given away, but
// the key does nothing else either.
func (m *editor) copyBy(ev *event.KeyEvent, readOnly bool) bool {
	cut := ev.Matches("ctrl+x") || ev.Matches("shift+delete")
	if !cut && !ev.Matches("ctrl+c") || !m.live.HasSelection() {
		return false
	}
	content, n := m.live.Selected(), handle.NodeOf(m.host.Current)
	switch {
	case content == "":
	case cut && !readOnly:
		if m.root.Cut(n, content) {
			m.act(func(e *edit.Editor) { e.Insert("") })
		}
	default:
		m.root.Copy(n, content)
	}
	return true
}

// completeBy completes the text, or goes to another completion, if ev is a key for that and there is one.
func (m *editor) completeBy(ev *event.KeyEvent, values []string) (done bool) {
	if len(values) == 0 {
		return false
	}
	by := 0
	switch {
	case ev.Mod == 0 && (ev.Key == event.KeyTab || ev.Key == event.KeyRight):
	case ev.Matches("ctrl+n"):
		by = 1
	case ev.Matches("ctrl+p"):
		by = -1
	default:
		return false
	}
	m.act(func(e *edit.Editor) {
		if by == 0 {
			done = e.Complete(values)
		} else {
			done = e.PickCompletion(values, by)
		}
	})
	return done
}
