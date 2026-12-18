package matrix

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// FilePickerProps configures an interactive filesystem directory and file [FilePicker].
type FilePickerProps struct {
	Dir               string            // Starting directory; updating Dir navigates to the new path.
	DefaultDir        string            // Initial directory when Dir is empty (defaults to ".").
	AllowedExtensions []string          // Optional case-insensitive extensions (e.g. ".go", "md").
	ShowHidden        bool              // Show hidden dotfiles and Windows-hidden entries ('.' toggles live).
	ShowSize          bool              // Show human-readable file sizes ("1.2 KB", "4.5 MB").
	ShowPermissions   bool              // Show Unix-style permission strings ("-rw-r--r--", "drwxr-xr-x").
	FileAllowed       bool              // Allow selecting files (defaults to true when both FileAllowed and DirAllowed are false).
	DirAllowed        bool              // Allow selecting directories with Enter (Right still enters them).
	Height            int               // Total height in rows when Style.Height is auto (defaults to 12).
	ID                string            // Focus identifier for the file list.
	AutoFocus         bool              // Focus the file list when mounted.
	Style             Style             // Outer container layout and appearance overrides.
	OnSelect          func(path string) // Invoked with the selected file or directory path on activation.
	OnHighlight       func(path string) // Invoked when the highlighted entry changes.
}

// FilePicker renders a navigable filesystem picker with async directory loading, symlink-aware
// directory detection, live hidden-file toggling ('.'), fuzzy filtering ('/'), optional size
// and permission columns, and extension filtering.
func FilePicker(props FilePickerProps) *Element {
	return filePickerComp(props)
}

type fpDiskEntry struct {
	name   string
	lower  string
	path   string
	isDir  bool
	hidden bool
	size   int64
	perm   string
}

type fpDirSnapshot struct {
	reqDir  string
	dir     string
	entries []fpDiskEntry
	err     error
}

type fpRow struct {
	key        string
	name       string
	path       string
	isParent   bool
	isDir      bool
	selectable bool
	size       int64
	perm       string
}

type fpNavState struct {
	propDir string
	dir     string
	selKey  string
	lastIdx int
	query   string
}

type fpHiddenState struct {
	prop bool
	show bool
}

func cleanPickerDir(dir, fallback string) string {
	d := strings.TrimSpace(dir)
	if d == "" {
		d = strings.TrimSpace(fallback)
	}
	if d == "" {
		d = "."
	}
	return filepath.Clean(d)
}

func normalizeExtensions(exts []string) []string {
	if len(exts) == 0 {
		return nil
	}
	out := make([]string, 0, len(exts))
	for _, raw := range exts {
		e := strings.ToLower(strings.TrimSpace(raw))
		if e == "" || e == "." {
			continue
		}
		if !strings.HasPrefix(e, ".") {
			e = "." + e
		}
		if !slices.Contains(out, e) {
			out = append(out, e)
		}
	}
	return out
}

func matchesNormalizedExt(name string, normExts []string) bool {
	if len(normExts) == 0 {
		return true
	}
	ext := strings.ToLower(filepath.Ext(name))
	return slices.Contains(normExts, ext)
}

