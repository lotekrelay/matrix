package matrix

import (
	"cmp"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// FilePickerProps configures an interactive filesystem directory and file [FilePicker].
type FilePickerProps struct {
	Dir               string   // Starting directory; updating Dir navigates to the new path.
	DefaultDir        string   // Initial directory when Dir is empty (defaults to ".").
	AllowedExtensions []string // Optional case-insensitive extensions (e.g. ".go", "md").
	ShowHidden        bool     // Show hidden dotfiles / Windows-hidden entries ('.' toggles live).
	ShowSize          bool     // Show human-readable file sizes ("1.2 KB", "4.5 MB").
	ShowPermissions   bool     // Show Unix-style permission strings ("-rw-r--r--", "drwxr-xr-x").
	FileAllowed       bool     // Allow selecting files (defaults to true when both FileAllowed and DirAllowed are false).
	DirAllowed        bool     // Allow selecting directories with Enter (Right still enters them).
	Height            int      // Total height in rows when Style.Height is auto (defaults to 12).
	ID                string
	AutoFocus         bool
	Style             Style
	OnSelect          func(path string)
	OnHighlight       func(path string)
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

type fpReadResult struct {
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
	score      int
	positions  []int
}

func resolvePickerDir(dir, fallback string) string {
	d := strings.TrimSpace(dir)
	if d == "" {
		d = strings.TrimSpace(fallback)
	}
	if d == "" {
		d = "."
	}
	if abs, err := filepath.Abs(d); err == nil {
		return abs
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
		if e == "" {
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

func readFilePickerDir(dir string) fpReadResult {
	des, err := os.ReadDir(dir)
	if err != nil && len(des) == 0 {
		return fpReadResult{err: err}
	}
	entries := make([]fpDiskEntry, 0, len(des))
	for _, de := range des {
		name := de.Name()
		full := filepath.Join(dir, name)
		isDir := de.IsDir()
		var info fs.FileInfo
		if de.Type()&fs.ModeSymlink != 0 {
			if fi, statErr := os.Stat(full); statErr == nil {
				info = fi
				isDir = fi.IsDir()
			}
		}
		if info == nil {
			info, _ = de.Info()
			if info != nil {
				isDir = info.IsDir()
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
	return fpReadResult{entries: entries, err: err}
}

func formatFileSize(n int64) string {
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
	app := UseApp(c)
	autoID := UseID(c)
	listID := p.ID
	if listID == "" {
		listID = autoID
	}

	initDir := resolvePickerDir(p.Dir, p.DefaultDir)
	curDir, setCurDir := UseState(c, initDir)
	syncedDir, setSyncedDir := UseState(c, p.Dir)
	showHidden, setShowHidden := UseState(c, p.ShowHidden)
	syncedHidden, setSyncedHidden := UseState(c, p.ShowHidden)
	selKey, setSelKey := UseState(c, "")
	lastIdx, setLastIdx := UseState(c, 0)
	filtering, setFiltering := UseState(c, false)
	query, setQuery := UseState(c, "")

	if p.Dir != "" && p.Dir != syncedDir {
		nextDir := resolvePickerDir(p.Dir, "")
		curDir = nextDir
		selKey, lastIdx, filtering, query = "", 0, false, ""
		setSyncedDir(p.Dir)
		setCurDir(nextDir)
		setSelKey("")
		setLastIdx(0)
		setFiltering(false)
		setQuery("")
	}
	if p.ShowHidden != syncedHidden {
		showHidden = p.ShowHidden
		setSyncedHidden(p.ShowHidden)
		setShowHidden(p.ShowHidden)
	}

	fileAllowed := p.FileAllowed || !p.DirAllowed
	dirAllowed := p.DirAllowed

	normExts := UseMemo(c, func() []string {
		return normalizeExtensions(p.AllowedExtensions)
	}, p.AllowedExtensions)

	readRes := UseMemo(c, func() fpReadResult {
		return readFilePickerDir(curDir)
	}, curDir)

	rows := UseMemo(c, func() []fpRow {
		q := strings.TrimSpace(query)
		out := make([]fpRow, 0, len(readRes.entries)+1)
		parent := filepath.Dir(curDir)
		if q == "" && parent != curDir {
			out = append(out, fpRow{
				key:        "..",
				name:       "..",
				path:       parent,
				isParent:   true,
				isDir:      true,
				selectable: true,
			})
		}
		for _, e := range readRes.entries {
			if !showHidden && e.hidden {
				continue
			}
			var score int
			var pos []int
			if q != "" {
				var ok bool
				score, pos, ok = FuzzyMatch(q, e.name)
				if !ok {
					continue
				}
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
				score:      score,
				positions:  pos,
			})
		}
		if q != "" {
			slices.SortStableFunc(out, func(a, b fpRow) int {
				return cmp.Compare(b.score, a.score)
			})
		}
		return out
	}, curDir, readRes, showHidden, normExts, fileAllowed, dirAllowed, query)

	selIdx := 0
	if len(rows) > 0 {
		found := false
		if selKey != "" {
			for i, r := range rows {
				if r.key == selKey {
					selIdx = i
					found = true
					break
				}
			}
		}
		if !found {
			if selKey != "" {
				selIdx = clampInt(lastIdx, 0, len(rows)-1)
			} else {
				selIdx = 0
			}
		}
	}

	activePath := ""
	if len(rows) > 0 {
		activePath = rows[selIdx].path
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
		setCurDir(dir)
		setSelKey("")
		setLastIdx(0)
		setQuery("")
		setFiltering(false)
	}

	goParent := func() {
		parent := filepath.Dir(curDir)
		if parent == curDir {
			return
		}
		setCurDir(parent)
		setSelKey(filepath.Base(curDir))
		setLastIdx(0)
		setQuery("")
		setFiltering(false)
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
		Style: NewStyle().WPct(100).H(1).Fixed().PadXY(1, 0).GapAll(1).
			BGColor(th.BGTinted).Justify(JustifySpaceBetween).Align(AlignCenter),
	},
		Text(curDir, NewStyle().FGColor(th.FGHighlight).Bold().Grow(1).Truncate()),
		badgeRow,
	)

	var filterBar Node
	if filtering || query != "" {
		filterBar = Input(InputProps{
			ID:          suffixID(listID, "filter"),
			AutoFocus:   filtering,
			Value:       &query,
			Prefix:      "/",
			Placeholder: "Filter…",
			OnChange: func(v string) {
				setQuery(v)
				setSelKey("")
				setLastIdx(0)
			},
			OnSubmit: func(string) {
				setFiltering(false)
				app.SetFocus(listID)
			},
		})
	}

	var statusLine Node
	if readRes.err != nil && len(rows) == 0 {
		statusLine = Text(readRes.err.Error(), NewStyle().WPct(100).H(1).Fixed().PadXY(1, 0).FGColor(th.Error).Truncate())
	} else if len(rows) == 0 {
		msg := "Empty directory"
		if strings.TrimSpace(query) != "" {
			msg = "No matching files"
		}
		statusLine = Text(msg, NewStyle().WPct(100).H(1).Fixed().PadXY(1, 0).FGColor(th.FGSecondary).Truncate())
	}

	list := VirtualList(VirtualListProps[fpRow]{
		ID:         listID,
		AutoFocus:  p.AutoFocus && !filtering,
		Items:      rows,
		ItemHeight: 1,
		Selected:   &selIdx,
		ItemKey:    func(r fpRow) string { return r.key },
		Style:      NewStyle().WPct(100).Grow(1),
		OnSelect: func(idx int, item fpRow) {
			setSelKey(item.key)
			setLastIdx(idx)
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

			var spans []Span
			spans = append(spans, S(prefix, NewStyle().FGColor(prefixFG)))
			if len(item.positions) > 0 {
				matchSt := NewStyle().FGColor(th.Primary).Bold().Underline()
				spans = append(spans, StyleIndices(displayName, item.positions, matchSt, nameSt)...)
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
	})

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
			if filtering {
				if ev.Key == KeyEscape {
					ev.StopPropagation()
					ev.PreventDefault()
					setFiltering(false)
					setQuery("")
					app.SetFocus(listID)
				}
				return
			}
			switch {
			case ev.Key == KeyRight || ev.Matches("l"):
				ev.StopPropagation()
				ev.PreventDefault()
				if len(rows) > 0 {
					activate(rows[selIdx], true)
				}
			case ev.Key == KeyBackspace || ev.Key == KeyLeft || ev.Matches("h"):
				ev.StopPropagation()
				ev.PreventDefault()
				goParent()
			case ev.Matches("."):
				ev.StopPropagation()
				ev.PreventDefault()
				setShowHidden(!showHidden)
			case ev.Matches("/"):
				ev.StopPropagation()
				ev.PreventDefault()
				setFiltering(true)
			case ev.Key == KeyEscape && query != "":
				ev.StopPropagation()
				ev.PreventDefault()
				setQuery("")
			}
		},
	}, header, filterBar, statusLine, list)
})

// FilePicker renders a navigable filesystem picker with directory traversal, symlink-aware
// directory detection, live hidden-file toggling ('.'), fuzzy filtering ('/'), optional size
// and permission columns, and extension filtering.
func FilePicker(props FilePickerProps) *Element {
	return filePickerComp(props)
}
