//go:build !windows

package choice

import "strings"

// isHidden reports whether name is a hidden file (dotfile on non-Windows systems).
func isHidden(_, name string) bool { return strings.HasPrefix(name, ".") }
