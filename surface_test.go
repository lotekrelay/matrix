package matrix

import (
	"bytes"
	"image/png"
	"testing"
)

func TestUnifiedPixelAndTextRenderModes(t *testing.T) {
	v := 0.65
	checked := true
	ui := func() Node {
		return ThemeProvider(ThemeProviderProps{},
			VStack(
				Card(CardProps{
					Title:     "Unified Surface",
					Elevation: 3,
					Shadow:    true,
					Rounded:   RadiusLG,
					Style:     NewStyle().W(44).PadXY(2, 1).GapAll(1),
				},
					Progress(ProgressProps{Value: v, ShowPercent: true}),
					HStack(
						Switch(SwitchProps{Label: "Active", Checked: &checked}),
						Spacer(),
						Button(ButtonProps{Label: "Apply", Variant: ButtonSolid, Compact: true}),
					).Gap(1),
				),
			).Style(NewStyle().WPct(100).HPct(100).Justify(JustifyCenter).Align(AlignCenter)),
		)
	}

	// 1. RenderAuto keeps the terminal's own text on a terminal that can only show pixels by
	//    replacing the whole screen with an image: the frame is text, never an inline image.
	inlineImageCaps := Capabilities{
		ColorProfile:   ProfileTrueColor,
		ITerm2Graphics: true,
		SyncOutput:     true,
		CellWidthPx:    10,
		CellHeightPx:   20,
	}
	var autoOut bytes.Buffer
	autoRoot, err := CreateRoot(
		WithTerminal(newIOTerminal(nil, &autoOut, inlineImageCaps)),
		WithoutProbe(),
		WithoutSignals(),
	)
	if err != nil {
		t.Fatalf("CreateRoot(auto): %v", err)
	}
	defer autoRoot.Unmount()
	autoRoot.Render(ui())
	autoRoot.flushSync()
	if bytes.Contains(autoOut.Bytes(), []byte("\x1b]1337;")) || bytes.Contains(autoOut.Bytes(), []byte("\x1b_G")) {
		t.Fatalf("RenderAuto drew the screen as an image on an inline-image terminal")
	}
	if !bytes.Contains(autoOut.Bytes(), []byte("Unified Surface")) {
		t.Fatalf("RenderAuto must send the title as terminal text, got len=%d", autoOut.Len())
	}

	//    RenderPixels asks for the image, and Screen() still mirrors the text cells.
	var pixelOut bytes.Buffer
	pixelTerm := newIOTerminal(nil, &pixelOut, inlineImageCaps)
	root, err := CreateRoot(
		WithTerminal(pixelTerm),
		WithoutProbe(),
		WithoutSignals(),
		WithRenderMode(RenderPixels),
	)
	if err != nil {
		t.Fatalf("CreateRoot: %v", err)
	}
	defer root.Unmount()
	root.Render(ui())
	root.flushSync()

	if !bytes.Contains(pixelOut.Bytes(), []byte("\x1b]1337;File=inline=1;")) {
		t.Fatalf("expected RenderPixels to stream a pixel frame on an inline-image terminal, got len=%d", pixelOut.Len())
	}
	if bytes.Contains(pixelOut.Bytes(), []byte("Unified Surface")) {
		t.Fatalf("a whole-screen image frame must not also send the text")
	}
	if !bytes.Contains([]byte(root.Screen().PlainText()), []byte("Unified Surface")) {
		t.Fatalf("expected Screen() text cells mirrored during full-frame pixel rendering")
	}

	// Verify RenderFramebuffer produces a crisp decodable PNG image.
	fb := root.RenderFramebuffer(20, 40)
	if fb == nil || fb.Width != 80*20 || fb.Height != 24*40 {
		t.Fatalf("unexpected framebuffer size: %+v", fb)
	}
	var pngBuf bytes.Buffer
	if err := fb.EncodePNG(&pngBuf); err != nil {
		t.Fatalf("EncodePNG: %v", err)
	}
	img, err := png.Decode(&pngBuf)
	if err != nil {
		t.Fatalf("png.Decode: %v", err)
	}
	if img.Bounds().Dx() != fb.Width || img.Bounds().Dy() != fb.Height {
		t.Fatalf("decoded PNG size mismatch: got %v want %dx%d", img.Bounds(), fb.Width, fb.Height)
	}

	// 2. Developer forcing WithRenderMode(RenderText) guarantees pure first-class text
	//    rendering even on a pixel-capable terminal, with seamless elevated half-block cards.
	var textOut bytes.Buffer
	textTerm := newIOTerminal(nil, &textOut, Capabilities{
		ColorProfile:   ProfileTrueColor,
		ITerm2Graphics: true,
		RoundedCaps:    true,
		SyncOutput:     true,
	})
	textRoot, err := CreateRoot(
		WithTerminal(textTerm),
		WithoutProbe(),
		WithoutSignals(),
		WithRenderMode(RenderText),
	)
	if err != nil {
		t.Fatalf("CreateRoot(RenderText): %v", err)
	}
	defer textRoot.Unmount()
	textRoot.Render(ui())
	textRoot.flushSync()

	if bytes.Contains(textOut.Bytes(), []byte("\x1b]1337;")) || bytes.Contains(textOut.Bytes(), []byte("\x1b_G")) {
		t.Fatalf("WithRenderMode(RenderText) must never emit pixel graphics")
	}
	if !bytes.Contains([]byte(textRoot.Screen().PlainText()), []byte("▄")) {
		t.Fatalf("expected elevated card in text mode to render seamless half-block surface contour")
	}

	// 3. Verify internal full-frame protocol encoders across all transports + Kitty double-buffer delete.
	for _, tc := range []struct {
		name string
		caps Capabilities
		want string
	}{
		{"kitty", Capabilities{KittyGraphics: true, SyncOutput: true}, "\x1b_Ga=t,f=32"},
		{"iterm2", Capabilities{ITerm2Graphics: true, SyncOutput: true}, "\x1b]1337;File=inline=1;"},
		{"sixel", Capabilities{Sixel: true}, "\x1bP0;1;0q"},
		{"tmux-kitty", Capabilities{KittyGraphics: true, InTmux: true}, "\x1bPtmux;\x1b\x1b_G"},
	} {
		out, ok := encodeFullPixelFrame(nil, fb, 80, 24, tc.caps, 1)
		if !ok || !bytes.Contains(out, []byte(tc.want)) {
			t.Fatalf("%s: encodeFullPixelFrame ok=%v missing %q (len=%d)", tc.name, ok, tc.want, len(out))
		}
	}
	out2, ok := encodeFullPixelFrame(nil, fb, 80, 24, Capabilities{KittyGraphics: true, SyncOutput: true}, 2)
	if !ok || !bytes.Contains(out2, []byte("\x1b_Ga=d,d=I,i=")) {
		t.Fatalf("frame 2: expected delete of previous ping-pong image ID")
	}
}

