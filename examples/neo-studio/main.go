// Neo Studio showcases Matrix's perceptual OKLCH theme engine, analytic SDF
// morphonic surfaces, directional lighting, nested scoped theme islands, FLIP
// spring motion, and the full tactile component suite in a single file.
package main

import (
	"errors"
	"fmt"
	"os"
	"slices"

	m "github.com/nickheyer/matrix"
)

type paletteSeed struct {
	Name  string
	Dark  m.Color
	Light m.Color
}

var seeds = []paletteSeed{
	{Name: "Obsidian Slate", Dark: m.Hex("#181C24"), Light: m.Hex("#E8EDF5")},
	{Name: "Deep Cobalt", Dark: m.OKLCH(0.22, 0.045, 255), Light: m.OKLCH(0.92, 0.025, 255)},
	{Name: "Emerald Pine", Dark: m.OKLCH(0.22, 0.042, 160), Light: m.OKLCH(0.93, 0.022, 160)},
	{Name: "Ultraviolet", Dark: m.OKLCH(0.22, 0.052, 298), Light: m.OKLCH(0.92, 0.028, 298)},
	{Name: "Warm Amber", Dark: m.OKLCH(0.23, 0.042, 72), Light: m.OKLCH(0.94, 0.024, 72)},
	{Name: "Rose Quartz", Dark: m.OKLCH(0.23, 0.048, 355), Light: m.OKLCH(0.93, 0.024, 355)},
}

type elevSpec struct {
	ID    string
	Name  string
	Depth int
}

var defaultDeck = []elevSpec{
	{ID: "deep", Name: "Deep", Depth: -4},
	{ID: "inset", Name: "Inset", Depth: -2},
	{ID: "flat", Name: "Flat", Depth: 0},
	{ID: "raised", Name: "Raised", Depth: 2},
	{ID: "high", Name: "High", Depth: 4},
}

const sampleSnippet = `card := m.Card(m.CardProps{
    Title:     "Perceptual OKLCH",
    Elevation: 3,
    Shadow:    true,
    Glass:     glass,
}, children...)`

// scopedIsland renders an independent nested ThemeProvider island in the
// opposite polarity so dark and light surfaces can be compared side by side.
var scopedIsland = m.Component(func(c *m.Ctx, role m.ColorRole) m.Node {
	th := m.UseTheme(c)
	win := m.UseWindowSize(c)
	enabled, setEnabled := m.UseState(c, true)
	val, setVal := m.UseState(c, 0.72)
	toast := m.UseToast(c)
	bgL, bgC, bgH, _ := th.BG.ToOKLCH()

	title := "Light Island"
	if th.Mode == m.ModeDark {
		title = "Dark Island"
	}
	compact := win.H < 32

	return m.Card(m.CardProps{
		Title:     title,
		Subtitle:  fmt.Sprintf("OKLCH(%.2f, %.3f, %.0f°)", bgL, bgC, bgH),
		Elevation: 3,
		Shadow:    !compact,
		Rounded:   m.RadiusLG,
		Role:      role,
		Style:     m.NewStyle().WPct(100).Grow(1).PadXY(2, 0).GapAll(1),
	},
		m.Switch(m.SwitchProps{
			ID:       "island-sw",
			Label:    "Enabled",
			Checked:  &enabled,
			Role:     role,
			OnChange: setEnabled,
		}),
		m.Slider(m.SliderProps{
			ID:        "island-sl",
			Label:     "Contrast",
			Min:       0,
			Max:       1,
			Step:      0.05,
			Value:     &val,
			ShowValue: true,
			Role:      role,
			OnChange:  setVal,
		}),
		m.Progress(m.ProgressProps{Value: val, ShowPercent: true, Role: role}),
		m.HStack(
			m.Button(m.ButtonProps{
				ID:      "island-btn",
				Label:   "Notify",
				Variant: m.ButtonSolid,
				Compact: true,
				Role:    role,
				OnClick: func() {
					toast.Success(title, fmt.Sprintf("Contrast %.0f%% in %s mode", val*100, th.Mode))
				},
			}),
			m.Button(m.ButtonProps{
				ID:      "island-flat",
				Label:   "Reset",
				Variant: m.ButtonFlat,
				Compact: true,
				OnClick: func() { setVal(0.72) },
			}),
		).Gap(1),
	)
})

