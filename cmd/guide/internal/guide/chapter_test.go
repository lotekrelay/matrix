package guide

import (
	"testing"
	"testing/fstest"
)

func TestReadSourceExtraction(t *testing.T) {
	src := `package demo

import "fmt"

// Helper is used by Alpha.
type Helper struct {
	Ratio int
}

func (h Helper) Label() string { return fmt.Sprint(h.Ratio) }

// Alpha uses Helper.
func Alpha() string {
	h := Helper{Ratio: 1}
	return h.Label()
}

// Ratio is a sibling example whose name collides with Helper's field name.
func Ratio() int { return 42 }
`
	fsys := fstest.MapFS{"demo.go": &fstest.MapFile{Data: []byte(src)}}

	_, alpha, err := readSource(fsys, "demo.go", []string{"Alpha"}, map[string]bool{"Ratio": true})
	if err != nil {
		t.Fatalf("readSource Alpha: %v", err)
	}
	wantAlpha := `// Helper is used by Alpha.
type Helper struct {
	Ratio int
}

func (h Helper) Label() string { return fmt.Sprint(h.Ratio) }

// Alpha uses Helper.
func Alpha() string {
	h := Helper{Ratio: 1}
	return h.Label()
}`
	if alpha != wantAlpha {
		t.Fatalf("Alpha mismatch:\ngot:\n%s\n\nwant:\n%s", alpha, wantAlpha)
	}

	_, ratio, err := readSource(fsys, "demo.go", []string{"Ratio"}, map[string]bool{"Alpha": true})
	if err != nil {
		t.Fatalf("readSource Ratio: %v", err)
	}
	wantRatio := `// Ratio is a sibling example whose name collides with Helper's field name.
func Ratio() int { return 42 }`
	if ratio != wantRatio {
		t.Fatalf("Ratio mismatch:\ngot:\n%s\n\nwant:\n%s", ratio, wantRatio)
	}

	if _, _, err := readSource(fsys, "demo.go", []string{"Missing"}, nil); err == nil {
		t.Fatal("expected error for missing symbol")
	}
}