// The whole screen becomes one image only when the application asks for pixels and the
// terminal has no way to put them under its own text.
func TestWholeScreenImageIsOptIn(t *testing.T) {
	morph := &HostNode{style: Style{Morph: true}}
	plain := &HostNode{}
	iterm := Capabilities{ITerm2Graphics: true, CellWidthPx: 10, CellHeightPx: 20}
	sixelOdd := Capabilities{Sixel: true, CellWidthPx: 9, CellHeightPx: 19}
	sixelEven := Capabilities{Sixel: true, CellWidthPx: 9, CellHeightPx: 18}
	sixelUnknown := Capabilities{Sixel: true}
	kitty := Capabilities{KittyGraphics: true, ITerm2Graphics: true, Sixel: true}
	for _, tc := range []struct {
		name   string
		inline bool
		mode   SurfaceRenderMode
		caps   Capabilities
		root   *HostNode
		want   bool
	}{
		{"auto, inline images", false, RenderAuto, iterm, morph, false},
		{"auto, sixel off the cell grid", false, RenderAuto, sixelOdd, morph, false},
		{"auto, sixel with unknown cell size", false, RenderAuto, sixelUnknown, morph, false},
		{"auto, sixel on the cell grid", false, RenderAuto, sixelEven, morph, false},
		{"auto, no graphics", false, RenderAuto, Capabilities{}, morph, false},
		{"text, inline images", false, RenderText, iterm, morph, false},
		{"text, sixel", false, RenderText, sixelOdd, morph, false},
		{"pixels, inline images", false, RenderPixels, iterm, morph, true},
		{"pixels, inline images, text-only tree", false, RenderPixels, iterm, plain, true},
		{"pixels, sixel", false, RenderPixels, sixelOdd, morph, true},
		{"pixels, sixel on the cell grid", false, RenderPixels, sixelEven, morph, true},
		{"pixels, sixel, nothing to draw in pixels", false, RenderPixels, sixelOdd, plain, false},
		{"pixels, kitty places pixels under text", false, RenderPixels, kitty, morph, false},
		{"pixels, no graphics", false, RenderPixels, Capabilities{}, morph, false},
		{"pixels, inline mode keeps the scrollback", true, RenderPixels, iterm, morph, false},
	} {
		if got := shouldUseFullPixelFrame(tc.inline, tc.mode, tc.caps, tc.root, nil); got != tc.want {
			t.Errorf("%s: whole-screen image = %v, want %v", tc.name, got, tc.want)
		}
	}
	// Off the cell grid, automatic mode draws surfaces in text rather than in misaligned sixels.
	if proto, native := isNativePixelProto(RenderAuto, sixelOdd); native {
		t.Errorf("sixel off the cell grid draws surfaces natively as %v", proto)
	}
}