func loadFilePickerDir(ctx context.Context, reqDir string) (fpDirSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return fpDirSnapshot{}, err
	}
	absDir := reqDir
	if !filepath.IsAbs(absDir) {
		if abs, err := filepath.Abs(absDir); err == nil {
			absDir = abs
		}
	}
	des, readErr := os.ReadDir(absDir)
	if err := ctx.Err(); err != nil {
		return fpDirSnapshot{}, err
	}
	if readErr != nil && len(des) == 0 {
		return fpDirSnapshot{reqDir: reqDir, dir: absDir, err: readErr}, nil
	}
	entries := make([]fpDiskEntry, 0, len(des))
	for _, de := range des {
		if err := ctx.Err(); err != nil {
			return fpDirSnapshot{}, err
		}
		name := de.Name()
		full := filepath.Join(absDir, name)
		isSymlink := de.Type()&fs.ModeSymlink != 0
		isDir := de.IsDir()
		var info fs.FileInfo
		if isSymlink {
			// Follow symlinks for directory detection; ignore dangling symlinks.
			if fi, statErr := os.Stat(full); statErr == nil {
				info = fi
				isDir = fi.IsDir()
			}
		}
		if info == nil {
			if fi, infoErr := de.Info(); infoErr == nil && fi != nil {
				info = fi
				if !isSymlink {
					isDir = fi.IsDir()
				}
			}
		}
		var size int64
		var perm string
		if info != nil {
			size = info.Size()
			perm = info.Mode().String()
		}
		entries = append(entries, fpDiskEntry{
			name:   name,
			lower:  strings.ToLower(name),
			path:   full,
			isDir:  isDir,
			hidden: isHiddenFile(full, name),
			size:   size,
			perm:   perm,
		})
	}
	slices.SortFunc(entries, func(a, b fpDiskEntry) int {
		if a.isDir != b.isDir {
			if a.isDir {
				return -1
			}
			return 1
		}
		if c := strings.Compare(a.lower, b.lower); c != 0 {
			return c
		}
		return strings.Compare(a.name, b.name)
	})
	return fpDirSnapshot{
		reqDir:  reqDir,
		dir:     absDir,
		entries: entries,
		err:     readErr,
	}, nil
}

func formatFilePickerErr(err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) && pe.Err != nil {
		return pe.Err.Error()
	}
	return err.Error()
}

func formatFileSize(n int64) string {
	if n < 0 {
		n = 0
	}
	const (
		kb = 1024
		mb = 1024 * kb
		gb = 1024 * mb
		tb = 1024 * gb
	)
	switch {
	case n >= tb:
		return fmt.Sprintf("%.1f TB", float64(n)/tb)
	case n >= gb:
		return fmt.Sprintf("%.1f GB", float64(n)/gb)
	case n >= mb:
		return fmt.Sprintf("%.1f MB", float64(n)/mb)
	case n >= kb:
		return fmt.Sprintf("%.1f KB", float64(n)/kb)
	default:
		return fmt.Sprintf("%d B", n)
	}
}

