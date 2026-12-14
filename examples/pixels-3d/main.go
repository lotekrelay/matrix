// Pixels 3D is a 60 FPS hybrid graphics and software 3D studio in a single file.
// It renders four real-time scenes (a 4,096-triangle Z-buffered Phong torus,
// a faceted 3D geodesic crystal with orbital rings, a 1:1 subpixel OKLCH plasma
// field, and an animated Julia set fractal) across all eight Matrix graphics
// blitters, beneath a draggable translucent Glass Portal HUD showing live
// WithFrameStats telemetry and proving automatic 4-piece Kitty/Sixel occlusion.
package main

import (
	"errors"
	"fmt"
	"math"
	"os"
	"sync"
	"time"

	m "github.com/nickheyer/matrix"
)

type sceneKind int

const (
	sceneTorus sceneKind = iota
	sceneCrystal
	scenePlasma
	sceneJulia
)

var sceneChoices = []m.Choice[sceneKind]{
	{Label: "Phong Torus", Value: sceneTorus},
	{Label: "Crystal & Orbits", Value: sceneCrystal},
	{Label: "OKLCH Plasma", Value: scenePlasma},
	{Label: "Julia Fractal", Value: sceneJulia},
}

type blitterOption struct {
	Name string
	Mode m.GraphicsMode
}

var blitters = []blitterOption{
	{Name: "Auto", Mode: m.GraphicsAuto},
	{Name: "Sextant 2×3", Mode: m.GraphicsSextant},
	{Name: "Quadrant 2×2", Mode: m.GraphicsQuadrant},
	{Name: "Half-Block 1×2", Mode: m.GraphicsHalfBlock},
	{Name: "Braille 2×4", Mode: m.GraphicsBraille},
	{Name: "ASCII", Mode: m.GraphicsASCII},
}

var blitterChoices = func() []m.Choice[int] {
	out := make([]m.Choice[int], len(blitters))
	for i, b := range blitters {
		out[i] = m.Choice[int]{Label: b.Name, Value: i}
	}
	return out
}()

// --- Precomputed OKLCH & trig lookup tables for fast 60fps pixel shading ---

const (
	lutBands = 32
	lutHues  = 360
	trigN    = 1024
)

var (
	plasmaLUT [lutBands][lutHues][3]uint8
	juliaLUT  [256][3]uint8
	sinLUT    [trigN]float64
)

func init() {
	for i := range trigN {
		sinLUT[i] = math.Sin(float64(i) * 2 * math.Pi / trigN)
	}
	for li := range lutBands {
		l := 0.20 + 0.42*float64(li)/float64(lutBands-1)
		for hi := range lutHues {
			r, g, b := m.OKLCH(l, 0.14, float64(hi)).ResolveRGB()
			plasmaLUT[li][hi] = [3]uint8{r, g, b}
		}
	}
	for i := range juliaLUT {
		t := float64(i) / 255.0
		l := 0.16 + 0.68*math.Pow(t, 0.72)
		c := 0.08 + 0.12*math.Sin(t*math.Pi)
		h := math.Mod(220+260*t, 360)
		r, g, b := m.OKLCH(l, c, h).ResolveRGB()
		juliaLUT[i] = [3]uint8{r, g, b}
	}
}

func fastSin(x float64) float64 {
	const scale = float64(trigN) / (2 * math.Pi)
	idx := int(x*scale) & (trigN - 1)
	return sinLUT[idx]
}

func fastCos(x float64) float64 {
	const scale = float64(trigN) / (2 * math.Pi)
	idx := (int(x*scale) + trigN/4) & (trigN - 1)
	return sinLUT[idx]
}

// --- Reusable 3D Z-buffered Mesh Rasterizer (zero per-frame heap allocs) ---

type vec3 struct{ x, y, z float32 }
type triIdx struct{ a, b, c int32 }

type mesh3D struct {
	verts []vec3
	norms []vec3
	tris  []triIdx
	projX []float32
	projY []float32
	projZ []float32
	rotN  []vec3
	zbuf  []float32
}

func newTorusMesh() *mesh3D {
	const segU, segV = 64, 32
	const majorR, minorR = 1.15, 0.44
	nVerts := segU * segV
	mesh := &mesh3D{
		verts: make([]vec3, nVerts),
		norms: make([]vec3, nVerts),
		tris:  make([]triIdx, 0, nVerts*2),
		projX: make([]float32, nVerts),
		projY: make([]float32, nVerts),
		projZ: make([]float32, nVerts),
		rotN:  make([]vec3, nVerts),
	}
	for iu := range segU {
		u := float64(iu) * 2 * math.Pi / segU
		cu, su := math.Cos(u), math.Sin(u)
		for iv := range segV {
			v := float64(iv) * 2 * math.Pi / segV
			cv, sv := math.Cos(v), math.Sin(v)
			idx := iu*segV + iv
			r := majorR + minorR*cv
			mesh.verts[idx] = vec3{float32(r * cu), float32(minorR * sv), float32(r * su)}
			mesh.norms[idx] = vec3{float32(cv * cu), float32(sv), float32(cv * su)}
		}
	}
	for iu := range segU {
		nu := (iu + 1) % segU
		for iv := range segV {
			nv := (iv + 1) % segV
			a := int32(iu*segV + iv)
			b := int32(nu*segV + iv)
			c := int32(nu*segV + nv)
			d := int32(iu*segV + nv)
			mesh.tris = append(mesh.tris, triIdx{a, b, c}, triIdx{a, c, d})
		}
	}
	return mesh
}