func tokenSwatch(th m.Theme, name string, col m.Color, wide bool) m.Node {
	l, ch, h, _ := col.ToOKLCH()
	comp := col.BlendOver(th.BG)
	swatchFG := comp
	swatchCh := "██"
	if comp.HexString() == th.BG.HexString() {
		swatchFG = th.Border
		swatchCh = "▒▒"
	}
	var lch m.Node
	if wide {
		lch = m.Text(fmt.Sprintf("L=%.2f C=%.2f H=%3.0f°", l, ch, h), m.NewStyle().FGColor(th.FGSecondary).NoWrapText())
	} else {
		lch = m.Text(fmt.Sprintf("L=%.2f", l), m.NewStyle().FGColor(th.FGSecondary).NoWrapText())
	}
	return m.HStack(
		m.Text(swatchCh, m.NewStyle().FGColor(swatchFG).Fixed()),
		m.Text(fmt.Sprintf("%-11s", name), m.NewStyle().Bold().Fixed()),
		m.Text(comp.HexString(), m.NewStyle().FGColor(th.FGSecondary).Fixed()),
		m.Spacer(),
		lch,
	).Gap(1).Style(m.NewStyle().WPct(100).H(1).Fixed())
}

var (
	studioDark  = m.BuildTheme(m.ThemeOpts{Mode: m.ModeDark, Background: seeds[0].Dark})
	studioLight = m.BuildTheme(m.ThemeOpts{Mode: m.ModeLight, Background: seeds[0].Light})
)

