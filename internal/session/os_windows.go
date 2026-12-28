package session

import (
	"os"

	"golang.org/x/sys/windows"
)

// interruptSignals are those that keys send to every program on the console.
var interruptSignals = []os.Signal{os.Interrupt}

func open(address string) error {
	file, err := windows.UTF16PtrFromString(address)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, nil, file, nil, nil, windows.SW_SHOWNORMAL)
}