func newCrystalMesh() *mesh3D {
	// Golden-ratio icosahedron subdivided once into 80 crisp crystal facets.
	phi := float32((1 + math.Sqrt(5)) / 2)
	raw := []vec3{
		{-1, phi, 0}, {1, phi, 0}, {-1, -phi, 0}, {1, -phi, 0},
		{0, -1, phi}, {0, 1, phi}, {0, -1, -phi}, {0, 1, -phi},
		{phi, 0, -1}, {phi, 0, 1}, {-phi, 0, -1}, {-phi, 0, 1},
	}
	norm := func(v vec3) vec3 {
		l := float32(math.Sqrt(float64(v.x*v.x + v.y*v.y + v.z*v.z)))
		if l == 0 {
			return v
		}
		return vec3{v.x / l, v.y / l, v.z / l}
	}
	for i := range raw {
		raw[i] = norm(raw[i])
	}
	faces := [][3]int{
		{0, 11, 5}, {0, 5, 1}, {0, 1, 7}, {0, 7, 10}, {0, 10, 11},
		{1, 5, 9}, {5, 11, 4}, {11, 10, 2}, {10, 7, 6}, {7, 1, 8},
		{3, 9, 4}, {3, 4, 2}, {3, 2, 6}, {3, 6, 8}, {3, 8, 9},
		{4, 9, 5}, {2, 4, 11}, {6, 2, 10}, {8, 6, 7}, {9, 8, 1},
	}
	var verts []vec3
	var tris []triIdx
	addTri := func(a, b, c vec3) {
		base := int32(len(verts))
		verts = append(verts, a, b, c)
		tris = append(tris, triIdx{base, base + 1, base + 2})
	}
	for _, f := range faces {
		v0, v1, v2 := raw[f[0]], raw[f[1]], raw[f[2]]
		m01 := norm(vec3{v0.x + v1.x, v0.y + v1.y, v0.z + v1.z})
		m12 := norm(vec3{v1.x + v2.x, v1.y + v2.y, v1.z + v2.z})
		m20 := norm(vec3{v2.x + v0.x, v2.y + v0.y, v2.z + v0.z})
		addTri(v0, m01, m20)
		addTri(v1, m12, m01)
		addTri(v2, m20, m12)
		addTri(m01, m12, m20)
	}
	norms := make([]vec3, len(verts))
	for i, v := range verts {
		norms[i] = norm(v)
	}
	return &mesh3D{
		verts: verts,
		norms: norms,
		tris:  tris,
		projX: make([]float32, len(verts)),
		projY: make([]float32, len(verts)),
		projZ: make([]float32, len(verts)),
		rotN:  make([]vec3, len(verts)),
	}
}

func (mesh *mesh3D) ensureZBuf(n int) {
	if cap(mesh.zbuf) < n {
		mesh.zbuf = make([]float32, n)
	} else {
		mesh.zbuf = mesh.zbuf[:n]
	}
	for i := range mesh.zbuf {
		mesh.zbuf[i] = 1e9
	}
}

// fillBackdrop paints a clean studio vertical gradient in O(H) color ops so
// 3D rasterization stays sub-millisecond and zlib compression stays tiny.
func fillBackdrop(fb *m.Framebuffer, dark bool, _ float64) {
	w, h := fb.Width, fb.Height
	if w <= 0 || h <= 0 {
		return
	}
	topR, topG, topB := 18.0, 22.0, 34.0
	botR, botG, botB := 10.0, 13.0, 21.0
	if !dark {
		topR, topG, topB = 240.0, 244.0, 252.0
		botR, botG, botB = 222.0, 230.0, 244.0
	}
	pix := fb.Pix
	rowBytes := w * 4
	for y := range h {
		fy := float64(y) / float64(max(1, h-1))
		r := clampU8(topR + (botR-topR)*fy)
		g := clampU8(topG + (botG-topG)*fy)
		b := clampU8(topB + (botB-topB)*fy)
		base := y * rowBytes
		pix[base+0], pix[base+1], pix[base+2], pix[base+3] = r, g, b, 255
		for step := 4; step < rowBytes; step *= 2 {
			copy(pix[base+step:base+min(step*2, rowBytes)], pix[base:base+step])
		}
	}
}

