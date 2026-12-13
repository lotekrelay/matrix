package main

import (
	"fmt"
	"math"
	"os"
	"time"

	"github.com/nickheyer/matrix"
)

type sceneState struct {
	Angle float64
	Zoom  float64
	Pitch float64
	Dark  bool
}

type vec3 struct{ x, y, z float64 }

var cubeVerts = [8]vec3{
	{-1, -1, -1}, {1, -1, -1}, {1, 1, -1}, {-1, 1, -1},
	{-1, -1, 1}, {1, -1, 1}, {1, 1, 1}, {-1, 1, 1},
}

var cubeEdges = [12][2]int{
	{0, 1}, {1, 2}, {2, 3}, {3, 0},
	{4, 5}, {5, 6}, {6, 7}, {7, 4},
	{0, 4}, {1, 5}, {2, 6}, {3, 7},
}

func drawScene(fb *matrix.Framebuffer, s sceneState) {
	w, h := fb.Width, fb.Height
	if w <= 0 || h <= 0 {
		return
	}
	bgL := 0.14
	if !s.Dark {
		bgL = 0.92
	}
	for y := range h {
		ny := float64(y)/float64(max(1, h-1)) - 0.5
		for x := range w {
			nx := float64(x)/float64(max(1, w-1)) - 0.5
			r2 := nx*nx + ny*ny
			wave := 0.04 * math.Sin(6.0*math.Sqrt(r2)-s.Angle*2.0)
			hue := math.Mod(235+90*(nx+ny)+s.Angle*28, 360)
			fb.SetPixel(x, y, matrix.OKLCH(bgL+wave, 0.045, hue))
		}
	}

	cx, cy := float64(w)*0.5, float64(h)*0.5
	scale := math.Min(float64(w), float64(h)) * 0.34 * s.Zoom
	ca, sa := math.Cos(s.Angle), math.Sin(s.Angle)
	cp, sp := math.Cos(s.Pitch), math.Sin(s.Pitch)

	var proj [8][3]float64
	for i, v := range cubeVerts {
		rx := v.x*ca - v.z*sa
		rz := v.x*sa + v.z*ca
		ry := v.y*cp - rz*sp
		rz2 := v.y*sp + rz*cp
		persp := 3.2 / (3.2 + rz2*0.75)
		proj[i] = [3]float64{
			cx + rx*scale*persp,
			cy + ry*scale*persp,
			rz2,
		}
	}

	for idx, e := range cubeEdges {
		a, b := proj[e[0]], proj[e[1]]
		hue := math.Mod(190+float64(idx)*22+s.Angle*40, 360)
		col := matrix.OKLCH(0.76, 0.17, hue)
		if !s.Dark {
			col = matrix.OKLCH(0.45, 0.17, hue)
		}
		fb.DrawLineAA(a[0], a[1], b[0], b[1], col)
	}
	for i, p := range proj {
		hue := math.Mod(160+float64(i)*40, 360)
		nodeCol := matrix.OKLCH(0.85, 0.16, hue)
		if !s.Dark {
			nodeCol = matrix.OKLCH(0.38, 0.16, hue)
		}
		fb.FillCircle(int(math.Round(p[0])), int(math.Round(p[1])), 2, nodeCol)
	}
}

type modeOption struct {
	Name string
	Mode matrix.GraphicsMode
}

var blitterModes = []modeOption{
	{Name: "Auto (Kitty / Sixel / Sextant)", Mode: matrix.GraphicsAuto},
	{Name: "Sextant 2x3 Unicode", Mode: matrix.GraphicsSextant},
	{Name: "Quadrant 2x2 Unicode", Mode: matrix.GraphicsQuadrant},
	{Name: "Half-Block 1x2 Unicode", Mode: matrix.GraphicsHalfBlock},
	{Name: "Braille 2x4 Vector", Mode: matrix.GraphicsBraille},
	{Name: "Kitty RGBA Graphics", Mode: matrix.GraphicsKitty},
	{Name: "Sixel Graphics", Mode: matrix.GraphicsSixel},
}

var pixelsApp = matrix.View(func(c *matrix.Ctx) matrix.Node {
	app := matrix.UseApp(c)
	tc := matrix.UseThemeControls(c)

	paused, setPaused := matrix.UseState(c, false)
	angle, setAngle := matrix.UseState(c, 0.35)
	targetZoom, setTargetZoom := matrix.UseState(c, 1.0)
	targetPitch, setTargetPitch := matrix.UseState(c, 0.42)
	modeIdx, setModeIdx := matrix.UseState(c, 0)

	zoom := matrix.UseSpring(c, targetZoom, matrix.SpringBouncy)
	pitch := matrix.UseSpring(c, targetPitch, matrix.SpringSnappy)

	matrix.UseFrame(c, !paused, func(dt time.Duration) {
		setAngle(angle + dt.Seconds()*1.15)
	})

	keys := matrix.UseKeyMap(c,
		matrix.NewBinding("space").WithHelp("space", "pause/play").WithAction(func() {
			setPaused(!paused)
		}),
		matrix.NewBinding("b").WithHelp("b", "cycle blitter").WithAction(func() {
			setModeIdx((modeIdx + 1) % len(blitterModes))
		}),
		matrix.NewBinding("+", "=").WithHelp("+/-", "spring zoom").WithAction(func() {
			setTargetZoom(min(1.8, targetZoom+0.2))
		}),
		matrix.NewBinding("-").WithAction(func() {
			setTargetZoom(max(0.5, targetZoom-0.2))
		}),
		matrix.NewBinding("up", "k").WithHelp("↑/↓", "tilt").WithAction(func() {
			setTargetPitch(targetPitch - 0.2)
		}),
		matrix.NewBinding("down", "j").WithAction(func() {
			setTargetPitch(targetPitch + 0.2)
		}),
		matrix.NewBinding("m").WithHelp("m", "light/dark").WithAction(tc.ToggleMode),
		matrix.NewBinding("q", "esc").WithHelp("q", "quit").WithAction(app.Quit),
	)

	curMode := blitterModes[modeIdx]
	state := sceneState{
		Angle: angle,
		Zoom:  zoom,
		Pitch: pitch,
		Dark:  tc.Mode == matrix.ModeDark,
	}

	return matrix.Col(matrix.Props{
		Style: matrix.NewStyle().WPct(100).HPct(100).PadXY(2, 1).GapAll(1),
	},
		matrix.Window(matrix.WindowProps{
			Title:    "Matrix 60fps Sub-Cell Pixels Viewport",
			HasTitle: true,
		}),
		matrix.Card(matrix.CardProps{
			Title:     "Declarative Pixels[D] 3D Viewport",
			Subtitle:  "Blitter: " + curMode.Name,
			Elevation: 3,
			Style:     matrix.NewStyle().WPct(100).Grow(1),
			Footer:    matrix.HelpBar(keys),
		},
			matrix.PixelsMode(
				curMode.Mode,
				state,
				matrix.Props{Style: matrix.NewStyle().WPct(100).Grow(1)},
				drawScene,
			),
		),
	)
})

func main() {
	root := matrix.ThemeProvider(matrix.ThemeProviderProps{SyncRoot: true}, pixelsApp())
	if err := matrix.Run(root); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
