package input

import (
	"cmp"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

var errNoEditor = errors.New("matrix: there is no editor: set $VISUAL or $EDITOR")

// editWith has the user edit value in an editor that run lends the terminal to, and returns what has come of it.
func editWith(run func(cmd *exec.Cmd) error, value string) (edited string, err error) {
	file, err := os.CreateTemp("", "matrix-*.txt")
	if err != nil {
		return "", err
	}
	defer os.Remove(file.Name())
	_, err = file.WriteString(value)
	if err := errors.Join(err, file.Close()); err != nil {
		return "", err
	}
	cmd, err := editorFor(file.Name())
	if err != nil {
		return "", err
	}
	if err := run(cmd); err != nil {
		return "", err
	}
	content, err := os.ReadFile(file.Name())
	return string(content), err
}

// editorFor returns the command that opens a file in the editor of the user, or in one that is there on most systems.
func editorFor(path string) (*exec.Cmd, error) {
	command := cmp.Or(strings.TrimSpace(os.Getenv("VISUAL")), strings.TrimSpace(os.Getenv("EDITOR")))
	windows := runtime.GOOS == "windows"
	switch {
	case command != "" && windows:
		name, arguments := splitCommand(command)
		return exec.Command(name, append(strings.Fields(arguments), path)...), nil
	case command != "":
		// It can have arguments and quotes, which are for a shell to read.
		return exec.Command("sh", "-c", command+` "$1"`, "sh", path), nil
	}
	known := []string{"vi", "nano"}
	if windows {
		known = []string{"notepad"}
	}
	for _, name := range known {
		if found, err := exec.LookPath(name); err == nil {
			return exec.Command(found, path), nil
		}
	}
	return nil, errNoEditor
}

// splitCommand returns the program that a command runs, and its arguments. A program with a space in it is in quotes.
func splitCommand(command string) (name, arguments string) {
	if quoted, ok := strings.CutPrefix(command, `"`); ok {
		name, arguments, _ = strings.Cut(quoted, `"`)
		return name, arguments
	}
	name, arguments, _ = strings.Cut(command, " ")
	return name, arguments
}
