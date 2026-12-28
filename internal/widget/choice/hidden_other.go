//go:build !windows

package choice

import "strings"

// isHidden reports whether the file at path is one that is not shown without being asked for.
func isHidden(_, name string) bool { return strings.HasPrefix(name, ".") }
