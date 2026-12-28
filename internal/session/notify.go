package session

import (
	"fmt"
	"os"
	"strings"
	"sync/atomic"

	"github.com/lotekrelay/matrix/internal/ansi"
	"github.com/lotekrelay/matrix/style"
)

// Notification is a message to the user. It has the fields of app.Notification, so that one converts.
type Notification struct {
	ID    string     // Identity of the message. It replaces an earlier one with the same ID.
	Title string     // What it is about, in a few words.
	Body  string     // What it says.
	Tone  style.Tone // What it means. [style.Danger] is urgent.
}

// notifyProtocol is a way to have a terminal show a notification.
type notifyProtocol uint8

const (
	notifyOSC9   notifyProtocol = iota // One line of text, of iTerm2.
	notifyOSC99                        // Title, body, urgency and identity, of kitty.
	notifyOSC777                       // Title and body, of rxvt.
)

func notifyProtocolOf(caps Caps) notifyProtocol {
	name := strings.ToLower(caps.Name)
	switch {
	case strings.Contains(name, "kitty"):
		return notifyOSC99
	case containsAny(name, []string{"rxvt", "wezterm", "ghostty", "foot", "vte"}):
		return notifyOSC777
	case name == "" && caps.KittyGraphics && !caps.ITerm2Graphics:
		return notifyOSC99
	}
	return notifyOSC9
}

// notifications counts those without an ID, to tell them apart.
var notifications atomic.Uint64

// sequence returns what shows n on a terminal with caps, or "" if n says nothing.
func (n Notification) sequence(caps Caps) string {
	protocol := notifyProtocolOf(caps)
	drop := ";"
	if protocol == notifyOSC99 {
		drop = "" // Here only the first semicolon counts.
	}
	title, body := ansi.Scrub(n.Title, drop), ansi.Scrub(n.Body, drop)
	if title == "" && body == "" {
		return ""
	}
	switch protocol {
	case notifyOSC99:
		return n.kitty(title, body)
	case notifyOSC777:
		return "\x1b]777;notify;" + title + ";" + body + "\x1b\\"
	}
	if title != "" && body != "" {
		title += ": "
	}
	return "\x1b]9;" + title + body + "\x1b\\"
}

func (n Notification) kitty(title, body string) string {
	id := strings.Map(func(r rune) rune {
		if isWordOr(r, "_-+.") {
			return r
		}
		return '_'
	}, n.ID)
	if id == "" {
		id = fmt.Sprintf("matrix-%d-%d", os.Getpid(), notifications.Add(1))
	}
	urgency := "1"
	if n.Tone == style.Danger {
		urgency = "2"
	}
	head := "\x1b]99;i=" + id + ":u=" + urgency
	switch {
	case body == "":
		return head + ":d=1;" + title + "\x1b\\"
	case title == "":
		return head + ":d=1:p=body;" + body + "\x1b\\"
	}
	return head + ":d=0;" + title + "\x1b\\" + head + ":d=1:p=body;" + body + "\x1b\\"
}
