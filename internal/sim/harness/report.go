package harness

import (
	"strings"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/graphics"
)

// show formats screen for failure output with trailing blank lines trimmed.
func show(screen *graphics.Buffer) string {
	text := strings.TrimRight(screen.String(), "\n")
	if text == "" {
		return "The screen is blank."
	}
	return "The screen:\n" + indent(text, "  | ")
}

// indent prefixes every line of text with prefix.
func indent(text, prefix string) string {
	return prefix + strings.ReplaceAll(text, "\n", "\n"+prefix)
}

// trace formats the component and goroutine stacks from info for error messages.
func trace(info element.ErrorInfo) string {
	text := ""
	for _, part := range [...]string{info.ComponentStack, info.Stack} {
		if part = strings.Trim(part, "\n"); part != "" {
			text += "\n\n" + part
		}
	}
	return text
}
