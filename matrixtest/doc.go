// Package matrixtest provides headless testing helpers for Matrix terminal
// applications without requiring a physical TTY.
//
// Call [Render] to mount a [matrix.Node] into a synchronous [Harness] backed by
// an in-memory [Terminal] and a deterministic virtual [Clock]. Call [Run] to
// drive a [Live] application on its event loop with raw terminal input, or call
// [NewStage] to pair a mounted root with the [VT] terminal emulator.
//
// [VT] interprets ANSI, CSI, SGR, and OSC output, tracks screen damage with
// [VT.DamageRect], and records scrollback with [VT.Scrollback]. [KittySim]
// validates Kitty graphics protocol streams. [AssertGoldenText],
// [AssertGoldenPNG], and the matching [Harness] methods compare golden
// snapshots and refresh them when UPDATE_GOLDEN is non-empty. [OpenPTY] opens a
// platform pseudo-terminal on Linux, macOS, and Windows for TTY backend tests.
package matrixtest