func clampU8(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v)
}

func (mesh *mesh3D) render(fb *m.Framebuffer, yaw, pitch, zoom float64, dark, wire, faceted bool, t float64) {
	w, h := fb.Width, fb.Height
	if w <= 0 || h <= 0 {
		return
	}
	fillBackdrop(fb, dark, t)
	mesh.ensureZBuf(w * h)

	cy, sy := float32(math.Cos(yaw)), float32(math.Sin(yaw))
	cp, sp := float32(math.Cos(pitch)), float32(math.Sin(pitch))
	cx := float32(w) * 0.5
	cyScr := float32(h) * 0.5
	scale := float32(min(w, h)) * 0.42 * float32(zoom)

	for i, v := range mesh.verts {
		rx := v.x*cy - v.z*sy
		rz := v.x*sy + v.z*cy
		ry := v.y*cp - rz*sp
		rz2 := v.y*sp + rz*cp
		dist := float32(3.4) + rz2
		if dist < 0.35 {
			dist = 0.35
		}
		inv := 2.6 / dist
		mesh.projX[i] = cx + rx*scale*inv
		mesh.projY[i] = cyScr + ry*scale*inv
		mesh.projZ[i] = dist

		n := mesh.norms[i]
		nx := n.x*cy - n.z*sy
		nz := n.x*sy + n.z*cy
		ny := n.y*cp - nz*sp
		nz2 := n.y*sp + nz*cp
		mesh.rotN[i] = vec3{nx, ny, nz2}
	}

	// Key light + cool rim light in camera space.
	const lx, ly, lz = -0.52, -0.58, -0.62
	const rxL, ryL, rzL = 0.65, 0.30, -0.70
	pix := fb.Pix
	zbuf := mesh.zbuf

	for idx, tr := range mesh.tris {
		x0, y0, z0 := mesh.projX[tr.a], mesh.projY[tr.a], mesh.projZ[tr.a]
		x1, y1, z1 := mesh.projX[tr.b], mesh.projY[tr.b], mesh.projZ[tr.b]
		x2, y2, z2 := mesh.projX[tr.c], mesh.projY[tr.c], mesh.projZ[tr.c]

		area := (x1-x0)*(y2-y0) - (y1-y0)*(x2-x0)
		if area >= 0 {
			continue // backface cull
		}
		invArea := 1.0 / area

		minX := max(0, int(math.Floor(float64(min(x0, min(x1, x2))))))
		maxX := min(w-1, int(math.Ceil(float64(max(x0, max(x1, x2))))))
		minY := max(0, int(math.Floor(float64(min(y0, min(y1, y2))))))
		maxY := min(h-1, int(math.Ceil(float64(max(y0, max(y1, y2))))))
		if minX > maxX || minY > maxY {
			continue
		}

		na, nb, nc := mesh.rotN[tr.a], mesh.rotN[tr.b], mesh.rotN[tr.c]
		nx := (na.x + nb.x + nc.x) / 3
		ny := (na.y + nb.y + nc.y) / 3
		nz := (na.z + nb.z + nc.z) / 3
		nl := float32(math.Sqrt(float64(nx*nx + ny*ny + nz*nz)))
		if nl > 0 {
			nx, ny, nz = nx/nl, ny/nl, nz/nl
		}

		diff := max(float32(0), nx*lx+ny*ly+nz*lz)
		rim := max(float32(0), nx*rxL+ny*ryL+nz*rzL)
		// Blinn-Phong half-vector specular highlight.
		hx, hy, hz := float32(lx), float32(ly), float32(lz)-float32(1.0)
		hl := float32(math.Sqrt(float64(hx*hx + hy*hy + hz*hz)))
		specDot := max(float32(0), (nx*hx+ny*hy+nz*hz)/hl)
		spec := specDot * specDot * specDot * specDot * specDot * specDot * 0.72

		// Iridescent OKLCH-inspired RGB gradient from normal + time.
		huePhase := float64(nx)*1.3 + float64(ny)*1.1 + t*0.55
		if faceted {
			huePhase += float64(idx%7) * 0.28
		}
		baseR := 0.52 + 0.44*math.Sin(huePhase)
		baseG := 0.54 + 0.42*math.Sin(huePhase+2.094)
		baseB := 0.62 + 0.36*math.Sin(huePhase+4.188)

		amb := 0.22
		if !dark {
			amb = 0.28
		}
		shade := amb + float64(diff)*0.88
		cr := clampU8((baseR*shade + float64(rim)*0.24 + float64(spec)*1.05) * 255)
		cg := clampU8((baseG*shade + float64(rim)*0.34 + float64(spec)*1.05) * 255)
		cb := clampU8((baseB*shade + float64(rim)*0.54 + float64(spec)*1.10) * 255)

		for py := minY; py <= maxY; py++ {
			fy := float32(py) + 0.5
			row := py * w
			for px := minX; px <= maxX; px++ {
				fx := float32(px) + 0.5
				w0 := ((x2-x1)*(fy-y1) - (y2-y1)*(fx-x1)) * invArea
				if w0 < 0 {
					continue
				}
				w1 := ((x0-x2)*(fy-y2) - (y0-y2)*(fx-x2)) * invArea
				if w1 < 0 {
					continue
				}
				w2 := 1 - w0 - w1
				if w2 < 0 {
					continue
				}
				z := w0*z0 + w1*z1 + w2*z2
				zi := row + px
				if z < zbuf[zi] {
					zbuf[zi] = z
					off := zi * 4
					pix[off+0] = cr
					pix[off+1] = cg
					pix[off+2] = cb
					pix[off+3] = 255
				}
			}
		}

		if wire && idx%4 == 0 {
			edgeCol := m.OKLCHA(0.92, 0.08, 200, 0.45)
			if !dark {
				edgeCol = m.OKLCHA(0.25, 0.08, 250, 0.45)
			}
			fb.DrawLineAA(float64(x0), float64(y0), float64(x1), float64(y1), edgeCol)
		}
	}
}

