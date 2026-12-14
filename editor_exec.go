package matrix

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// ExecCommand abstracts an external interactive command that [Root.ExecCommand] runs while
// temporarily releasing the terminal. Standard [*exec.Cmd] instances are adapted automatically
// via [Root.Exec].
type ExecCommand interface {
	Run() error
	SetStdin(io.Reader)
	SetStdout(io.Writer)
	SetStderr(io.Writer)
}

type execCmdAdapter struct {
	cmd *exec.Cmd
}

func (a execCmdAdapter) Run() error { return a.cmd.Run() }

func (a execCmdAdapter) SetStdin(r io.Reader) {
	if a.cmd.Stdin == nil {
		a.cmd.Stdin = r
	}
}

func (a execCmdAdapter) SetStdout(w io.Writer) {
	if a.cmd.Stdout == nil {
		a.cmd.Stdout = w
	}
}

func (a execCmdAdapter) SetStderr(w io.Writer) {
	if a.cmd.Stderr == nil {
		a.cmd.Stderr = w
	}
}

func (a execCmdAdapter) scrubEnv() {
	a.cmd.Env = stripEnvKey(a.cmd.Env, osc7577TokenEnv)
}

type envScrubber interface {
	scrubEnv()
}

func stripEnvKey(env []string, key string) []string {
	base := env
	if base == nil {
		if os.Getenv(key) == "" {
			return nil
		}
		base = os.Environ()
	}
	out := make([]string, 0, len(base))
	for _, kv := range base {
		k, _, ok := strings.Cut(kv, "=")
		if ok && strings.EqualFold(k, key) {
			continue
		}
		out = append(out, kv)
	}
	return out
}

// OpenEditor builds an [*exec.Cmd] to open path in the user's preferred external editor,
// resolving $VISUAL, then $EDITOR (supporting flags such as `code --wait`), and finally
// falling back to platform defaults (`vi`/`nano` on Unix, `notepad` on Windows).
func OpenEditor(path string) (*exec.Cmd, error) {
	editor := strings.TrimSpace(os.Getenv("VISUAL"))
	if editor == "" {
		editor = strings.TrimSpace(os.Getenv("EDITOR"))
	}
	if editor != "" {
		words := splitShellWords(editor)
		if len(words) > 0 {
			args := make([]string, 0, len(words))
			args = append(args, words[1:]...)
			if path != "" {
				args = append(args, path)
			}
			return exec.Command(words[0], args...), nil
		}
	}

	candidates := []string{"vi", "nano"}
	if runtime.GOOS == "windows" {
		candidates = []string{"notepad"}
	}
	for _, cand := range candidates {
		if bin, err := exec.LookPath(cand); err == nil {
			if path != "" {
				return exec.Command(bin, path), nil
			}
			return exec.Command(bin), nil
		}
	}
	return nil, errors.New("matrix: no editor found (set $VISUAL or $EDITOR)")
}
