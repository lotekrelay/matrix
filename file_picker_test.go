package matrix_test

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	m "github.com/nickheyer/matrix"
	"github.com/nickheyer/matrix/matrixtest"
)

func setupFilePickerDir(t *testing.T) string {
	t.Helper()
	root := t.TempDir()

	// Subdirectories (unsorted creation order to verify alphabetical dirs-first sorting).
	for _, d := range []string{"zeta", "alpha", ".hidden_dir"} {
		if err := os.Mkdir(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "alpha", "inside.go"), []byte("package alpha\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "alpha", "notes.txt"), []byte("notes"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Root files with varied sizes and extensions.
	if err := os.WriteFile(filepath.Join(root, "README.md"), bytes.Repeat([]byte("a"), 2048), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "notes.txt"), []byte("plain"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".secret"), []byte("shh"), 0o600); err != nil {
		t.Fatal(err)
	}
	return root
}

func waitFilePickerText(h *matrixtest.Harness, substr string) {
	h.WaitFor(func() bool {
		return !h.Contains("Loading…") && h.Contains(substr)
	}, 2*time.Second)
}

func TestFilePickerNavigationHiddenAndSelection(t *testing.T) {
	root := setupFilePickerDir(t)
	var selected, highlighted string

	h := matrixtest.Render(t, m.FilePicker(m.FilePickerProps{
		Dir:             root,
		ShowSize:        true,
		ShowPermissions: true,
		Height:          12,
		AutoFocus:       true,
		OnSelect:        func(p string) { selected = p },
		OnHighlight:     func(p string) { highlighted = p },
	}), matrixtest.WithSize(72, 16))
	waitFilePickerText(h, "main.go")

	// Directories sorted before files, hidden files excluded initially.
	screen := h.PlainText()
	h.ExpectText("..")
	h.ExpectText("alpha/")
	h.ExpectText("zeta/")
	h.ExpectText("main.go")
	h.ExpectText("README.md")
	h.ExpectText("2.0 KB")
	h.ExpectText("drwxr")
	h.ExpectText("-rw-")
	if h.Contains(".secret") || h.Contains(".hidden_dir") {
		t.Fatalf("hidden files should not be visible by default:\n%s", screen)
	}
	if strings.Index(screen, "zeta/") > strings.Index(screen, "main.go") {
		t.Fatalf("directories must be sorted before files:\n%s", screen)
	}
	if strings.Index(screen, "alpha/") > strings.Index(screen, "zeta/") {
		t.Fatalf("directories must be sorted alphabetically:\n%s", screen)
	}

	// Row 0 is "..", row 1 is "alpha/". Move down to alpha/ and enter via Enter.
	h.Press("down")
	if highlighted != filepath.Join(root, "alpha") {
		t.Fatalf("highlighted = %q, want alpha", highlighted)
	}
	h.Press("enter")
	waitFilePickerText(h, "inside.go")
	if h.Contains("zeta/") {
		t.Fatalf("expected to be inside alpha/, still saw root:\n%s", h.PlainText())
	}

	// Select inside.go (row 0 is "..", row 1 is "inside.go").
	h.Press("down")
	h.Press("enter")
	if want := filepath.Join(root, "alpha", "inside.go"); selected != want {
		t.Fatalf("selected = %q, want %q", selected, want)
	}

	// Navigate back to parent via Backspace; cursor should restore onto alpha/.
	h.Press("backspace")
	waitFilePickerText(h, "zeta/")
	if highlighted != filepath.Join(root, "alpha") {
		t.Fatalf("after Backspace highlighted = %q, want %q", highlighted, filepath.Join(root, "alpha"))
	}

	// Enter alpha/ via Right arrow, then exit via ".." entry on Enter.
	h.Press("right")
	waitFilePickerText(h, "inside.go")
	h.Press("enter") // row 0 is ".."
	waitFilePickerText(h, "zeta/")

	// Enter alpha/ again and return via Left arrow.
	h.Press("right")
	waitFilePickerText(h, "inside.go")
	h.Press("left")
	waitFilePickerText(h, "zeta/")

	// Toggle hidden files with '.'.
	h.Type(".")
	h.ExpectText(".secret")
	h.ExpectText(".hidden_dir/")
	h.Type(".")
	if h.Contains(".secret") {
		t.Fatalf("hidden files should hide again after toggling '.':\n%s", h.PlainText())
	}
}

func TestFilePickerExtensionFilterAndDimmedFiles(t *testing.T) {
	root := setupFilePickerDir(t)
	var selected string

	h := matrixtest.Render(t, m.FilePicker(m.FilePickerProps{
		Dir:               root,
		AllowedExtensions: []string{"GO", ".md"}, // mixed case + optional leading dot
		Height:            12,
		AutoFocus:         true,
		OnSelect:          func(p string) { selected = p },
	}), matrixtest.WithSize(72, 16))
	waitFilePickerText(h, "README.md")

	// Non-matching notes.txt is still shown (dimmed) and non-selectable.
	h.ExpectText("notes.txt")
	h.ExpectText("main.go")
	h.ExpectText("README.md")

	// Verify notes.txt is painted with AttrDim while main.go is not dimmed.
	findCell := func(substr string) m.Cell {
		t.Helper()
		for y, line := range strings.Split(h.PlainText(), "\n") {
			if left, _, ok := strings.Cut(line, substr); ok {
				return h.Screen().At(m.StringWidth(left), y)
			}
		}
		t.Fatalf("substring %q not found on screen:\n%s", substr, h.PlainText())
		return m.Cell{}
	}
	if !findCell("notes.txt").Attrs.Has(m.AttrDim) {
		t.Fatalf("expected non-matching notes.txt to be rendered dimmed:\n%s", h.PlainText())
	}
	if findCell("main.go").Attrs.Has(m.AttrDim) {
		t.Fatalf("expected matching main.go not to be dimmed:\n%s", h.PlainText())
	}

	// Row order: 0="..", 1="alpha/", 2="zeta/", 3="main.go", 4="notes.txt", 5="README.md".
	for range 4 {
		h.Press("down")
	}
	h.Press("enter")
	if selected != "" {
		t.Fatalf("non-matching extension .txt should not be selectable, got %q", selected)
	}
	h.Press("right")
	if selected != "" {
		t.Fatalf("non-matching extension .txt should not be selectable on Right, got %q", selected)
	}

	// Move down to README.md and select.
	h.Press("down")
	h.Press("enter")
	if want := filepath.Join(root, "README.md"); selected != want {
		t.Fatalf("selected = %q, want %q", selected, want)
	}
}

func TestFilePickerDirAllowedAndSymlink(t *testing.T) {
	root := setupFilePickerDir(t)

	// Create a symlink to directory "alpha" to verify symlink-aware os.Stat dir detection.
	linkPath := filepath.Join(root, "link_alpha")
	symlinkOK := os.Symlink(filepath.Join(root, "alpha"), linkPath) == nil

	var selected string
	h := matrixtest.Render(t, m.FilePicker(m.FilePickerProps{
		Dir:         root,
		DirAllowed:  true,
		FileAllowed: false,
		Height:      12,
		AutoFocus:   true,
		OnSelect:    func(p string) { selected = p },
	}), matrixtest.WithSize(72, 16))
	waitFilePickerText(h, "alpha/")

	if symlinkOK {
		h.ExpectText("link_alpha/")
	}

	// Row 1 is "alpha/". Pressing Right enters it; Backspace returns; Enter selects it.
	h.Press("down")
	h.Press("right")
	waitFilePickerText(h, "inside.go")
	if selected != "" {
		t.Fatalf("Right should traverse dir without selecting, got %q", selected)
	}
	h.Press("backspace")
	waitFilePickerText(h, "zeta/")
	h.Press("enter")
	if want := filepath.Join(root, "alpha"); selected != want {
		t.Fatalf("Enter with DirAllowed should select dir, got %q want %q", selected, want)
	}

	// Files are not selectable when FileAllowed=false and DirAllowed=true.
	selected = ""
	h.Press("end") // README.md (file)
	h.Press("enter")
	if selected != "" {
		t.Fatalf("file should not be selectable when FileAllowed=false, got %q", selected)
	}
}

func TestFilePickerFuzzyFilter(t *testing.T) {
	root := setupFilePickerDir(t)
	var selected string

	h := matrixtest.Render(t, m.FilePicker(m.FilePickerProps{
		Dir:       root,
		Height:    12,
		AutoFocus: true,
		OnSelect:  func(p string) { selected = p },
	}), matrixtest.WithSize(64, 14))
	waitFilePickerText(h, "main.go")

	h.Type("/")
	h.Type("mgo")
	h.ExpectText("main.go")
	if h.Contains("zeta/") {
		t.Fatalf("expected fuzzy filter to hide non-matching zeta/:\n%s", h.PlainText())
	}
	// Enter returns focus to filtered list; Enter again selects top match.
	h.Press("enter")
	h.Press("enter")
	if want := filepath.Join(root, "main.go"); selected != want {
		t.Fatalf("selected = %q, want %q", selected, want)
	}

	// Escape clears filter and restores full listing.
	h.Press("esc")
	h.ExpectText("zeta/")

	// Typing navigation keys ('h', 'l', '.', backspace, left/right) inside active filter must not leave directory.
	h.Type("/")
	h.Type("h.l")
	h.Press("left")
	h.Press("right")
	h.Press("backspace")
	h.Press("backspace")
	h.Press("backspace")
	h.Type("readme")
	h.ExpectText("README.md")
	h.Press("esc")
	h.ExpectText("alpha/")
}

func TestFilePickerDirPropUpdateAndStrictMode(t *testing.T) {
	dirA := setupFilePickerDir(t)
	dirB := t.TempDir()
	if err := os.WriteFile(filepath.Join(dirB, "brand_new.go"), []byte("package b\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	h := matrixtest.Render(t, m.FilePicker(m.FilePickerProps{
		Dir:       dirA,
		Height:    10,
		AutoFocus: true,
	}), matrixtest.WithSize(60, 12), matrixtest.WithRootOptions(m.WithStrictMode()))
	waitFilePickerText(h, "main.go")

	// Updating Dir prop navigates to dirB cleanly.
	h.ReRender(m.FilePicker(m.FilePickerProps{
		Dir:       dirB,
		Height:    10,
		AutoFocus: true,
	}))
	waitFilePickerText(h, "brand_new.go")
	if h.Contains("zeta/") {
		t.Fatalf("expected Dir prop update to replace listing:\n%s", h.PlainText())
	}
}