func drawCrystalOrbits(fb *m.Framebuffer, yaw, pitch, zoom, t float64, dark bool) {
	w, h := fb.Width, fb.Height
	cx, cy := float64(w)*0.5, float64(h)*0.5
	scale := float64(min(w, h)) * 0.42 * zoom
	for ring := range 3 {
		tilt := float64(ring)*1.05 + 0.35
		hue := math.Mod(185+float64(ring)*65+t*30, 360)
		col := m.OKLCHA(0.78, 0.16, hue, 0.65)
		if !dark {
			col = m.OKLCHA(0.45, 0.16, hue, 0.65)
		}
		const steps = 48
		var prevX, prevY float64
		for i := 0; i <= steps; i++ {
			a := float64(i) * 2 * math.Pi / steps
			rad := 1.48 + float64(ring)*0.16
			ox := math.Cos(a) * rad
			oy := math.Sin(a) * rad * math.Sin(tilt)
			oz := math.Sin(a) * rad * math.Cos(tilt)
			rx := ox*math.Cos(yaw) - oz*math.Sin(yaw)
			rz := ox*math.Sin(yaw) + oz*math.Cos(yaw)
			ry := oy*math.Cos(pitch) - rz*math.Sin(pitch)
			rz2 := oy*math.Sin(pitch) + rz*math.Cos(pitch)
			inv := 2.6 / max(0.4, 3.4+rz2)
			sx, sy := cx+rx*scale*inv, cy+ry*scale*inv
			if i > 0 {
				fb.DrawLineAA(prevX, prevY, sx, sy, col)
			}
			prevX, prevY = sx, sy
		}
		// Orbiting glowing satellite node on each ring.
		sa := t*(1.4+float64(ring)*0.45) + float64(ring)*2.1
		rad := 1.48 + float64(ring)*0.16
		ox, oy, oz := math.Cos(sa)*rad, math.Sin(sa)*rad*math.Sin(tilt), math.Sin(sa)*rad*math.Cos(tilt)
		rx := ox*math.Cos(yaw) - oz*math.Sin(yaw)
		rz := ox*math.Sin(yaw) + oz*math.Cos(yaw)
		ry := oy*math.Cos(pitch) - rz*math.Sin(pitch)
		rz2 := oy*math.Sin(pitch) + rz*math.Cos(pitch)
		inv := 2.6 / max(0.4, 3.4+rz2)
		fb.FillCircle(int(cx+rx*scale*inv), int(cy+ry*scale*inv), 3, m.OKLCH(0.88, 0.17, hue))
	}
}

