// Package utility provides test harnesses, virtual terminals, fake clocks, and golden helpers for testing Matrix apps.
//
// [Render] mounts a component tree without a real terminal for synchronous step-by-step testing, while [Run] executes a
// live program through an in-memory terminal byte stream. Both query elements by role, label, text, ID, or state:
//
//	h := utility.Render(t, login(), nil)
//	h.Click(h.Get(utility.Query{Role: "textbox", Label: "Name"}))
//	h.Type("ada")
//	h.Press("enter")
//	h.ExpectText("Welcome, ada")
//
// Lower-level test doubles include a controllable [Clock], an in-memory [Terminal], terminal output simulators ([VT]
// and [KittySim]), and an OS-backed [PTY].
package utility