func TestFilePickerUnreadableDirDisplaysErrorAndEscapes(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("chmod 0000 permission test requires non-root POSIX environment")
	}
	parent := t.TempDir()
	// Nest inside a long subdirectory so short /tmp paths still exceed normal picker widths
	// (matching macOS /var/folders/... temp directories).
	deepParent := filepath.Join(parent, strings.Repeat("nested_", 12)+"dir")
	if err := os.MkdirAll(deepParent, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(deepParent, "parent_ok.txt"), []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	locked := filepath.Join(deepParent, "locked_dir")
	if err := os.Mkdir(locked, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(locked, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })

	if _, err := os.ReadDir(locked); err == nil {
		t.Skip("filesystem permits reading chmod 0000 directory")
	}

	h := matrixtest.Render(t, m.FilePicker(m.FilePickerProps{
		Dir:       locked,
		Height:    10,
		AutoFocus: true,
	}), matrixtest.WithSize(72, 12))

	// Permission error must be shown EVEN WHEN ".." is present.
	h.WaitFor(func() bool {
		if h.Contains("Loading…") {
			return false
		}
		txt := strings.ToLower(h.PlainText())
		return strings.Contains(txt, "permission denied") || strings.Contains(txt, "denied")
	}, 2*time.Second)
	h.ExpectText("..")
	if h.Contains("Empty directory") {
		t.Fatalf("unreadable directory should display permission error, not Empty directory:\n%s", h.PlainText())
	}

	// Backspace must still escape back to the readable parent directory.
	h.Press("backspace")
	waitFilePickerText(h, "parent_ok.txt")
}

