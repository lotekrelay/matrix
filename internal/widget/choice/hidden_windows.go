//go:build windows

package choice

import (
	"strings"

	"golang.org/x/sys/windows"
)

// isHidden reports whether the file at path is a dotfile or has the Windows
// FILE_ATTRIBUTE_HIDDEN attribute.
func isHidden(path, name string) bool {
	if strings.HasPrefix(name, ".") {
		return true
	}
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return false
	}
	attrs, err := windows.GetFileAttributes(p)
	return err == nil && attrs&windows.FILE_ATTRIBUTE_HIDDEN != 0
}
