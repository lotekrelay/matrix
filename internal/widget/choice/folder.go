package choice

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// file is an entry of a directory.
type file struct {
	path   string
	name   string
	isDir  bool // Also of a link to one.
	up     bool // It is the directory around, which is listed first.
	hidden bool
	size   int64
	mode   string
}

// folder is what there is in a directory.
type folder struct {
	dir   string // Its absolute path.
	files []file // Directories first.
	err   error  // Why there are no files, or not all of them.
}

// readFolder reads a directory. What goes wrong is part of what it returns, to show it in place. It takes as long as
// the disk does, so it is not for the goroutine that renders.
func readFolder(ctx context.Context, dir string) *folder {
	f := &folder{dir: dir}
	if f.dir, f.err = filepath.Abs(cmp.Or(dir, ".")); f.err != nil {
		return f
	}
	if parent := filepath.Dir(f.dir); parent != f.dir {
		f.files = append(f.files, file{path: parent, name: "..", isDir: true, up: true})
	}
	var entries []fs.DirEntry
	entries, f.err = os.ReadDir(f.dir)
	from := len(f.files)
	for _, entry := range entries {
		if ctx.Err() != nil {
			break // Nobody waits for it any more.
		}
		f.files = append(f.files, readFile(f.dir, entry))
	}
	slices.SortFunc(f.files[from:], func(a, b file) int {
		if a.isDir != b.isDir {
			if a.isDir {
				return -1
			}
			return 1
		}
		return cmp.Or(
			strings.Compare(strings.ToLower(a.name), strings.ToLower(b.name)), strings.Compare(a.name, b.name))
	})
	return f
}

func readFile(dir string, entry fs.DirEntry) file {
	name := entry.Name()
	f := file{path: filepath.Join(dir, name), name: name, isDir: entry.IsDir()}
	f.hidden = isHidden(f.path, name)
	info, err := entry.Info()
	if entry.Type()&fs.ModeSymlink != 0 {
		// A link that leads nowhere is listed as itself.
		if target, failed := os.Stat(f.path); failed == nil {
			info, err = target, nil
		}
	}
	if err == nil {
		f.isDir, f.size, f.mode = info.IsDir(), info.Size(), info.Mode().String()
	}
	return f
}

// reasonOf returns why something has failed, without the path, which shows anyway.
func reasonOf(err error) error {
	var at *fs.PathError
	if errors.As(err, &at) && at.Err != nil {
		return at.Err
	}
	return err
}

// resolvePath returns the directory that typed names, as seen from the directory dir.
func resolvePath(typed, dir string) string {
	typed = strings.TrimSpace(typed)
	if rest, ok := strings.CutPrefix(typed, "~"); ok && (rest == "" || os.IsPathSeparator(rest[0])) {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, rest)
		}
	}
	if !filepath.IsAbs(typed) {
		return filepath.Join(dir, typed)
	}
	return filepath.Clean(typed)
}

// extensionsOf returns extensions in lower case, each with its dot.
func extensionsOf(extensions []string) []string {
	var all []string
	for _, ext := range extensions {
		if ext = strings.TrimLeft(strings.ToLower(strings.TrimSpace(ext)), "."); ext != "" {
			all = append(all, "."+ext)
		}
	}
	return all
}

// hasExtension reports whether name ends in one of extensions, such as ".tar.gz", or whether there are none to end in.
func hasExtension(name string, extensions []string) bool {
	name = strings.ToLower(name)
	return len(extensions) == 0 ||
		slices.ContainsFunc(extensions, func(ext string) bool { return strings.HasSuffix(name, ext) })
}
