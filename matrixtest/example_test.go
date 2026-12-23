package matrixtest_test

import (
	"fmt"
	"time"

	"github.com/lotekrelay/matrix"
	"github.com/lotekrelay/matrix/matrixtest"
)

func ExampleNewVT() {
	vt := matrixtest.NewVT(16, 2)
	vt.Feed("\x1b[1mHello\x1b[0m\r\nMatrix")
	fmt.Println(vt.RowText(0))
	fmt.Println(vt.RowText(1))
	// Output:
	// Hello
	// Matrix
}

func ExampleClock_Advance() {
	clk := matrixtest.NewClock(matrixtest.DefaultEpoch)
	fired := false
	clk.AfterFunc(250*time.Millisecond, func() { fired = true })

	clk.Advance(100 * time.Millisecond)
	fmt.Println("at 100ms:", fired)

	clk.Advance(150 * time.Millisecond)
	fmt.Println("at 250ms:", fired)
	// Output:
	// at 100ms: false
	// at 250ms: true
}

func ExampleNewTerminal() {
	term := matrixtest.NewTerminal(80, 24)
	w, h, _ := term.Size()
	fmt.Printf("%dx%d truecolor=%v\n", w, h, term.Capabilities().ColorProfile == matrix.ProfileTrueColor)
	// Output:
	// 80x24 truecolor=true
}
