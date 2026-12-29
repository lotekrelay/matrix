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

// editWith writes value to a temporary file, launches the user's external
// editor via run, and returns the resulting file contents.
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

// editorFor resolves the editor command from $VISUAL, $EDITOR, or standard
// platform defaults and returns an [exec.Cmd] targeting path.
func editorFor(path string) (*exec.Cmd, error) {
	command := cmp.Or(strings.TrimSpace(os.Getenv("VISUAL")), strings.TrimSpace(os.Getenv("EDITOR")))
	windows := runtime.GOOS == "windows"
	switch {
	case command != "" && windows:
		name, arguments := splitCommand(command)
		return exec.Command(name, append(strings.Fields(arguments), path)...), nil
	case command != "":
		// Delegate to sh so flags and quoted arguments in $VISUAL/$EDITOR parse properly.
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

// splitCommand splits a Windows command string into executable name and
// trailing arguments, respecting double-quoted paths containing spaces.
func splitCommand(command string) (name, arguments string) {
	if quoted, ok := strings.CutPrefix(command, `"`); ok {
		name, arguments, _ = strings.Cut(quoted, `"`)
		return name, arguments
	}
	name, arguments, _ = strings.Cut(command, " ")
	return name, arguments
}
