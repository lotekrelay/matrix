// Package utils provides headless testing utilities for Matrix terminal
// applications without requiring a physical TTY.
//
// Use [Render] to mount a [matrix.Node] into a synchronous [Harness] backed by
// an in-memory [Terminal] and deterministic virtual [Clock]. Use [Run] to drive
// a [Live] application on its real event loop with raw terminal byte input, or
// [NewStage] to pair a mounted root with the [VT] terminal emulator.
//
// [VT] interprets ANSI/CSI/SGR/OSC output, tracks screen damage via
// [VT.DamageRect], and records scrollback via [VT.Scrollback]. [KittySim]
// validates Kitty graphics protocol streams. [AssertGoldenText],
// [AssertGoldenPNG], and the corresponding [Harness] methods support golden
// snapshot testing updated via the UPDATE_GOLDEN=1 environment variable. [OpenPTY] provides a
// platform pseudo-terminal on Linux, macOS, and Windows for real TTY tests.
package utils
