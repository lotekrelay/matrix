package app

import (
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/runtime"
	"github.com/lotekrelay/matrix/internal/session"
	"github.com/lotekrelay/matrix/style"
)

// WindowProps are the props of a [Window]. What is not set stays as the window around it has it.
type WindowProps struct {
	Title string // Title of the terminal window or tab.
	Modes
	FG     style.Color // Color of the terminal's own foreground.
	BG     style.Color // Color of the terminal's own background.
	Status *Status     // What the program is doing.
	Resume *Resume     // How the terminal can start the program again.
}

// Window configures the terminal from anywhere in the tree, for as long as it is mounted. Of several, the one mounted
// last wins. The outermost one is part of the [Options] of the root.
func Window(props WindowProps, children ...element.Node) *element.Element {
	return element.New[runtime.Window](nil, runtime.Window{
		Title: props.Title, Modes: session.ModesOf(props.Modes), FG: props.FG, BG: props.BG,
		Status: session.StatusOf(props.Status), Resume: (*session.Resume)(props.Resume),
	}, children...)
}

// Modes are how the terminal works for a program.
type Modes struct {
	Screen   Screen    // Where the program is drawn.
	Mouse    MouseMode // What the terminal reports of the mouse.
	Keyboard Keyboard  // What the terminal reports of keys, other than that they are pressed.
	Without  Feature   // Features not to use. All others are used where the terminal has them.
}

// Screen is where a program is drawn.
type Screen uint8

// Screens.
const (
	ScreenAuto   Screen = iota // Not set. At the root it is ScreenAlt.
	ScreenAlt                  // On a screen of its own.
	ScreenInline               // Below the shell prompt, as part of the scrollback.
)

// MouseMode is what the terminal reports of the mouse.
type MouseMode uint8

// Mouse modes.
const (
	MouseAuto    MouseMode = iota // Not set. At the root it is MouseAll, or MouseOff on ScreenInline.
	MouseOff                      // Nothing, so that the user can select text as in any other program.
	MouseButtons                  // Buttons, the wheel, and moves while a button is held.
	MouseAll                      // All moves as well.
)

// Keyboard is a set of things that the terminal reports of keys, if it can.
type Keyboard uint8

// Things to report of keys.
const (
	KeyboardPlain      Keyboard = 1 << iota // Nothing, whatever the window around it asks for.
	KeyboardReleases                        // That they repeat and are released.
	KeyboardAlternates                      // Their characters with Shift and in the standard layout.
	KeyboardText                            // The text that they enter.
	KeyboardAll                             // All of that for the keys that enter text as well.
)

// Feature is a set of terminal features.
type Feature uint8

// Terminal features.
const (
	FeatureSignals        Feature = 1 << iota // Handling the signals of the process. This counts only in Options.
	FeatureSyncOutput                         // Showing a frame only when all of it is there.
	FeatureScrollRegions                      // Letting the terminal move what it shows already.
	FeatureBracketedPaste                     // Telling pasted text from typed text.
	FeatureFocusReporting                     // Reporting whether the window has the focus.
)

// Status is what the program is doing, for the terminal to show on a tab, in the dock or in a list of sessions.
type Status struct {
	ID       string      // Identity, for a program that has several.
	State    StatusState // What the program is doing.
	Reason   BlockReason // What it waits for, if it is StatusBlocked.
	Message  string      // What it is doing in a few words.
	Progress float64     // Share that is done, from 0 to 1, if it is StatusWorking. Zero is not known.
}

// StatusState is what a program is doing.
type StatusState string

// States of a program.
const (
	StatusIdle    StatusState = "idle"
	StatusWorking StatusState = "working"
	StatusBlocked StatusState = "blocked"
	StatusDone    StatusState = "done"
	StatusError   StatusState = "error"
)

// BlockReason is what a program that is blocked needs from the user.
type BlockReason string

// Reasons to be blocked.
const (
	BlockPermission BlockReason = "permission"
	BlockQuestion   BlockReason = "question"
	BlockAuth       BlockReason = "auth"
)

// Resume is how the terminal can start the program again, such as after a restart.
type Resume struct {
	Command string   // Program to run.
	Args    []string // Arguments for it.
	Dir     string   // Directory to run it in.
	Label   string   // Name of the session.
}
