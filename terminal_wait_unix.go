//go:build unix && !darwin

package matrix

func waitTTYReadable(inFd, wakeFd int) (inReady, wakeReady, inInvalid bool, err error) {
	return waitTTYReadablePoll(inFd, wakeFd)
}