func drawPlasmaScene(fb *m.Framebuffer, t, zoom float64) {
	w, h := fb.Width, fb.Height
	if w <= 0 || h <= 0 {
		return
	}
	pix := fb.Pix
	scale := 4.2 / max(0.3, zoom)
	ox0, oy0 := 0.5+0.28*fastCos(t*0.9), 0.5+0.24*fastSin(t*1.1)
	ox1, oy1 := 0.5+0.30*fastSin(t*0.7+1.8), 0.5+0.26*fastCos(t*0.85+0.6)
	invW := 1.0 / float64(max(1, w-1))
	invH := 1.0 / float64(max(1, h-1))
	hueShift := 200.0 + t*36.0 + 720.0

	for y := range h {
		fy := float64(y) * invH
		ny := (fy - 0.5) * scale
		ny2 := ny * ny
		cy := fastCos(ny*1.9 - t*1.1)
		dy0 := (fy - oy0) * (fy - oy0)
		dy1 := (fy - oy1) * (fy - oy1)
		row := y * w * 4
		for x := range w {
			fx := float64(x) * invW
			nx := (fx - 0.5) * scale * 1.4

			v := fastSin(nx*1.6+t*1.3) + cy + fastSin((nx+ny)*1.2+t*0.8) +
				fastCos(math.Sqrt(nx*nx+ny2)*2.6-t*1.9)

			d0 := (fx-ox0)*(fx-ox0) + dy0
			d1 := (fx-ox1)*(fx-ox1) + dy1
			glow := 0.018/(d0+0.012) + 0.018/(d1+0.012)

			norm := max(0, min(1, (v+4.0)*0.125+glow*0.42))
			li := min(lutBands-1, int(norm*float64(lutBands-1)))
			hi := int(hueShift+v*46+glow*65) % lutHues
			if hi < 0 {
				hi += lutHues
			}
			rgb := plasmaLUT[li][hi]
			off := row + x*4
			pix[off+0], pix[off+1], pix[off+2], pix[off+3] = rgb[0], rgb[1], rgb[2], 255
		}
	}
}

func drawJuliaScene(fb *m.Framebuffer, t, zoom float64) {
	w, h := fb.Width, fb.Height
	if w <= 0 || h <= 0 {
		return
	}
	cr := float32(0.7885 * fastCos(t*0.42))
	ci := float32(0.7885 * fastSin(t*0.42))
	span := float32(1.55 / max(0.35, zoom))
	aspect := float32(w) / float32(max(1, h))
	const maxIter = 32
	pix := fb.Pix
	invW := float32(2.0) / float32(max(1, w-1))
	invH := float32(2.0) / float32(max(1, h-1))
	tShift := int(t * 22)

	for y := range h {
		zy0 := (float32(y)*invH - 1) * span
		row := y * w * 4
		for x := range w {
			zx := (float32(x)*invW - 1) * span * aspect
			zy := zy0
			iter := 0
			for iter < maxIter && zx*zx+zy*zy <= 4.0 {
				zx, zy = zx*zx-zy*zy+cr, 2*zx*zy+ci
				iter++
			}
			off := row + x*4
			if iter == maxIter {
				pix[off+0], pix[off+1], pix[off+2], pix[off+3] = 10, 12, 20, 255
				continue
			}
			rgb := juliaLUT[(iter*8+tShift)&255]
			pix[off+0], pix[off+1], pix[off+2], pix[off+3] = rgb[0], rgb[1], rgb[2], 255
		}
	}
}

// --- Live FrameStats Telemetry Store ---

type frameTelemetry struct {
	Stats   m.FrameStats
	FPS     float64
	Frames  uint64
	Skipped uint64
}

type telemetryCollector struct {
	mu          sync.Mutex
	store       *m.Store[frameTelemetry]
	frames      uint64
	skipped     uint64
	winStart    time.Time
	winFrames   int
	fps         float64
	lastPublish time.Time
}

func newTelemetryCollector() *telemetryCollector {
	return &telemetryCollector{store: m.NewStore(frameTelemetry{})}
}

func (tc *telemetryCollector) Record(st m.FrameStats) {
	now := time.Now()
	tc.mu.Lock()
	tc.frames++
	tc.skipped += uint64(max(0, st.SkippedFrames))
	if tc.winStart.IsZero() {
		tc.winStart = now
	} else {
		tc.winFrames++
		if el := now.Sub(tc.winStart); el >= 250*time.Millisecond {
			inst := float64(tc.winFrames) / el.Seconds()
			if tc.fps == 0 {
				tc.fps = inst
			} else {
				tc.fps = tc.fps*0.6 + inst*0.4
			}
			tc.winStart = now
			tc.winFrames = 0
		}
	}
	shouldPublish := tc.lastPublish.IsZero() || now.Sub(tc.lastPublish) >= 200*time.Millisecond
	var snap frameTelemetry
	if shouldPublish {
		tc.lastPublish = now
		snap = frameTelemetry{Stats: st, FPS: tc.fps, Frames: tc.frames, Skipped: tc.skipped}
	}
	tc.mu.Unlock()
	if shouldPublish {
		tc.store.Set(snap)
	}
}

var telemetry = newTelemetryCollector()

type sceneMeshes struct {
	mu      sync.Mutex
	torus   *mesh3D
	crystal *mesh3D
}

type renderReq struct {
	Scene  sceneKind
	Mode   m.GraphicsMode
	Yaw    float64
	Pitch  float64
	Zoom   float64
	Time   float64
	Dark   bool
	Wire   bool
	Meshes *sceneMeshes
}

