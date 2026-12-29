// Package golden compares test output against saved golden files.
package golden

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"

	"github.com/lotekrelay/matrix/internal/sim"
)

// Text compares got against the golden file at path and fails tb if they differ.
// When UPDATE_GOLDEN is non-empty, Text overwrites path with got instead.
func Text(tb sim.TB, path string, got string) {
	tb.Helper()
	got = strings.ReplaceAll(got, "\r\n", "\n")
	data, done := load(tb, path, func() ([]byte, error) { return []byte(got), nil })
	if done {
		return
	}
	// Normalize CRLF line endings from cross-platform checkouts.
	if want := strings.ReplaceAll(string(data), "\r\n", "\n"); got != want {
		tb.Fatalf("utility: the text differs from %s (set UPDATE_GOLDEN=1 to accept it):\n%s", path, diffLines(got, want))
	}
}

// PNG compares got pixel-by-pixel against the PNG golden file at path and fails tb if they differ.
// On mismatch, it writes got next to path with a .actual.png suffix.
// When UPDATE_GOLDEN is non-empty, PNG overwrites path with got instead.
func PNG(tb sim.TB, path string, got image.Image) {
	tb.Helper()
	if got == nil || got.Bounds().Empty() {
		tb.Fatalf("utility: there is no image to compare with %s", path)
		return
	}
	pixels := toNRGBA(got)
	actual := strings.TrimSuffix(path, ".png") + ".actual.png"
	data, done := load(tb, path, func() ([]byte, error) { return encodePNG(pixels) })
	if done {
		_ = os.Remove(actual)
		return
	}
	decoded, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		tb.Fatalf("utility: reading %s: %v", path, err)
		return
	}
	diff := diffPixels(pixels, toNRGBA(decoded))
	if diff == "" {
		_ = os.Remove(actual)
		return
	}
	saved := "it is in " + actual
	if data, err = encodePNG(pixels); err == nil {
		err = os.WriteFile(actual, data, 0o644)
	}
	if err != nil {
		saved = "it could not be saved: " + err.Error()
	}
	tb.Fatalf("utility: the image differs from %s (%s; set UPDATE_GOLDEN=1 to accept it): %s", path, saved, diff)
}

// load reads the golden file at path, or writes it when UPDATE_GOLDEN is set.
// It returns done == true when the caller should stop (file updated or test failed).
func load(tb sim.TB, path string, encode func() ([]byte, error)) (data []byte, done bool) {
	tb.Helper()
	if os.Getenv("UPDATE_GOLDEN") == "" {
		data, err := os.ReadFile(path)
		if err != nil {
			tb.Fatalf("utility: reading the golden file: %v (set UPDATE_GOLDEN=1 to create it)", err)
			return nil, true
		}
		return data, false
	}
	data, err := encode()
	if err == nil {
		err = os.MkdirAll(filepath.Dir(path), 0o755)
	}
	if err == nil {
		err = os.WriteFile(path, data, 0o644)
	}
	if err != nil {
		tb.Fatalf("utility: updating the golden file %s: %v", path, err)
	}
	return nil, true
}

// maxDiffLines limits the number of differing lines reported by diffLines.
const maxDiffLines = 40

// diffLines formats a line-numbered diff between got and want, capped at maxDiffLines.
func diffLines(got, want string) string {
	gotLines, wantLines := strings.Split(got, "\n"), strings.Split(want, "\n")
	var sb strings.Builder
	diffs := 0
	for i := range max(len(gotLines), len(wantLines)) {
		hasGot, hasWant := i < len(gotLines), i < len(wantLines)
		if hasGot && hasWant && gotLines[i] == wantLines[i] {
			continue
		}
		if diffs++; diffs > maxDiffLines {
			continue
		}
		if hasWant {
			fmt.Fprintf(&sb, "-%4d: %s\n", i+1, wantLines[i])
		}
		if hasGot {
			fmt.Fprintf(&sb, "+%4d: %s\n", i+1, gotLines[i])
		}
	}
	if more := diffs - maxDiffLines; more > 0 {
		fmt.Fprintf(&sb, "and %d more lines\n", more)
	}
	return sb.String()
}

// diffPixels describes the first pixel or dimension mismatch between got and want, or returns "" if equal.
func diffPixels(got, want *image.NRGBA) string {
	if got.Rect != want.Rect {
		return fmt.Sprintf("it is %dx%d pixels large, want %dx%d",
			got.Rect.Max.X, got.Rect.Max.Y, want.Rect.Max.X, want.Rect.Max.Y)
	}
	count := 0
	var first string
	for y := range got.Rect.Max.Y {
		for x := range got.Rect.Max.X {
			g, w := got.NRGBAAt(x, y), want.NRGBAAt(x, y)
			if g == w {
				continue
			}
			if count == 0 {
				first = fmt.Sprintf("(%d,%d), which is %s, want %s", x, y, pixelString(g), pixelString(w))
			}
			count++
		}
	}
	if count == 0 {
		return ""
	}
	return fmt.Sprintf("%d of %d pixels differ, the first at %s", count, got.Rect.Max.X*got.Rect.Max.Y, first)
}

func pixelString(c color.NRGBA) string {
	return fmt.Sprintf("#%02x%02x%02x%02x", c.R, c.G, c.B, c.A)
}

// toNRGBA returns a copy of img normalized to origin (0, 0) in non-premultiplied NRGBA format.
func toNRGBA(img image.Image) *image.NRGBA {
	from := img.Bounds()
	out := image.NewNRGBA(image.Rectangle{Max: from.Size()})
	for y := range out.Rect.Max.Y {
		for x := range out.Rect.Max.X {
			out.SetNRGBA(x, y, color.NRGBAModel.Convert(img.At(from.Min.X+x, from.Min.Y+y)).(color.NRGBA))
		}
	}
	return out
}

func encodePNG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	err := png.Encode(&buf, img)
	return buf.Bytes(), err
}
