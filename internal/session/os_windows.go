package session

import (
	"os"

	"golang.org/x/sys/windows"
)

// interruptSignals are console-generated signals delivered to attached processes.
var interruptSignals = []os.Signal{os.Interrupt}

func open(address string) error {
	file, err := windows.UTF16PtrFromString(address)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, nil, file, nil, nil, windows.SW_SHOWNORMAL)
}
