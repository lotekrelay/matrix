//go:build !windows

package matrix

import "strings"

func isHiddenFile(_ string, name string) bool {
	return strings.HasPrefix(name, ".")
}
