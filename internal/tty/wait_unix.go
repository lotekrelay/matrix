//go:build unix && !darwin

package tty

// waitReadable waits until in or wake can be read.
func waitReadable(in, wake int) (readiness, error) {
	return pollReadable(in, wake)
}
