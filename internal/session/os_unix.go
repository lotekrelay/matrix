//go:build unix

package session

import (
	"os"
	"os/exec"
	"runtime"
	"syscall"
)

// interruptSignals are those that keys send to every program on the terminal.
var interruptSignals = []os.Signal{os.Interrupt, syscall.SIGQUIT}

// openers returns the commands that open a URL, the best one first.
func openers() [][]string {
	switch {
	case runtime.GOOS == "darwin":
		return [][]string{{"open"}}
	case os.Getenv("WSL_DISTRO_NAME") != "":
		// The browser is most likely the one of Windows.
		return [][]string{{"wslview"}, {"rundll32.exe", "url.dll,FileProtocolHandler"}, {"xdg-open"}}
	}
	return [][]string{{"xdg-open"}, {"gio", "open"}}
}

func open(address string) error {
	var firstErr error
	for _, command := range openers() {
		cmd := exec.Command(command[0], append(command[1:], address)...)
		// In a session of its own it does not end with this terminal, and cannot write to it.
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		err := cmd.Start()
		if err == nil {
			go func() { _ = cmd.Wait() }()
			return nil
		}
		if firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}