func TestFilePickerEmptyDirectoryDisplaysStatusWithParent(t *testing.T) {
	parent := t.TempDir()
	empty := filepath.Join(parent, "empty_sub")
	if err := os.Mkdir(empty, 0o755); err != nil {
		t.Fatal(err)
	}

	h := matrixtest.Render(t, m.FilePicker(m.FilePickerProps{
		Dir:       empty,
		Height:    10,
		AutoFocus: true,
	}), matrixtest.WithSize(64, 12))

	// Genuinely empty non-root directory must display "Empty directory" EVEN WHEN ".." is present.
	waitFilePickerText(h, "Empty directory")
	h.ExpectText("..")
}

func TestFilePickerDoesNotSwallowAltArrowSpatialNav(t *testing.T) {
	root := setupFilePickerDir(t)
	h := matrixtest.Render(t, m.HStack(
		m.FilePicker(m.FilePickerProps{
			ID:        "fp",
			Dir:       root,
			Height:    10,
			AutoFocus: true,
			Style:     m.NewStyle().W(40).H(10),
		}),
		m.Button(m.ButtonProps{
			ID:      "side-btn",
			Label:   "Open",
			Compact: true,
		}),
	).Gap(2), matrixtest.WithSize(72, 14), matrixtest.WithRootOptions(m.WithSpatialNavigation()))
	waitFilePickerText(h, "main.go")

	if got := h.Root().ActiveFocusID(); got != "fp" {
		t.Fatalf("initial focus = %q, want fp", got)
	}
	h.Press("alt+right")
	if got := h.Root().ActiveFocusID(); got != "side-btn" {
		t.Fatalf("Alt+Right focus = %q, want side-btn (FilePicker swallowed Alt+Arrow)", got)
	}
	// Alt+Left returns focus to FilePicker without navigating up out of root.
	h.Press("alt+left")
	if got := h.Root().ActiveFocusID(); got != "fp" {
		t.Fatalf("Alt+Left focus = %q, want fp", got)
	}
	h.ExpectText("main.go")
}