var filePickerComp = Component(func(c *Ctx, p FilePickerProps) Node {
	th := UseTheme(c)
	autoID := UseID(c)
	listID := p.ID
	if listID == "" {
		listID = autoID
	}

	propDir := ""
	if strings.TrimSpace(p.Dir) != "" {
		propDir = cleanPickerDir(p.Dir, "")
	}
	initDir := propDir
	if initDir == "" {
		initDir = cleanPickerDir("", p.DefaultDir)
	}

	navState, updateNav := UseUpdater(c, fpNavState{
		propDir: propDir,
		dir:     initDir,
	})
	hiddenState, updateHidden := UseUpdater(c, fpHiddenState{
		prop: p.ShowHidden,
		show: p.ShowHidden,
	})

	resolveNav := func(st fpNavState) fpNavState {
		if st.propDir == propDir {
			return st
		}
		if propDir == "" {
			st.propDir = ""
			return st
		}
		return fpNavState{
			propDir: propDir,
			dir:     propDir,
		}
	}
	nav := resolveNav(navState)
	curDir := nav.dir
	query := nav.query

	showHidden := hiddenState.show
	if hiddenState.prop != p.ShowHidden {
		showHidden = p.ShowHidden
	}

	UseEffect(c, func() Cleanup {
		updateNav(resolveNav)
		return nil
	}, propDir)

	UseEffect(c, func() Cleanup {
		updateHidden(func(prev fpHiddenState) fpHiddenState {
			if prev.prop == p.ShowHidden {
				return prev
			}
			return fpHiddenState{prop: p.ShowHidden, show: p.ShowHidden}
		})
		return nil
	}, p.ShowHidden)

	fileAllowed := p.FileAllowed || !p.DirAllowed
	dirAllowed := p.DirAllowed

	normExts := UseMemo(c, func() []string {
		return normalizeExtensions(p.AllowedExtensions)
	}, p.AllowedExtensions)

	loaded := UseAsync(c, func(ctx context.Context) (fpDirSnapshot, error) {
		return loadFilePickerDir(ctx, curDir)
	}, curDir)

	snapReady := loaded.Data.reqDir == curDir
	var readErr error
	if snapReady {
		readErr = loaded.Data.err
	} else if !loaded.Loading && loaded.Err != nil {
		readErr = loaded.Err
	}
	isLoading := !snapReady && readErr == nil

	displayDir := curDir
	var diskEntries []fpDiskEntry
	if snapReady {
		if loaded.Data.dir != "" {
			displayDir = loaded.Data.dir
		}
		diskEntries = loaded.Data.entries
	}

	parentDir := filepath.Dir(displayDir)
	canGoUp := parentDir != displayDir

	rows := UseMemo(c, func() []fpRow {
		out := make([]fpRow, 0, len(diskEntries)+1)
		if canGoUp {
			out = append(out, fpRow{
				key:        "..",
				name:       "..",
				path:       parentDir,
				isParent:   true,
				isDir:      true,
				selectable: true,
			})
		}
		for _, e := range diskEntries {
			if !showHidden && e.hidden {
				continue
			}
			selectable := dirAllowed
			if !e.isDir {
				selectable = fileAllowed && matchesNormalizedExt(e.name, normExts)
			}
			out = append(out, fpRow{
				key:        e.name,
				name:       e.name,
				path:       e.path,
				isDir:      e.isDir,
				selectable: selectable,
				size:       e.size,
				perm:       e.perm,
			})
		}
		return out
	}, canGoUp, parentDir, diskEntries, showHidden, normExts, fileAllowed, dirAllowed)

	realEntryCount := len(rows)
	if canGoUp && realEntryCount > 0 {
		realEntryCount--
	}

	filterKey := func(r fpRow) string {
		if r.isParent {
			return ""
		}
		return r.name
	}

	selIdx := 0
	if len(rows) > 0 {
		found := false
		if nav.selKey != "" {
			for i, r := range rows {
				if r.key == nav.selKey {
					selIdx = i
					found = true
					break
				}
			}
		}
		if !found {
			if nav.selKey != "" {
				selIdx = clampInt(nav.lastIdx, 0, len(rows)-1)
			} else {
				selIdx = 0
			}
		}
	}

	activeIdx := selIdx
	hasActive := len(rows) > 0
	if hasActive && query != "" {
		if _, _, ok := FuzzyMatch(query, filterKey(rows[activeIdx])); !ok {
			hasActive = false
			for i, r := range rows {
				if _, _, ok := FuzzyMatch(query, filterKey(r)); ok {
					activeIdx = i
					hasActive = true
					break
				}
			}
		}
	}

	activePath := ""
	if !isLoading && hasActive {
		activePath = rows[activeIdx].path
	}

	lastHighlighted := UseRef(c, "")
	onHighlight := UseEffectEvent(c, func(path string) {
		if p.OnHighlight != nil && path != "" {
			p.OnHighlight(path)
		}
	})
	UseEffect(c, func() Cleanup {
		if activePath != "" && activePath != lastHighlighted.Current {
			lastHighlighted.Current = activePath
			onHighlight(activePath)
		}
		return nil
	}, activePath)

	enterDir := func(dir string) {
		clean := filepath.Clean(dir)
		updateNav(func(fpNavState) fpNavState {
			return fpNavState{
				propDir: propDir,
				dir:     clean,
			}
		})
	}

	goParent := func() {
		parent := filepath.Dir(displayDir)
		if parent == displayDir {
			return
		}
		childName := filepath.Base(displayDir)
		updateNav(func(fpNavState) fpNavState {
			return fpNavState{
				propDir: propDir,
				dir:     parent,
				selKey:  childName,
			}
		})
	}

	toggleHidden := func() {
		updateHidden(func(prev fpHiddenState) fpHiddenState {
			cur := prev.show
			if prev.prop != p.ShowHidden {
				cur = p.ShowHidden
			}
			return fpHiddenState{prop: p.ShowHidden, show: !cur}
		})
	}

	activate := func(item fpRow, forceEnterDir bool) {
		if item.isParent {
			if !forceEnterDir {
				goParent()
			}
			return
		}
		if item.isDir {
			if forceEnterDir || !dirAllowed {
				enterDir(item.path)
			} else if p.OnSelect != nil {
				p.OnSelect(item.path)
			}
			return
		}
		if item.selectable && p.OnSelect != nil {
			p.OnSelect(item.path)
		}
	}

	var badges []Node
	if showHidden {
		badges = append(badges, Text(".*", NewStyle().FGColor(th.Primary).Bold().NoWrapText().Fixed()))
	}
	if len(normExts) > 0 {
		badges = append(badges, Text(strings.Join(normExts, ","), NewStyle().FGColor(th.FGSecondary).NoWrapText().Fixed()))
	}
	var badgeRow Node
	if len(badges) > 0 {
		badgeRow = Row(Props{Style: NewStyle().GapAll(1).Fixed()}, badges...)
	}

	header := Row(Props{
		Key: "fp-header",
		Style: NewStyle().WPct(100).H(1).Fixed().PadXY(1, 0).GapAll(1).
			BGColor(th.BGTinted).Justify(JustifySpaceBetween).Align(AlignCenter),
	},
		Text(displayDir, NewStyle().FGColor(th.FGHighlight).Bold().Grow(1).Truncate()),
		badgeRow,
	)

	var statusLine Node
	switch {
	case isLoading:
		statusLine = Text("Loading…", NewStyle().WPct(100).H(1).Fixed().PadXY(1, 0).FGColor(th.FGSecondary).Truncate()).Key("fp-status")
	case readErr != nil:
		statusLine = Text(formatFilePickerErr(readErr), NewStyle().WPct(100).H(1).Fixed().PadXY(1, 0).FGColor(th.Error).Truncate()).Key("fp-status")
	case query != "" && !hasActive:
		statusLine = Text("No matching files", NewStyle().WPct(100).H(1).Fixed().PadXY(1, 0).FGColor(th.FGSecondary).Truncate()).Key("fp-status")
	case realEntryCount == 0:
		statusLine = Text("Empty directory", NewStyle().WPct(100).H(1).Fixed().PadXY(1, 0).FGColor(th.FGSecondary).Truncate()).Key("fp-status")
	}

	vlSel := -1
	if hasActive {
		vlSel = activeIdx
	}

	list := VirtualList(VirtualListProps[fpRow]{
		ID:         listID,
		AutoFocus:  p.AutoFocus,
		Items:      rows,
		ItemHeight: 1,
		Selected:   &vlSel,
		ItemKey:    func(r fpRow) string { return r.key },
		Filterable: true,
		FilterText: &query,
		FilterKey:  filterKey,
		OnFilterChange: func(v string) {
			updateNav(func(prev fpNavState) fpNavState {
				cur := resolveNav(prev)
				cur.query = v
				cur.selKey = ""
				cur.lastIdx = 0
				return cur
			})
		},
		Style: NewStyle().WPct(100).Grow(1),
		OnSelect: func(idx int, item fpRow) {
			if isLoading {
				return
			}
			updateNav(func(prev fpNavState) fpNavState {
				cur := resolveNav(prev)
				cur.selKey = item.key
				cur.lastIdx = idx
				return cur
			})
			if p.OnHighlight != nil && item.path != lastHighlighted.Current {
				lastHighlighted.Current = item.path
				p.OnHighlight(item.path)
			}
		},
		OnActivate: func(_ int, item fpRow) {
			activate(item, false)
		},
		RenderItem: func(item fpRow, _ int, selected, focused bool) Node {
			dimmed := !item.isParent && !item.isDir && !item.selectable

			bg := NoColor
			if selected {
				bg = th.BGTinted
				if focused {
					bg = th.FGHighlightBG
				}
			}

			mark := " "
			markFG := th.Primary
			if selected {
				mark = "▎"
			}

			var permNode Node
			if p.ShowPermissions {
				permStr := item.perm
				if item.isParent || permStr == "" {
					permStr = strings.Repeat(" ", 10)
				}
				permSt := NewStyle().W(10).FGColor(th.FGSecondary).NoWrapText().Fixed()
				if dimmed {
					permSt = permSt.FGColor(th.disabledInk()).Dim()
				}
				permNode = Text(permStr, permSt)
			}

			prefix := "  "
			prefixFG := th.FGSecondary
			displayName := item.name
			if item.isParent {
				prefix = "↑ "
				prefixFG = th.Primary
			} else if item.isDir {
				prefix = "▸ "
				prefixFG = th.Primary
				displayName = item.name + "/"
			}

			nameSt := NewStyle().FGColor(th.FG)
			switch {
			case dimmed:
				nameSt = nameSt.FGColor(th.disabledInk()).Dim()
			case selected && focused:
				nameSt = nameSt.FGColor(th.Primary).Bold()
			case selected:
				nameSt = nameSt.FGColor(th.FGHighlight).Bold()
			case item.isDir:
				nameSt = nameSt.FGColor(th.FGHighlight)
			}

			var positions []int
			if query != "" && !item.isParent {
				_, positions, _ = FuzzyMatch(query, item.name)
			}
			var spans []Span
			spans = append(spans, S(prefix, NewStyle().FGColor(prefixFG)))
			if len(positions) > 0 {
				matchSt := NewStyle().FGColor(th.Primary).Bold().Underline()
				spans = append(spans, styleRuneIndices(displayName, positions, matchSt, nameSt)...)
			} else {
				spans = append(spans, S(displayName, nameSt))
			}

			var sizeNode Node
			if p.ShowSize && !item.isDir && !item.isParent {
				szSt := NewStyle().FGColor(th.FGSecondary).NoWrapText().Fixed()
				if dimmed {
					szSt = szSt.FGColor(th.disabledInk()).Dim()
				}
				sizeNode = Text(formatFileSize(item.size), szSt)
			}

			return Row(Props{
				Style: NewStyle().WPct(100).H(1).BGColor(bg).PadTRBL(0, 1, 0, 0).GapAll(1).Align(AlignCenter),
			},
				Text(mark, NewStyle().FGColor(markFG).NoWrapText().Fixed()),
				permNode,
				RichText(Props{Style: NewStyle().Grow(1).Truncate()}, spans...),
				sizeNode,
			)
		},
	}).Key("fp-list")

	st := p.Style
	if st.Width.IsAuto() {
		st.Width = Pct(100)
	}
	if st.Height.IsAuto() {
		h := p.Height
		if h <= 0 {
			h = 12
		}
		st.Height = Cells(max(4, h))
	}
	st.FlexDirection = FlexColumn
	st.Overflow = OverflowHidden

	return Surface(SurfaceProps{
		Elevation: -2,
		Style:     st,
		OnKeyDown: func(ev *KeyEvent) {
			if ev.Mod&(ModAlt|ModCtrl|ModSuper) != 0 {
				return
			}
			switch {
			case (ev.Key == KeyRight && ev.Mod == ModNone) || ev.Matches("l"):
				ev.StopPropagation()
				ev.PreventDefault()
				if hasActive {
					activate(rows[activeIdx], true)
				}
			case ((ev.Key == KeyBackspace || ev.Key == KeyLeft) && ev.Mod == ModNone) || ev.Matches("h"):
				ev.StopPropagation()
				ev.PreventDefault()
				goParent()
			case ev.Matches("."):
				ev.StopPropagation()
				ev.PreventDefault()
				toggleHidden()
			}
		},
	}, header, statusLine, list)
})
