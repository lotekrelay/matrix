//go:build unix

package session

import (
	"os"
	"os/exec"
	"runtime"
	"syscall"
)

// interruptSignals are terminal-generated signals delivered to the foreground process group.
var interruptSignals = []os.Signal{os.Interrupt, syscall.SIGQUIT}

// openers returns candidate URL opener commands in preference order.
func openers() [][]string {
	switch {
	case runtime.GOOS == "darwin":
		return [][]string{{"open"}}
	case os.Getenv("WSL_DISTRO_NAME") != "":
		// Under WSL, prefer opening URLs in the Windows host browser.
		return [][]string{{"wslview"}, {"rundll32.exe", "url.dll,FileProtocolHandler"}, {"xdg-open"}}
	}
	return [][]string{{"xdg-open"}, {"gio", "open"}}
}

func open(address string) error {
	var firstErr error
	for _, command := range openers() {
		cmd := exec.Command(command[0], append(command[1:], address)...)
		// Start in a new session so the child detaches from this controlling terminal.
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
