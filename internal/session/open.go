package session

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"unicode"
)

// Open launches the system handler for address and returns once the handler starts.
// address must include a URL scheme such as https or mailto. Callers should validate
// untrusted addresses before calling Open, because file URLs may execute programs on some systems.
func Open(address string) error {
	if strings.ContainsFunc(address, unicode.IsControl) {
		return errors.New("matrix: opening a URL: it has control characters")
	}
	u, err := url.Parse(address)
	if err != nil {
		return fmt.Errorf("matrix: opening a URL: %w", err)
	}
	// Reject single-letter schemes (such as Windows drive letters).
	if len(u.Scheme) < 2 {
		return fmt.Errorf("matrix: opening a URL: %q has no scheme", address)
	}
	if err := open(address); err != nil {
		return fmt.Errorf("matrix: opening a URL: %w", err)
	}
	return nil
}