func drawFrame(fb *m.Framebuffer, r renderReq) {
	r.Meshes.mu.Lock()
	defer r.Meshes.mu.Unlock()
	switch r.Scene {
	case sceneTorus:
		r.Meshes.torus.render(fb, r.Yaw, r.Pitch, r.Zoom, r.Dark, r.Wire, false, r.Time)
	case sceneCrystal:
		r.Meshes.crystal.render(fb, r.Yaw, r.Pitch, r.Zoom, r.Dark, r.Wire, true, r.Time)
		drawCrystalOrbits(fb, r.Yaw, r.Pitch, r.Zoom, r.Time, r.Dark)
	case scenePlasma:
		drawPlasmaScene(fb, r.Time, r.Zoom)
	case sceneJulia:
		drawJuliaScene(fb, r.Time, r.Zoom)
	}
}

type viewportProps struct {
	Scene    sceneKind
	Mode     m.GraphicsMode
	Zoom     float64
	Speed    float64
	Paused   bool
	Wire     bool
	Dark     bool
	OnWheelZ func(float64)
}

// viewport isolates the 60fps animation state so only the Pixels leaf updates per frame.
var viewport = m.Component(func(c *m.Ctx, p viewportProps) m.Node {
	yaw, setYaw := m.UseState(c, 0.55)
	pitch, setPitch := m.UseState(c, 0.48)
	elapsed, setElapsed := m.UseState(c, 0.0)
	dragPrev := m.UseRef(c, [2]int{-1, -1})
	meshes := m.UseMemo(c, func() *sceneMeshes {
		return &sceneMeshes{torus: newTorusMesh(), crystal: newCrystalMesh()}
	})

	m.UseFrame(c, !p.Paused, func(dt time.Duration) {
		sec := min(0.05, dt.Seconds()) * p.Speed
		setYaw(yaw + sec*0.85)
		setElapsed(elapsed + sec)
	})

	req := renderReq{
		Scene:  p.Scene,
		Mode:   p.Mode,
		Yaw:    yaw,
		Pitch:  pitch,
		Zoom:   p.Zoom,
		Time:   elapsed,
		Dark:   p.Dark,
		Wire:   p.Wire,
		Meshes: meshes,
	}

	return m.PixelsMode(p.Mode, req, m.Props{
		ID:        "viewport",
		Focusable: true,
		AutoFocus: true,
		Style:     m.NewStyle().WPct(100).HPct(100).CursorShape(m.MouseShapeGrab),
		OnMouseDown: func(ev *m.MouseEvent) {
			if ev.Button == m.MouseLeft {
				dragPrev.Current = [2]int{ev.X, ev.Y}
			}
		},
		OnMouseMove: func(ev *m.MouseEvent) {
			if ev.Action == m.MouseDrag && dragPrev.Current[0] >= 0 {
				dx := float64(ev.X - dragPrev.Current[0])
				dy := float64(ev.Y - dragPrev.Current[1])
				dragPrev.Current = [2]int{ev.X, ev.Y}
				setYaw(yaw + dx*0.08)
				setPitch(max(-1.4, min(1.4, pitch+dy*0.08)))
			}
		},
		OnMouseUp: func(*m.MouseEvent) { dragPrev.Current = [2]int{-1, -1} },
		OnWheel: func(ev *m.MouseEvent) {
			if ev.Action == m.MouseWheelUp {
				p.OnWheelZ(0.15)
			} else if ev.Action == m.MouseWheelDown {
				p.OnWheelZ(-0.15)
			}
		},
	}, drawFrame)
})

type hudProps struct {
	Scene      sceneKind
	SetScene   func(sceneKind)
	BlitterIdx int
	SetBlitter func(int)
	Speed      float64
	SetSpeed   func(float64)
	Wire       bool
	SetWire    func(bool)
	Paused     bool
	SetPaused  func(bool)
	Pos        [2]int
	SetPos     func([2]int)
	Win        m.Rect
}

