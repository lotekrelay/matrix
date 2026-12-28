package harness

import (
	"strings"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/graphics"
)

// show returns what is on a screen for a message, without the blank rows at the end of it.
func show(screen *graphics.Buffer) string {
	text := strings.TrimRight(screen.String(), "\n")
	if text == "" {
		return "The screen is blank."
	}
	return "The screen:\n" + indent(text, "  | ")
}

// indent returns text with prefix ahead of every line.
func indent(text, prefix string) string {
	return prefix + strings.ReplaceAll(text, "\n", "\n"+prefix)
}

// trace returns where an error comes from, to follow after it.
func trace(info element.ErrorInfo) string {
	text := ""
	for _, part := range [...]string{info.ComponentStack, info.Stack} {
		if part = strings.Trim(part, "\n"); part != "" {
			text += "\n\n" + part
		}
	}
	return text
}
