package matrixtest

import (
	"bytes"
	"flag"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"

	"github.com/nickheyer/matrix"
)

var updateGolden = flag.Bool("update", false, "update golden test files")

// AssertGoldenText compares got against the golden text file at path after normalizing
// CRLF ("\r\n") line endings to LF ("\n"). When the -update test flag is set, path is
// created or overwritten with the normalized text.
func AssertGoldenText(tb TB, path string, got string) {
	tb.Helper()
	got = strings.ReplaceAll(got, "\r\n", "\n")
	if *updateGolden {
		if err := writeGoldenFile(path, []byte(got)); err != nil {
			tb.Fatalf("matrixtest.AssertGoldenText: write %s: %v", path, err)
		}
		return
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		tb.Fatalf("matrixtest.AssertGoldenText: read %s: %v (run with -update to create)", path, err)
		return
	}
	want := strings.ReplaceAll(string(raw), "\r\n", "\n")
	if got == want {
		return
	}
	tb.Fatalf("matrixtest.AssertGoldenText: %s mismatch (run with -update to refresh):\n%s", path, diffLines(want, got))
}

// AssertGoldenPNG compares fb against the golden PNG file at path. When the -update
// test flag is set, fb is encoded as PNG and written to path. Otherwise path is decoded
// and compared pixel-by-pixel with a summary of differing pixel count and first mismatch.
func AssertGoldenPNG(tb TB, path string, fb *matrix.Framebuffer) {
	tb.Helper()
	if fb == nil || fb.Width <= 0 || fb.Height <= 0 || len(fb.Pix) < fb.Width*fb.Height*4 {
		tb.Fatalf("matrixtest.AssertGoldenPNG: invalid framebuffer")
		return
	}
	if *updateGolden {
		var buf bytes.Buffer
		if err := png.Encode(&buf, framebufferToNRGBA(fb)); err != nil {
			tb.Fatalf("matrixtest.AssertGoldenPNG: encode %s: %v", path, err)
			return
		}
		if err := writeGoldenFile(path, buf.Bytes()); err != nil {
			tb.Fatalf("matrixtest.AssertGoldenPNG: write %s: %v", path, err)
		}
		return
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		tb.Fatalf("matrixtest.AssertGoldenPNG: read %s: %v (run with -update to create)", path, err)
		return
	}
	decoded, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		tb.Fatalf("matrixtest.AssertGoldenPNG: decode %s: %v", path, err)
		return
	}
	want := matrix.FramebufferFromImage(decoded)
	if fb.Width != want.Width || fb.Height != want.Height {
		tb.Fatalf("matrixtest.AssertGoldenPNG: %s size mismatch: got %dx%d, want %dx%d (run with -update to refresh)",
			path, fb.Width, fb.Height, want.Width, want.Height)
		return
	}
	gotPix := fb.Pix[:fb.Width*fb.Height*4]
	if bytes.Equal(gotPix, want.Pix) {
		return
	}

	mismatches := 0
	firstX, firstY := -1, -1
	var gotPx, wantPx [4]byte
	for y := range fb.Height {
		rowOff := y * fb.Width * 4
		for x := range fb.Width {
			off := rowOff + x*4
			if gotPix[off] != want.Pix[off] ||
				gotPix[off+1] != want.Pix[off+1] ||
				gotPix[off+2] != want.Pix[off+2] ||
				gotPix[off+3] != want.Pix[off+3] {
				if firstX < 0 {
					firstX, firstY = x, y
					copy(gotPx[:], gotPix[off:off+4])
					copy(wantPx[:], want.Pix[off:off+4])
				}
				mismatches++
			}
		}
	}
	tb.Fatalf("matrixtest.AssertGoldenPNG: %s pixel mismatch: %d/%d pixels differ; first diff at (%d,%d): got rgba(%d,%d,%d,%d), want rgba(%d,%d,%d,%d) (run with -update to refresh)",
		path, mismatches, fb.Width*fb.Height, firstX, firstY,
		gotPx[0], gotPx[1], gotPx[2], gotPx[3],
		wantPx[0], wantPx[1], wantPx[2], wantPx[3])
}

// AssertGolden compares the harness screen's plain text against the golden text file at path.
func (h *Harness) AssertGolden(path string) {
	h.tb.Helper()
	AssertGoldenText(h.tb, path, h.PlainText())
}

// AssertGoldenPNG composites the harness UI tree into a framebuffer at cell size
// cellW x cellH pixels and compares it against the golden PNG file at path.
func (h *Harness) AssertGoldenPNG(path string, cellW, cellH int) {
	h.tb.Helper()
	AssertGoldenPNG(h.tb, path, h.Root().RenderFramebuffer(cellW, cellH))
}

func framebufferToNRGBA(fb *matrix.Framebuffer) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, fb.Width, fb.Height))
	copy(img.Pix, fb.Pix[:fb.Width*fb.Height*4])
	return img
}

func writeGoldenFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func diffLines(want, got string) string {
	wantLines := strings.Split(want, "\n")
	gotLines := strings.Split(got, "\n")
	maxLines := max(len(wantLines), len(gotLines))

	var sb strings.Builder
	const maxShown = 40
	diffs, shown := 0, 0
	for i := range maxLines {
		var w, g string
		hasW, hasG := i < len(wantLines), i < len(gotLines)
		if hasW {
			w = wantLines[i]
		}
		if hasG {
			g = gotLines[i]
		}
		if hasW && hasG && w == g {
			continue
		}
		diffs++
		if shown < maxShown {
			if hasW {
				fmt.Fprintf(&sb, "-%4d: %s\n", i+1, w)
			}
			if hasG {
				fmt.Fprintf(&sb, "+%4d: %s\n", i+1, g)
			}
			shown++
		}
	}
	if diffs > maxShown {
		fmt.Fprintf(&sb, "... (%d more differing lines)\n", diffs-maxShown)
	}
	return sb.String()
}
