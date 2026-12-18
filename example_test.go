package matrix_test

import (
	"fmt"
	"strings"

	"github.com/nickheyer/matrix"
)

func ExampleRenderString() {
	ui := matrix.VStack(
		matrix.Heading("Status"),
		matrix.Text("All systems ready."),
	)
	out := matrix.RenderString(
		ui,
		matrix.WithWindowSize(24, 2),
		matrix.WithColorProfile(matrix.ProfilePlain),
	)
	fmt.Println(out)
	// Output:
	// Status
	// All systems ready.
}

func ExampleParseANSI() {
	spans := matrix.ParseANSI("\x1b[1;31merror\x1b[0m: timeout")
	for _, s := range spans {
		fmt.Printf("%q bold=%v\n", s.Text, s.Style.Attrs&matrix.AttrBold != 0)
	}
	// Output:
	// "error" bold=true
	// ": timeout" bold=false
}

func ExampleHighlight() {
	lines := matrix.Highlight("return 42", "go", matrix.DefaultDarkTheme())
	var texts []string
	for _, sp := range lines[0] {
		texts = append(texts, sp.Text)
	}
	fmt.Printf("tokens=%d text=%q\n", len(lines[0]), strings.Join(texts, ""))
	// Output:
	// tokens=3 text="return 42"
}

func ExampleColor_HexString() {
	c := matrix.Hex("#336699")
	fmt.Println(c.HexString())
	// Output:
	// #336699
}
