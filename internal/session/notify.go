package session

import (
	"fmt"
	"os"
	"strings"
	"sync/atomic"

	"github.com/lotekrelay/matrix/internal/ansi"
	"github.com/lotekrelay/matrix/style"
)

// Notification describes a desktop notification sent through the terminal.
// Its struct layout matches app.Notification for direct conversion.
type Notification struct {
	ID    string     // Optional identifier; replaces an earlier notification with the same ID.
	Title string     // Short notification heading.
	Body  string     // Notification body text.
	Tone  style.Tone // Severity; [style.Danger] maps to urgent.
}

type notifyProtocol uint8

const (
	notifyOSC9   notifyProtocol = iota // iTerm2 single-line notification (OSC 9).
	notifyOSC99                        // Kitty notification with title, body, urgency, and ID (OSC 99).
	notifyOSC777                       // rxvt notification with title and body (OSC 777).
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

// notifications generates unique fallback IDs for OSC 99 notifications without an explicit ID.
var notifications atomic.Uint64

// sequence encodes n using the notification escape sequence supported by caps, or "" if n is empty.
func (n Notification) sequence(caps Caps) string {
	protocol := notifyProtocolOf(caps)
	drop := ";"
	if protocol == notifyOSC99 {
		drop = "" // OSC 99 splits only on the first semicolon.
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
