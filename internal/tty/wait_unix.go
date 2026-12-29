//go:build unix && !darwin

package tty

// waitReadable blocks until in or wake is readable.
func waitReadable(in, wake int) (readiness, error) {
	return pollReadable(in, wake)
}