var studioBody = m.View(func(c *m.Ctx) m.Node {
	app := m.UseApp(c)
	tc := m.UseThemeControls(c)
	th := tc.Theme
	win := m.UseWindowSize(c)
	toast := m.UseToast(c)

	seedIdx, setSeedIdx := m.UseState(c, 0)
	density := tc.Density
	activeTab, setActiveTab := m.UseState(c, "controls")
	glass, setGlass := m.UseState(c, false)
	convex, setConvex := m.UseState(c, false)
	shadow, setShadow := m.UseState(c, true)
	syncWin, setSyncWin := m.UseState(c, true)
	role, setRole := m.UseState(c, m.RolePrimary)
	load, setLoad := m.UseState(c, 0.65)
	smoothLoad := m.UseSpring(c, load, m.SpringSnappy)
	sampleInput, setSampleInput := m.UseState(c, "Hello, Matrix")
	codeText, setCodeText := m.UseState(c, sampleSnippet)
	deck, setDeck := m.UseState(c, defaultDeck)
	showPopover, setShowPopover := m.UseState(c, false)
	showKeys, setShowKeys := m.UseState(c, false)
	showPalette, setShowPalette := m.UseState(c, false)
	pulseBtn, setPulseBtn := m.UseState(c, false)

	applySeed := func(i int, mode m.ThemeMode) {
		i = (i + len(seeds)) % len(seeds)
		setSeedIdx(i)
		bg := seeds[i].Dark
		if mode == m.ModeLight {
			bg = seeds[i].Light
		}
		tc.SetBackground(bg)
	}

	shuffleDeck := func() {
		next := slices.Clone(deck)
		first := next[0]
		copy(next, next[1:])
		next[len(next)-1] = first
		setDeck(next)
	}

	modeCmd := m.Command("mode", "Toggle Dark / Light", func() {
		next := tc.Mode.Toggle()
		tc.SetMode(next)
		applySeed(seedIdx, next)
	}, "m")
	lightCmd := m.Command("light", "Rotate Light Source", func() {
		tc.CycleLight()
	}, "l")
	shaderCmd := m.Command("shader", "Cycle Render Mode", tc.CycleRenderMode, "p")
	seedCmd := m.Command("seed", "Next Palette Seed", func() { applySeed(seedIdx+1, tc.Mode) }, "c")
	glassCmd := m.Command("glass", "Toggle Glass", func() { setGlass(!glass) }, "g")
	orderCmd := m.Command("shuffle", "Reorder Elevation Deck", shuffleDeck, "o")
	paletteCmd := m.Command("palette", "Commands", func() { setShowPalette(true) }, "ctrl+k")
	quitCmd := m.Command("quit", "Quit", app.Quit, "q")

	paletteCommands := []m.CommandItem{
		modeCmd, lightCmd, shaderCmd, seedCmd, glassCmd, orderCmd,
		m.Command("convex", "Toggle Convex Bevel", func() { setConvex(!convex) }, "v"),
		m.Command("shadow", "Toggle Drop Shadow", func() { setShadow(!shadow) }, "s"),
		m.Command("tab-controls", "Controls Tab", func() { setActiveTab("controls") }, "1"),
		m.Command("tab-tokens", "Palette & Island Tab", func() { setActiveTab("tokens") }, "2"),
		m.Command("tab-surfaces", "Forms Tab", func() { setActiveTab("surfaces") }, "3"),
		quitCmd,
	}
	m.UseCommands(c, paletteCmd,
		m.Command("keys", "Shortcuts", func() { setShowKeys(!showKeys) }, "?"),
	)
	m.UseCommands(c, paletteCommands...)

	seedChoices := make([]m.Choice[int], len(seeds))
	for i, s := range seeds {
		seedChoices[i] = m.Choice[int]{Label: s.Name, Value: i}
	}

	short := win.H < 32
	narrow := win.W < 112

	keyRow := func(k, desc string) m.Node {
		return m.HStack(
			m.Text(k, m.NewStyle().W(8).Bold().FGColor(th.RoleColor(role)).NoWrapText().Fixed()),
			m.Text(desc, m.NewStyle().FGColor(th.FGSecondary).NoWrapText()),
		)
	}
	keysPopover := m.Popover(m.PopoverProps{
		Open:    showKeys,
		Width:   34,
		Height:  10,
		OnClose: func() { setShowKeys(false) },
		Content: m.VStack(
			m.Heading("Shortcuts"),
			keyRow("M / L", "Theme / Light angle"),
			keyRow("C / P", "Palette / Render mode"),
			keyRow("G / V", "Glass / Convex"),
			keyRow("S / O", "Shadow / Reorder deck"),
			keyRow("1 – 3", "Switch tabs"),
			keyRow("Ctrl+K", "Command palette"),
			keyRow("Q", "Quit"),
		),
	}, m.Button(m.ButtonProps{
		ID:      "btn-keys",
		Label:   "?",
		Variant: m.ButtonFlat,
		Compact: true,
		OnClick: func() { setShowKeys(!showKeys) },
	}))

	header := m.HStack(
		m.Text("Neo Studio", m.NewStyle().Bold().Gradient(th.Primary, th.Secondary).Fixed()),
		m.Badge(m.BadgeProps{
			Label:  fmt.Sprintf("%s · %s", seeds[seedIdx].Name, tc.Mode),
			Role:   role,
			Filled: true,
		}),
		m.Spacer(),
		paletteCmd.Button(m.ButtonProps{Label: "Ctrl+K", Variant: m.ButtonFlat, Compact: true}),
		keysPopover,
	).Gap(1).Style(m.NewStyle().WPct(100).H(1).Fixed().Align(m.AlignCenter))

	// 5-tile Elevation Deck with FLIP Spring Motion and accurate OKLCH surface readouts.
	elevColor := func(depth int, tinted bool) m.Color {
		accent := th.RoleColor(role)
		if role == m.RoleDefault {
			accent = th.Primary
		}
		if glass {
			var veil m.Color
			switch {
			case depth < 0:
				veil = th.ShadowDark.Alpha(0.45)
			case tinted:
				veil = accent.Alpha(th.GlassBGTinted.FloatAlpha())
			default:
				veil = th.GlassBG
			}
			return veil.BlendOver(th.BG)
		}
		bg := th.BG
		switch {
		case depth < 0:
			bg = m.Mix(th.BGInset, th.ShadowDark, 0.14*float64(-depth))
		case depth > 0:
			bg = m.Mix(bg, th.ShadowLight, 0.10*float64(depth))
		}
		if tinted {
			bg = m.Mix(bg, accent, 0.12)
		}
		return bg
	}
	tiles := make([]m.Node, len(deck))
	tileH := 5
	if short {
		tileH = 3
	} else if win.H >= 34 {
		tileH = 6
	}
	for i, spec := range deck {
		depth := spec.Depth
		tinted := depth == 4
		tileL, _, _, _ := elevColor(depth, tinted).ToOKLCH()
		var detail m.Node
		if !short {
			readout := fmt.Sprintf("%+d · L=%.2f", depth, tileL)
			if glass {
				readout = fmt.Sprintf("%+d · Glass %.2f", depth, tileL)
			} else if tinted {
				readout = fmt.Sprintf("%+d · Tint %.2f", depth, tileL)
			}
			detail = m.Text(readout, m.NewStyle().FGColor(th.FGSecondary).NoWrapText().Truncate())
		}
		tileLabel := spec.Name
		if short {
			tileLabel = fmt.Sprintf("%s %+d", spec.Name, depth)
		}
		hasShadow := shadow && depth > 0 && tileH >= 6
		tile := m.Surface(m.SurfaceProps{
			Elevation: depth,
			Glass:     glass,
			Convex:    convex && depth > 0,
			Shadow:    hasShadow,
			Rounded:   m.RadiusLG,
			Role:      role,
			Tinted:    tinted,
			Style: m.NewStyle().WPct(100).HPct(100).Col().
				Justify(m.JustifyCenter).Align(m.AlignCenter),
		},
			m.Heading(tileLabel),
			detail,
		)
		motionSt := m.NewStyle().WPct(100).HPct(100)
		if tileH >= 6 && shadow && !hasShadow {
			motionSt = motionSt.PadXY(1, 1)
		}
		tiles[i] = m.Motion(m.MotionProps{
			Spring: m.SpringBouncy,
			Style:  motionSt,
		}, tile).Key("elev-" + spec.ID)
	}
	elevDeck := m.Grid(m.Props{
		Style: m.NewStyle().WPct(100).H(tileH).Fixed().
			Grid(m.Fr(1), m.Fr(1), m.Fr(1), m.Fr(1), m.Fr(1)).
			GridRows(m.Fr(1)).GapXY(2, 0),
	}, tiles...)

	// Tab 1: Interactive Controls.
	popoverTrigger := m.Button(m.ButtonProps{
		ID:      "btn-popover",
		Label:   "Popover ▾",
		Variant: m.ButtonRaised,
		Compact: short,
		Role:    role,
		OnClick: func() { setShowPopover(!showPopover) },
	})
	popoverNode := m.Popover(m.PopoverProps{
		Open:    showPopover,
		Width:   34,
		Height:  7,
		OnClose: func() { setShowPopover(false) },
		Content: m.VStack(
			m.Heading("Anchored Popover"),
			m.Text("Flips at viewport edges, traps focus, and closes on Escape.",
				m.NewStyle().FGColor(th.FGSecondary)),
			m.Button(m.ButtonProps{
				Label:   "Close",
				Variant: m.ButtonSolid,
				Compact: true,
				Role:    role,
				OnClick: func() { setShowPopover(false) },
			}),
		).Gap(1),
	}, popoverTrigger)

	stackControls := narrow || win.H < 26
	ctrlCardStyle := m.NewStyle().WPct(100)
	if !stackControls {
		ctrlCardStyle = ctrlCardStyle.HPct(100)
	}
	switch {
	case short:
		ctrlCardStyle = ctrlCardStyle.PadXY(2, 0).GapAll(0)
	case tc.Density == m.DensityCompact:
		ctrlCardStyle = ctrlCardStyle.GapAll(0)
	default:
		ctrlCardStyle = ctrlCardStyle.GapAll(1)
	}

	controlsLeft := m.Card(m.CardProps{
		Title:     "Controls",
		Elevation: 2,
		Glass:     glass,
		Shadow:    shadow && !short,
		Rounded:   m.RadiusLG,
		Style:     ctrlCardStyle,
	},
		m.HStack(
			m.Switch(m.SwitchProps{ID: "sw-glass", Label: "Glass", Checked: &glass, AutoFocus: true, Role: role, OnChange: setGlass}),
			m.Switch(m.SwitchProps{ID: "sw-convex", Label: "Convex", Checked: &convex, Role: role, OnChange: setConvex}),
			m.Switch(m.SwitchProps{ID: "sw-shadow", Label: "Shadow", Checked: &shadow, Role: role, OnChange: setShadow}),
			m.Checkbox(m.CheckboxProps{ID: "cb-osc", Label: "Tab progress", Checked: &syncWin, Role: role, OnChange: setSyncWin}),
		).Style(m.NewStyle().WrapItems().GapXY(2, 0).Align(m.AlignCenter)),
		m.RadioGroup(m.RadioGroupProps[m.ColorRole]{
			ID:         "rg-role",
			Horizontal: true,
			Value:      &role,
			Role:       role,
			OnChange:   setRole,
			Options: []m.Choice[m.ColorRole]{
				{Label: "Blue", Value: m.RolePrimary},
				{Label: "Violet", Value: m.RoleSecondary},
				{Label: "Green", Value: m.RoleSuccess},
				{Label: "Amber", Value: m.RoleWarning},
				{Label: "Red", Value: m.RoleDanger},
			},
		}),
		m.Slider(m.SliderProps{
			ID:        "sl-load",
			Label:     "Load",
			Min:       0,
			Max:       1,
			Step:      0.05,
			Ticks:     5,
			Value:     &load,
			ShowValue: true,
			Role:      role,
			OnChange:  setLoad,
		}),
		m.Progress(m.ProgressProps{
			Value:       smoothLoad,
			Buffer:      min(1, smoothLoad+0.12),
			ShowPercent: true,
			SyncWindow:  syncWin,
			Role:        role,
		}),
		m.HStack(
			m.Button(m.ButtonProps{ID: "v-solid", Label: "Solid", Variant: m.ButtonSolid, Compact: short, Role: role, Pulse: pulseBtn,
				OnClick: func() {
					setPulseBtn(!pulseBtn)
					toast.Info("Solid", "Toggled wave animation")
				}}),
			m.Button(m.ButtonProps{ID: "v-raised", Label: "Raised", Variant: m.ButtonRaised, Compact: short, Convex: convex, Role: role,
				OnClick: func() { toast.Info("Raised", "Elevated surface button") }}),
			m.Button(m.ButtonProps{ID: "v-flat", Label: "Flat", Variant: m.ButtonFlat, Compact: short,
				OnClick: func() { toast.Info("Flat", "Low-profile button") }}),
			m.Button(m.ButtonProps{ID: "v-filled", Label: "Filled", Variant: m.ButtonFilled, Compact: short,
				OnClick: func() { toast.Info("Filled", "Opaque surface button") }}),
			popoverNode,
		).Style(m.NewStyle().WrapItems().GapXY(1, 0).Align(m.AlignCenter)),
	)

	controlsRight := m.Card(m.CardProps{
		Title:     "Theme",
		Elevation: 2,
		Glass:     glass,
		Shadow:    shadow && !short,
		Rounded:   m.RadiusLG,
		Style:     ctrlCardStyle,
	},
		m.Select(m.SelectProps[int]{
			ID:      "sel-seed",
			Compact: true,
			Style:   m.NewStyle().WPct(100),
			Role:    role,
			Options: seedChoices,
			Value:   &seedIdx,
			OnChange: func(i int) {
				applySeed(i, tc.Mode)
				toast.Success("Palette", "Switched to "+seeds[i].Name)
			},
		}),
		m.RadioGroup(m.RadioGroupProps[m.Density]{
			ID:         "rg-density",
			Horizontal: true,
			Value:      &density,
			Role:       role,
			OnChange:   tc.SetDensity,
			Options: []m.Choice[m.Density]{
				{Label: "Compact", Value: m.DensityCompact},
				{Label: "Comfy", Value: m.DensityComfortable},
				{Label: "Spacious", Value: m.DensitySpacious},
			},
		}),
		m.Input(m.InputProps{
			ID:          "in-sample",
			Value:       &sampleInput,
			Placeholder: "Type anything…",
			Role:        role,
			OnChange:    setSampleInput,
		}),
		m.ButtonGroup(m.ButtonGroupProps{Elevation: -2, Glass: glass, Gap: 1},
			modeCmd.Button(m.ButtonProps{Label: "Mode: " + tc.Mode.String(), Compact: true, Role: role}),
			lightCmd.Button(m.ButtonProps{Label: "Light: " + tc.Light.String(), Compact: true}),
		),
		m.HStack(
			shaderCmd.Button(m.ButtonProps{Label: "Render: " + tc.RenderMode.String(), Variant: m.ButtonFlat, Compact: true}),
			orderCmd.Button(m.ButtonProps{Label: "Reorder", Variant: m.ButtonSolid, Compact: true, Role: role}),
		).Gap(1),
	)

	controlsTab := m.Grid(m.Props{
		Style: m.NewStyle().WPct(100).Grow(1).
			Grid(m.Fr(3), m.Fr(2)).GridRows(m.Fr(1)).GapXY(2, 0),
	}, controlsLeft, controlsRight)
	if stackControls {
		controlsTab = m.ScrollView(m.ScrollViewProps{Style: m.NewStyle().WPct(100).Grow(1)},
			m.VStack(controlsLeft, controlsRight).Gap(1).Style(m.NewStyle().WPct(100)),
		)
	}

	// Tab 2: Derived OKLCH Palette + Nested Scoped Theme Island.
	islandMode := tc.Mode.Toggle()
	islandSeed := seeds[(seedIdx+1)%len(seeds)]
	islandBG := islandSeed.Dark
	if islandMode == m.ModeLight {
		islandBG = islandSeed.Light
	}
	wideSwatches := win.W >= 112

	tokensCard := m.Card(m.CardProps{
		Title:     "Derived Palette",
		Subtitle:  fmt.Sprintf("%s (%s)", seeds[seedIdx].Name, th.BG.HexString()),
		Elevation: 2,
		Glass:     glass,
		Rounded:   m.RadiusLG,
		Style:     m.NewStyle().Grow(1).HPct(100).PadXY(2, 0).GapAll(0),
	},
		tokenSwatch(th, "BG", th.BG, wideSwatches),
		tokenSwatch(th, "BGInset", th.BGInset, wideSwatches),
		tokenSwatch(th, "BGSecondary", th.BGSecondary, wideSwatches),
		tokenSwatch(th, "ShadowLight", th.ShadowLight, wideSwatches),
		tokenSwatch(th, "ShadowDark", th.ShadowDark, wideSwatches),
		tokenSwatch(th, "FG", th.FG, wideSwatches),
		tokenSwatch(th, "Primary", th.Primary, wideSwatches),
		tokenSwatch(th, "Secondary", th.Secondary, wideSwatches),
		tokenSwatch(th, "Success", th.Success, wideSwatches),
		tokenSwatch(th, "Warning", th.Warning, wideSwatches),
		tokenSwatch(th, "Error", th.Error, wideSwatches),
	)

	islandPanel := m.Box(m.Props{Style: m.NewStyle().Grow(1).HPct(100)},
		m.ThemeProvider(m.ThemeProviderProps{
			Mode:       &islandMode,
			Background: islandBG,
			Light:      &tc.Light,
			RenderMode: &tc.RenderMode,
			Style:      m.NewStyle().WPct(100).HPct(100).PadAll(1),
		}, scopedIsland(role)),
	)

	var tokensTab m.Node = m.HStack(tokensCard, islandPanel).Gap(2).Style(m.NewStyle().WPct(100).Grow(1))
	if narrow || win.H < 28 {
		tokensTab = m.ScrollView(m.ScrollViewProps{Style: m.NewStyle().WPct(100).Grow(1)},
			m.VStack(tokensCard, islandPanel).Gap(1).Style(m.NewStyle().WPct(100)),
		)
	}

	// Tab 3: Editor & Disclosures.
	editorRows := 6
	if short {
		editorRows = 4
	}
	editorCard := m.Card(m.CardProps{
		Title:     "Editor",
		Elevation: 2,
		Glass:     glass,
		Rounded:   m.RadiusLG,
		Style:     m.NewStyle().Grow(1).HPct(100).PadXY(2, 0).GapAll(1),
	},
		m.TextArea(m.TextAreaProps{
			ID:              "studio-code",
			Value:           &codeText,
			Rows:            editorRows,
			ShowLineNumbers: true,
			SoftWrap:        true,
			Role:            role,
			OnChange:        setCodeText,
		}),
		m.HStack(
			m.LoadingMatrix(m.LoadingMatrixProps{Label: "Loading", Role: role}),
			m.Spacer(),
			m.Badge(m.BadgeProps{Label: fmt.Sprintf("%d chars", len(codeText)), Role: m.RoleSuccess, Filled: true}),
		).Style(m.NewStyle().Align(m.AlignCenter)),
	)

	disclosureCard := m.Card(m.CardProps{
		Title:     "Disclosures",
		Elevation: 2,
		Glass:     glass,
		Rounded:   m.RadiusLG,
		Style:     m.NewStyle().Grow(1).HPct(100).PadXY(2, 0).GapAll(1),
	},
		m.Accordion(m.AccordionProps{
			ID:       "studio-acc",
			Multiple: true,
			Items: []m.AccordionItem{
				{
					ID:       "acc-badges",
					Title:    "Semantic Badges",
					Expanded: true,
					Content: m.HStack(
						m.Badge(m.BadgeProps{Label: "Primary", Role: m.RolePrimary, Filled: true}),
						m.Badge(m.BadgeProps{Label: "Success", Role: m.RoleSuccess, Filled: true}),
						m.Badge(m.BadgeProps{Label: "Warning", Role: m.RoleWarning, Filled: true}),
						m.Badge(m.BadgeProps{Label: "Danger", Role: m.RoleDanger, Filled: true}),
						m.Pill(m.PillProps{Label: "Glass", Glass: true, Role: role}),
					).Gap(1).Style(m.NewStyle().WrapItems()),
				},
				{
					ID:       "acc-skel",
					Title:    "Skeleton Placeholder",
					Expanded: true,
					Content:  m.Surface(m.SurfaceProps{Skeleton: true, Glass: glass, Style: m.NewStyle().WPct(100).H(2)}),
				},
			},
		}),
	)

	var surfacesTab m.Node = m.HStack(editorCard, disclosureCard).Gap(2).Style(m.NewStyle().WPct(100).Grow(1))
	if narrow || win.H < 28 {
		surfacesTab = m.ScrollView(m.ScrollViewProps{Style: m.NewStyle().WPct(100).Grow(1)},
			m.VStack(editorCard, disclosureCard).Gap(1).Style(m.NewStyle().WPct(100)),
		)
	}

	tabs := m.Tabs(m.TabsProps{
		ID:          "studio-tabs",
		ActiveID:    &activeTab,
		KeepMounted: true,
		Glass:       glass,
		Role:        role,
		OnChange:    setActiveTab,
		Style:       m.NewStyle().WPct(100).Grow(1).Basis(m.Cells(0)),
		Items: []m.TabItem{
			{ID: "controls", Label: "Controls", Content: controlsTab},
			{ID: "tokens", Label: "Palette & Island", Content: tokensTab},
			{ID: "surfaces", Label: "Forms", Content: surfacesTab},
		},
	})

	rootPadY := 1
	if short {
		rootPadY = 0
	}
	return m.VStack(
		m.Window(m.WindowProps{
			Title: fmt.Sprintf("Neo Studio · %s (%s)", seeds[seedIdx].Name, tc.Mode),
		}),
		header,
		elevDeck,
		tabs,
		m.CommandPalette(m.CommandPaletteProps{
			ID:       "studio-palette",
			Open:     showPalette,
			Glass:    glass,
			Commands: paletteCommands,
			OnClose:  func() { setShowPalette(false) },
		}),
	).Gap(1).Style(m.NewStyle().WPct(100).HPct(100).PadXY(2, rootPadY))
})

var studio = m.View(func(*m.Ctx) m.Node {
	return m.ToastProvider(m.ToastProviderProps{Top: true}, studioBody())
})

func main() {
	if err := m.Run(studio(), m.WithFPS(60), m.WithAutoTheme(studioDark, studioLight)); err != nil && !errors.Is(err, m.ErrInterrupted) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
