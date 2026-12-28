// Package utility tests programs that are made with Matrix.
//
// [Render] mounts a tree without a terminal and drives it step by step, and [Run] runs one the way a terminal does. Both
// find elements by what they are and what they are called, as a user does:
//
//	h := utility.Render(t, login(), nil)
//	h.Click(h.Get(utility.Query{Role: "textbox", Label: "Name"}))
//	h.Type("ada")
//	h.Press("enter")
//	h.ExpectText("Welcome, ada")
//
// Under them are a [Clock] that stands still, a [Terminal] in memory, a [VT] and a [KittySim] that show what a
// terminal makes of the output, and a real [PTY].
package utility