func TestVSCodeProbeGatesImageProtocols(t *testing.T) {
	// VS Code without DA1 Sixel param 4 means terminal.integrated.enableImages is disabled;
	// probe must clear ITerm2Graphics so auto pixel negotiation falls back cleanly to text.
	ps := newProbeState(Capabilities{InVSCode: true, ITerm2Graphics: true})
	ps.applyEvent(da1Event{Params: []int{62, 22}})
	if caps := ps.finalize(); caps.ITerm2Graphics || caps.Sixel || caps.SupportsPixels() {
		t.Fatalf("expected VS Code without DA1 param 4 to disable image protocols, got %+v", caps)
	}
	psOn := newProbeState(Capabilities{InVSCode: true, ITerm2Graphics: true})
	psOn.applyEvent(da1Event{Params: []int{62, 4, 22}})
	if caps := psOn.finalize(); !caps.ITerm2Graphics || !caps.Sixel || !caps.SupportsPixels() {
		t.Fatalf("expected VS Code with DA1 param 4 to enable pixel rendering, got %+v", caps)
	}
}

func TestDisplayTextPixelAndTextModes(t *testing.T) {
	ui := ThemeProvider(ThemeProviderProps{},
		VStack(DisplayText("50", DisplayTextProps{Scale: 3, Suffix: "%"})).
			Style(NewStyle().WPct(100).HPct(100).Justify(JustifyCenter).Align(AlignCenter)),
	)

	// Text mode renders crisp 2x2 Quadrant blocks + baseline suffix.
	var textOut bytes.Buffer
	textTerm := newIOTerminal(nil, &textOut, Capabilities{ColorProfile: ProfileTrueColor})
	tr, err := CreateRoot(WithTerminal(textTerm), WithoutProbe(), WithoutSignals(), WithRenderMode(RenderText))
	if err != nil {
		t.Fatalf("CreateRoot(text): %v", err)
	}
	defer tr.Unmount()
	tr.Render(ui)
	tr.flushSync()
	if !bytes.Contains([]byte(tr.Screen().PlainText()), []byte("%")) {
		t.Fatalf("expected text-mode DisplayText to render suffix")
	}

	// Pixel framebuffer renders non-empty anti-aliased OpenType glyphs.
	fb := tr.RenderFramebuffer(10, 20)
	if fb == nil || fb.Width != 800 || fb.Height != 480 {
		t.Fatalf("unexpected DisplayText framebuffer: %+v", fb)
	}
}