func TestFilePickerWhitespaceFilterShowsNoMatchingFiles(t *testing.T) {
	root := setupFilePickerDir(t)
	h := matrixtest.Render(t, m.FilePicker(m.FilePickerProps{
		Dir:       root,
		Height:    12,
		AutoFocus: true,
	}), matrixtest.WithSize(64, 14))
	waitFilePickerText(h, "main.go")

	// Regression: a whitespace-only filter query " " that matches no entry must display
	// "No matching files" (not treat whitespace as empty or display "Empty directory").
	h.Type("/")
	h.Type(" ")
	h.ExpectText("No matching files")
	if h.Contains("main.go") || h.Contains("alpha/") {
		t.Fatalf("expected whitespace-only filter to hide non-matching entries:\n%s", h.PlainText())
	}
	if h.Contains("Empty directory") {
		t.Fatalf("expected 'No matching files', not 'Empty directory':\n%s", h.PlainText())
	}

	// Clearing the filter via Esc restores the directory listing.
	h.Press("esc")
	h.ExpectText("main.go")
	if h.Contains("No matching files") {
		t.Fatalf("expected 'No matching files' cleared after Esc:\n%s", h.PlainText())
	}
}

func TestFilePickerDirClearedAndRestoredNavigatesBack(t *testing.T) {
	dirA := setupFilePickerDir(t)

	h := matrixtest.Render(t, m.FilePicker(m.FilePickerProps{
		Dir:       dirA,
		Height:    10,
		AutoFocus: true,
	}), matrixtest.WithSize(64, 12), matrixtest.WithRootOptions(m.WithStrictMode()))
	waitFilePickerText(h, "main.go")

	// Navigate into subdirectory alpha/ (row 0 is "..", row 1 is "alpha/").
	h.Press("down")
	h.Press("enter")
	waitFilePickerText(h, "inside.go")
	if h.Contains("zeta/") {
		t.Fatalf("expected to be inside alpha/, still saw dirA:\n%s", h.PlainText())
	}

	// Clearing Dir to "" keeps current navigated directory (alpha/) while clearing tracked propDir.
	h.ReRender(m.FilePicker(m.FilePickerProps{
		Dir:       "",
		Height:    10,
		AutoFocus: true,
	}))
	waitFilePickerText(h, "inside.go")
	if h.Contains("zeta/") {
		t.Fatalf("clearing Dir to empty should keep current dir alpha/:\n%s", h.PlainText())
	}

	// Restoring Dir back to dirA must detect the change and navigate back from alpha/ to dirA.
	h.ReRender(m.FilePicker(m.FilePickerProps{
		Dir:       dirA,
		Height:    10,
		AutoFocus: true,
	}))
	waitFilePickerText(h, "main.go")
	h.ExpectText("zeta/")
	if h.Contains("inside.go") {
		t.Fatalf("restoring Dir to dirA after clearing failed to navigate back:\n%s", h.PlainText())
	}
}
