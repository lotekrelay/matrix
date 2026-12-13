package main

import (
	"fmt"
	"os"

	"github.com/nickheyer/matrix"
)

type palettePreset struct {
	Name   string
	DarkBG matrix.Color
	Light  matrix.Color
}

var presets = []palettePreset{
	{Name: "Slate", DarkBG: matrix.Hex("#1E222A"), Light: matrix.Hex("#E6EBF2")},
	{Name: "Cobalt", DarkBG: matrix.OKLCH(0.24, 0.045, 255), Light: matrix.OKLCH(0.92, 0.025, 255)},
	{Name: "Emerald", DarkBG: matrix.OKLCH(0.24, 0.045, 155), Light: matrix.OKLCH(0.92, 0.025, 155)},
	{Name: "Violet", DarkBG: matrix.OKLCH(0.24, 0.050, 300), Light: matrix.OKLCH(0.92, 0.028, 300)},
	{Name: "Amber", DarkBG: matrix.OKLCH(0.25, 0.045, 75), Light: matrix.OKLCH(0.93, 0.028, 75)},
}

var studioBody = matrix.View(func(c *matrix.Ctx) matrix.Node {
	app := matrix.UseApp(c)
	tc := matrix.UseThemeControls(c)
	th := tc.Theme

	presetIdx, setPresetIdx := matrix.UseState(c, 0)
	glassMode, setGlassMode := matrix.UseState(c, false)
	convexMode, setConvexMode := matrix.UseState(c, false)
	checked, setChecked := matrix.UseState(c, true)
	loadVal, setLoadVal := matrix.UseState(c, 0.68)
	roleChoice, setRoleChoice := matrix.UseState(c, "primary")

	applyPreset := func(idx int) {
		idx = (idx + len(presets)) % len(presets)
		setPresetIdx(idx)
		p := presets[idx]
		if tc.Mode == matrix.ModeLight {
			tc.SetBackground(p.Light)
		} else {
			tc.SetBackground(p.DarkBG)
		}
	}

	keys := matrix.UseKeyMap(c,
		matrix.NewBinding("m").WithHelp("m", "light/dark").WithAction(func() {
			nextMode := matrix.ModeLight
			if tc.Mode == matrix.ModeLight {
				nextMode = matrix.ModeDark
			}
			tc.SetMode(nextMode)
			p := presets[presetIdx]
			if nextMode == matrix.ModeLight {
				tc.SetBackground(p.Light)
			} else {
				tc.SetBackground(p.DarkBG)
			}
		}),
		matrix.NewBinding("l").WithHelp("l", "rotate light").WithAction(tc.CycleLight),
		matrix.NewBinding("p").WithHelp("p", "pixel/text SDF").WithAction(tc.CycleRenderMode),
		matrix.NewBinding("c").WithHelp("c", "OKLCH seed").WithAction(func() {
			applyPreset(presetIdx + 1)
		}),
		matrix.NewBinding("g").WithHelp("g", "glass").WithAction(func() {
			setGlassMode(!glassMode)
		}),
		matrix.NewBinding("q", "esc").WithHelp("q", "quit").WithAction(app.Quit),
	)

	role := matrix.RolePrimary
	switch roleChoice {
	case "success":
		role = matrix.RoleSuccess
	case "warning":
		role = matrix.RoleWarning
	case "danger":
		role = matrix.RoleDanger
	}

	bgL, _, _, _ := th.BG.ToOKLCH()
	elevTiles := make([]matrix.Node, 0, 5)
	for _, elev := range []int{-4, -2, 0, 2, 4} {
		label := fmt.Sprintf("Elev %+d", elev)
		elevTiles = append(elevTiles, matrix.Surface(matrix.SurfaceProps{
			Elevation: elev,
			Glass:     glassMode,
			Convex:    convexMode && elev > 0,
			Shadow:    elev > 0,
			Style:     matrix.NewStyle().Grow(1).H(5).Col().Justify(matrix.JustifyCenter).Align(matrix.AlignCenter),
		},
			matrix.Text(label, matrix.NewStyle().Bold()),
			matrix.Text(fmt.Sprintf("L=%.2f", bgL), matrix.NewStyle().FGColor(th.FGSecondary)),
		))
	}

	modeName := "Dark"
	if tc.Mode == matrix.ModeLight {
		modeName = "Light"
	}
	lightNames := [...]string{"Top-Left", "Top-Right", "Bottom-Left", "Bottom-Right"}
	renderNames := [...]string{"Auto", "Analytic SDF Pixels", "Curved OKLCH Text"}

	return matrix.Col(matrix.Props{
		Style: matrix.NewStyle().WPct(100).HPct(100).PadXY(2, 1).GapAll(1),
	},
		matrix.Window(matrix.WindowProps{
			Title:    "Matrix Neo Morphonic Studio — Perceptual OKLCH & Analytic SDF",
			HasTitle: true,
		}),
		matrix.Row(matrix.Props{
			Style: matrix.NewStyle().WPct(100).Justify(matrix.JustifySpaceBetween).Align(matrix.AlignCenter),
		},
			matrix.Row(matrix.Props{Style: matrix.NewStyle().GapAll(2).Align(matrix.AlignCenter)},
				matrix.Text("NEO MORPHONIC STUDIO", matrix.NewStyle().Bold().FGColor(th.Primary)),
				matrix.Badge(matrix.BadgeProps{Label: modeName, Role: role}),
				matrix.Pill(matrix.PillProps{Label: "Light: " + lightNames[int(tc.Light)%len(lightNames)]}),
				matrix.Pill(matrix.PillProps{Label: "Shader: " + renderNames[int(tc.Render)%len(renderNames)]}),
				matrix.Pill(matrix.PillProps{Label: "Seed: " + presets[presetIdx].Name}),
			),
			matrix.LoadingMatrix(matrix.LoadingMatrixProps{Label: "SDF Live", Role: role}),
		),
		matrix.Row(matrix.Props{Style: matrix.NewStyle().WPct(100).GapAll(2)}, elevTiles...),
		matrix.Row(matrix.Props{Style: matrix.NewStyle().WPct(100).Grow(1).GapAll(2)},
			matrix.Card(matrix.CardProps{
				Title:     "Tactile Controls",
				Subtitle:  "Sub-pixel SDF rails, sockets, and knobs with text-mode parity",
				Elevation: 2,
				Glass:     glassMode,
				Style:     matrix.NewStyle().Grow(1),
			},
				matrix.Row(matrix.Props{Style: matrix.NewStyle().GapAll(3).Align(matrix.AlignCenter)},
					matrix.Switch(matrix.SwitchProps{
						ID:        "sw-glass",
						Label:     "Glass Blur Tint",
						Checked:   glassMode,
						Role:      role,
						AutoFocus: true,
						OnChange:  setGlassMode,
					}),
					matrix.Switch(matrix.SwitchProps{
						ID:       "sw-convex",
						Label:    "Convex Bevel",
						Checked:  convexMode,
						Role:     role,
						OnChange: setConvexMode,
					}),
					matrix.Checkbox(matrix.CheckboxProps{
						ID:       "cb-sync",
						Label:    "Sync OSC 9;4",
						Checked:  checked,
						Role:     role,
						OnChange: setChecked,
					}),
				),
				matrix.Divider(matrix.DividerProps{Label: "ACCENT ROLE"}),
				matrix.RadioGroup(matrix.RadioGroupProps[string]{
					ID:         "rg-role",
					Horizontal: true,
					Value:      roleChoice,
					Role:       role,
					Options: []matrix.RadioOption[string]{
						{Label: "Primary", Value: "primary"},
						{Label: "Success", Value: "success"},
						{Label: "Warning", Value: "warning"},
						{Label: "Danger", Value: "danger"},
					},
					OnChange: setRoleChoice,
				}),
				matrix.Slider(matrix.SliderProps{
					ID:        "sl-load",
					Label:     "System Load",
					Min:       0,
					Max:       1,
					Step:      0.05,
					Value:     loadVal,
					ShowValue: true,
					Role:      role,
					OnChange:  setLoadVal,
				}),
				matrix.Progress(matrix.ProgressProps{
					Value:       loadVal,
					ShowPercent: true,
					Role:        role,
					SyncWindow:  checked,
				}),
			),
			matrix.Card(matrix.CardProps{
				Title:     "Environment & Seed",
				Subtitle:  "45+ OKLCH tokens derived from a single surface seed",
				Elevation: 2,
				Glass:     glassMode,
				Style:     matrix.NewStyle().W(38),
			},
				matrix.Select(matrix.SelectProps[int]{
					ID:    "sel-preset",
					Value: presetIdx,
					Options: []matrix.SelectOption[int]{
						{Label: "Slate Neutral", Value: 0},
						{Label: "Cobalt Deep", Value: 1},
						{Label: "Emerald Forest", Value: 2},
						{Label: "Violet Nebula", Value: 3},
						{Label: "Amber Warmth", Value: 4},
					},
					OnChange: applyPreset,
				}),
				matrix.Row(matrix.Props{Style: matrix.NewStyle().GapAll(1)},
					matrix.Button(matrix.ButtonProps{
						ID:      "btn-mode",
						Label:   "Flip Mode",
						Role:    role,
						OnClick: tc.ToggleMode,
					}),
					matrix.Button(matrix.ButtonProps{
						ID:      "btn-light",
						Label:   "Rotate Light",
						OnClick: tc.CycleLight,
					}),
				),
				matrix.Button(matrix.ButtonProps{
					ID:      "btn-render",
					Label:   "Cycle Pixel / Text Shader",
					Convex:  true,
					OnClick: tc.CycleRenderMode,
				}),
			),
		),
		matrix.HelpBar(keys),
	)
})

func main() {
	root := matrix.ThemeProvider(matrix.ThemeProviderProps{SyncRoot: true}, studioBody())
	if err := matrix.Run(root); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