// telemetryHUD floats in an opaque Portal over the 60fps 3D scene to prove automatic
// 4-piece native Kitty/Sixel image occlusion and display live pipeline metrics.
var telemetryHUD = m.Component(func(c *m.Ctx, p hudProps) m.Node {
	th := m.UseTheme(c)
	app := m.UseApp(c)
	snap := m.UseStore(c, telemetry.store)
	dragOff := m.UseRef(c, [2]int{0, 0})

	hudW := min(40, max(32, p.Win.W-4))
	const hudH = 15
	x := max(1, min(max(1, p.Win.W-hudW-1), p.Pos[0]))
	y := max(2, min(max(2, p.Win.H-hudH-1), p.Pos[1]))

	st := snap.Stats
	caps := app.Capabilities()
	kb := float64(st.BytesWritten) / 1024.0
	paintMs := float64(st.PaintDuration) / float64(time.Millisecond)
	diffMs := float64(st.DiffDuration) / float64(time.Millisecond)

	backend := "Text"
	if caps.SupportsPixels() {
		backend = "Pixels"
	}

	stateLabel := "LIVE"
	stateRole := m.RoleSuccess
	if p.Paused {
		stateLabel = "PAUSED"
		stateRole = m.RoleWarning
	}

	dragHeader := m.Box(m.Props{
		Style: m.NewStyle().WPct(100).Row().Justify(m.JustifySpaceBetween).Align(m.AlignCenter).CursorShape(m.MouseShapeMove),
		OnMouseDown: func(ev *m.MouseEvent) {
			ev.StopPropagation()
			dragOff.Current = [2]int{ev.X - x, ev.Y - y}
		},
		OnMouseMove: func(ev *m.MouseEvent) {
			if ev.Action == m.MouseDrag {
				ev.StopPropagation()
				nx := max(1, min(max(1, p.Win.W-hudW-1), ev.X-dragOff.Current[0]))
				ny := max(2, min(max(2, p.Win.H-hudH-1), ev.Y-dragOff.Current[1]))
				p.SetPos([2]int{nx, ny})
			}
		},
	},
		m.Heading("Telemetry"),
		m.Badge(m.BadgeProps{Label: stateLabel, Role: stateRole, Filled: true}),
	)

	is3D := p.Scene == sceneTorus || p.Scene == sceneCrystal
	muted := m.NewStyle().FGColor(th.FGSecondary).NoWrapText().Truncate()
	return m.PortalWith(m.PortalProps{ZIndex: 80},
		m.Card(m.CardProps{
			ID:        "hud-card",
			Header:    dragHeader,
			Elevation: 4,
			Opaque:    true,
			Shadow:    true,
			Rounded:   m.RadiusLG,
			Style:     m.NewStyle().Absolute().LeftOffset(x).TopOffset(y).W(hudW).H(hudH).PadXY(2, 0).GapAll(0),
		},
			m.HStack(
				m.Textf("%.1f FPS", snap.FPS),
				m.Spacer(),
				m.Text(fmt.Sprintf("%s · %.1f KB/f", backend, kb), muted),
			),
			m.Text(fmt.Sprintf("Paint %.2fms · Diff %.2fms", paintMs, diffMs), muted),
			m.Divider(),
			m.Select(m.SelectProps[sceneKind]{
				ID:       "sel-scene",
				Compact:  true,
				Style:    m.NewStyle().WPct(100),
				Options:  sceneChoices,
				Value:    &p.Scene,
				OnChange: p.SetScene,
			}),
			m.Select(m.SelectProps[int]{
				ID:       "sel-blitter",
				Compact:  true,
				Style:    m.NewStyle().WPct(100),
				Options:  blitterChoices,
				Value:    &p.BlitterIdx,
				OnChange: p.SetBlitter,
			}),
			m.Box(m.Props{Style: m.NewStyle().H(1)}),
			m.Slider(m.SliderProps{
				ID:        "sl-speed",
				Label:     "Speed",
				Min:       0.2,
				Max:       2.5,
				Step:      0.1,
				Value:     &p.Speed,
				ShowValue: true,
				OnChange:  p.SetSpeed,
			}),
			m.Box(m.Props{Style: m.NewStyle().H(1)}),
			m.HStack(
				m.Switch(m.SwitchProps{ID: "sw-wire", Label: "Wireframe", Checked: &p.Wire, Disabled: !is3D, OnChange: p.SetWire}),
				m.Spacer(),
				m.Button(m.ButtonProps{
					Label:   ternary(p.Paused, "Resume", "Pause"),
					Variant: m.ButtonSolid,
					Compact: true,
					OnClick: func() { p.SetPaused(!p.Paused) },
				}),
			).Style(m.NewStyle().Align(m.AlignCenter)),
		),
	)
})

func ternary[T any](cond bool, a, b T) T {
	if cond {
		return a
	}
	return b
}

