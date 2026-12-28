package session

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"unicode"
)

// Open opens address with the program that the user has for it. It returns once that is started. The address must have
// a scheme, such as https or mailto. A file can be a program, which some systems run, so an address that comes from
// elsewhere is for the caller to check.
func Open(address string) error {
	if strings.ContainsFunc(address, unicode.IsControl) {
		return errors.New("matrix: opening a URL: it has control characters")
	}
	u, err := url.Parse(address)
	if err != nil {
		return fmt.Errorf("matrix: opening a URL: %w", err)
	}
	// A scheme of one letter is a drive.
	if len(u.Scheme) < 2 {
		return fmt.Errorf("matrix: opening a URL: %q has no scheme", address)
	}
	if err := open(address); err != nil {
		return fmt.Errorf("matrix: opening a URL: %w", err)
	}
	return nil
}
