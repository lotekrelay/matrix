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

// file represents a single directory entry.
type file struct {
	path   string
	name   string
	isDir  bool // True for directories and symlinks pointing to directories.
	hidden bool
	size   int64
	mode   string
}

// folder holds the contents and status of a read directory.
type folder struct {
	dir   string // Resolved absolute path.
	files []file // Sorted directories first, then case-insensitively by name.
	err   error  // Error from resolving or reading the directory, if any.
}

// readFolder reads and sorts the entries of dir, recording any I/O error on
// the returned folder for inline display. Call off the render goroutine.
func readFolder(ctx context.Context, dir string) *folder {
	f := &folder{dir: dir}
	if f.dir, f.err = filepath.Abs(cmp.Or(dir, ".")); f.err != nil {
		return f
	}
	var entries []fs.DirEntry
	entries, f.err = os.ReadDir(f.dir)
	for _, entry := range entries {
		if ctx.Err() != nil {
			break
		}
		f.files = append(f.files, readFile(f.dir, entry))
	}
	slices.SortFunc(f.files, func(a, b file) int {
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
		// Follow symlinks; keep the symlink's own metadata if the target is broken.
		if target, failed := os.Stat(f.path); failed == nil {
			info, err = target, nil
		}
	}
	if err == nil {
		f.isDir, f.size, f.mode = info.IsDir(), info.Size(), info.Mode().String()
	}
	return f
}

// reasonOf unwraps fs.PathError so inline errors omit the redundant path prefix.
func reasonOf(err error) error {
	var at *fs.PathError
	if errors.As(err, &at) && at.Err != nil {
		return at.Err
	}
	return err
}

// resolvePath expands "~" and resolves relative paths against dir.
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

// extensionsOf normalizes file extensions to lowercase with a leading dot.
func extensionsOf(extensions []string) []string {
	var all []string
	for _, ext := range extensions {
		if ext = strings.TrimLeft(strings.ToLower(strings.TrimSpace(ext)), "."); ext != "" {
			all = append(all, "."+ext)
		}
	}
	return all
}

// hasExtension reports whether name matches any suffix in extensions
// (such as ".tar.gz"), or returns true if extensions is empty.
func hasExtension(name string, extensions []string) bool {
	name = strings.ToLower(name)
	return len(extensions) == 0 ||
		slices.ContainsFunc(extensions, func(ext string) bool { return strings.HasSuffix(name, ext) })
}