var pixelsApp = m.View(func(c *m.Ctx) m.Node {
	app := m.UseApp(c)
	tc := m.UseThemeControls(c)
	th := tc.Theme
	win := m.UseWindowSize(c)

	scene, setScene := m.UseState(c, sceneTorus)
	blitterIdx, setBlitterIdx := m.UseState(c, 0)
	paused, setPaused := m.UseState(c, false)
	wire, setWire := m.UseState(c, false)
	showHUD, setShowHUD := m.UseState(c, true)
	showKeys, setShowKeys := m.UseState(c, false)
	speed, setSpeed := m.UseState(c, 1.0)
	targetZoom, setTargetZoom := m.UseState(c, 1.0)
	hudPos, setHudPos := m.UseState(c, [2]int{3, 3})

	zoom := m.UseSpring(c, targetZoom, m.SpringBouncy)

	m.UseCommands(c,
		m.Command("scene", "Scene", func() { setScene(sceneKind((int(scene) + 1) % len(sceneChoices))) }, "s"),
		m.Command("blitter", "Blitter", func() { setBlitterIdx((blitterIdx + 1) % len(blitters)) }, "b"),
		m.Command("pause", ternary(paused, "Resume", "Pause"), func() { setPaused(!paused) }, "space", "p"),
		m.Command("wire", "Wireframe", func() { setWire(!wire) }, "w"),
		m.Command("hud", "HUD", func() { setShowHUD(!showHUD) }, "h"),
		m.Command("keys", "Shortcuts", func() { setShowKeys(!showKeys) }, "?"),
		m.Command("theme", "Theme", tc.ToggleMode, "m"),
		m.Command("zin", "Zoom In", func() { setTargetZoom(min(2.4, targetZoom+0.2)) }, "+", "="),
		m.Command("zout", "Zoom Out", func() { setTargetZoom(max(0.45, targetZoom-0.2)) }, "-"),
		m.Command("quit", "Quit", app.Quit, "q"),
	)

	keyRow := func(k, desc string) m.Node {
		return m.HStack(
			m.Text(k, m.NewStyle().W(9).Bold().FGColor(th.Primary).NoWrapText().Fixed()),
			m.Text(desc, m.NewStyle().FGColor(th.FGSecondary).NoWrapText()),
		)
	}
	keysPopover := m.Popover(m.PopoverProps{
		Open:    showKeys,
		Width:   34,
		Height:  9,
		OnClose: func() { setShowKeys(false) },
		Content: m.VStack(
			m.Heading("Shortcuts"),
			keyRow("Drag", "Orbit camera / drag HUD"),
			keyRow("Wheel/+/-", "Zoom"),
			keyRow("S / B", "Scene / Blitter"),
			keyRow("Space / W", "Pause / Wireframe"),
			keyRow("H / M", "HUD / Dark-Light"),
			keyRow("Q", "Quit"),
		),
	}, m.Button(m.ButtonProps{
		Label:   "?",
		Variant: m.ButtonFlat,
		Compact: true,
		OnClick: func() { setShowKeys(!showKeys) },
	}))

	curBlitter := blitters[blitterIdx]
	var headerMeta m.Node
	if !showHUD {
		headerMeta = m.Pill(m.PillProps{Label: sceneChoices[scene].Label + " · " + curBlitter.Name, Tinted: true})
	}
	header := m.HStack(
		m.Text("3D Studio", m.NewStyle().Bold().Gradient(th.Primary, th.Secondary).Fixed()),
		headerMeta,
		m.Spacer(),
		m.Button(m.ButtonProps{Label: "HUD", Variant: m.ButtonFlat, Compact: true, OnClick: func() { setShowHUD(!showHUD) }}),
		keysPopover,
	).Gap(1).Style(m.NewStyle().WPct(100).H(1).Fixed().PadXY(2, 0).Align(m.AlignCenter))

	var hud m.Node
	if showHUD && win.W >= 42 && win.H >= 18 {
		hud = telemetryHUD(hudProps{
			Scene:      scene,
			SetScene:   setScene,
			BlitterIdx: blitterIdx,
			SetBlitter: setBlitterIdx,
			Speed:      speed,
			SetSpeed:   setSpeed,
			Wire:       wire,
			SetWire:    setWire,
			Paused:     paused,
			SetPaused:  setPaused,
			Pos:        hudPos,
			SetPos:     setHudPos,
			Win:        win,
		})
	}

	return m.VStack(
		m.Window(m.WindowProps{
			Title:    fmt.Sprintf("3D Studio · %s", sceneChoices[scene].Label),
			HasTitle: true,
		}),
		header,
		m.Box(m.Props{Style: m.NewStyle().WPct(100).Grow(1).Basis(m.Cells(0)).Clip()},
			viewport(viewportProps{
				Scene:  scene,
				Mode:   curBlitter.Mode,
				Zoom:   zoom,
				Speed:  speed,
				Paused: paused,
				Wire:   wire,
				Dark:   tc.Mode == m.ModeDark,
				OnWheelZ: func(delta float64) {
					setTargetZoom(max(0.45, min(2.4, targetZoom+delta)))
				},
			}),
		),
		hud,
	).Style(m.NewStyle().WPct(100).HPct(100))
})

var appRoot = m.View(func(c *m.Ctx) m.Node {
	mode, setMode := m.UseState(c, m.ModeDark)
	bg := m.Hex("#0E111A")
	if mode == m.ModeLight {
		bg = m.Hex("#EEF2F8")
	}
	return m.ThemeProvider(m.ThemeProviderProps{
		Mode:         &mode,
		OnModeChange: setMode,
		Background:   bg,
	}, pixelsApp())
})

func main() {
	if err := m.Run(appRoot(), m.WithFPS(60), m.WithFrameStats(telemetry.Record)); err != nil && !errors.Is(err, m.ErrInterrupted) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
