package app

import (
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/runtime"
	"github.com/lotekrelay/matrix/internal/session"
	"github.com/lotekrelay/matrix/style"
)

// WindowProps configures a [Window]. Unset fields inherit values from the
// enclosing [Window].
type WindowProps struct {
	Title string // Terminal window or tab title.
	Modes
	FG     style.Color // Terminal default foreground color.
	BG     style.Color // Terminal default background color.
	Status *Status     // Application status reported to the terminal.
	Resume *Resume     // Command metadata for restarting the session.
}

// Window applies terminal configuration while mounted anywhere in the component
// tree. When multiple Window elements are mounted, the most recently mounted
// one takes precedence. The outermost defaults come from [Options].
func Window(props WindowProps, children ...element.Node) *element.Element {
	return element.New[runtime.Window](nil, runtime.Window{
		Title: props.Title, Modes: session.ModesOf(props.Modes), FG: props.FG, BG: props.BG,
		Status: session.StatusOf(props.Status), Resume: (*session.Resume)(props.Resume),
	}, children...)
}

// Modes configures terminal screen, input, and feature modes.
type Modes struct {
	Screen   Screen    // Screen buffer mode.
	Mouse    MouseMode // Mouse tracking mode.
	Keyboard Keyboard  // Extended keyboard reporting flags.
	Without  Feature   // Terminal features to disable; all other supported features stay enabled.
}

// Screen selects which terminal screen buffer the application renders into.
type Screen uint8

// Screen buffer modes.
const (
	ScreenAuto   Screen = iota // Inherit from enclosing window; defaults to ScreenAlt at the root.
	ScreenAlt                  // Alternate screen buffer.
	ScreenInline               // Inline below the shell prompt, preserved in scrollback.
)

// MouseMode selects which mouse events the terminal reports.
type MouseMode uint8

// Mouse tracking modes.
const (
	MouseAuto    MouseMode = iota // Inherit from enclosing window; defaults to MouseAll (or MouseOff in ScreenInline).
	MouseOff                      // Disable mouse tracking so native terminal text selection works.
	MouseButtons                  // Report button presses, releases, wheel events, and drags.
	MouseAll                      // Report all button, wheel, drag, and pointer motion events.
)

// Keyboard is a bitmask of extended keyboard reporting options supported by the
// terminal.
type Keyboard uint8

// Extended keyboard reporting flags.
const (
	KeyboardPlain      Keyboard = 1 << iota // Disable extended key reporting, overriding enclosing windows.
	KeyboardReleases                        // Report key repeat and release events.
	KeyboardAlternates                      // Report shifted and base-layout characters.
	KeyboardText                            // Report associated text produced by key events.
	KeyboardAll                             // Enable extended reporting for text-producing keys as well.
)

// Feature is a bitmask of optional terminal features that can be disabled via
// [Modes.Without].
type Feature uint8

// Terminal features.
const (
	FeatureSignals        Feature = 1 << iota // OS signal handling (only takes effect in [Options]).
	FeatureSyncOutput                         // Synchronized frame output (DEC mode 2026).
	FeatureScrollRegions                      // Terminal scroll region optimization.
	FeatureBracketedPaste                     // Bracketed paste mode to distinguish pasted text from typing.
	FeatureFocusReporting                     // Terminal window focus and blur notifications.
)

// Status describes the application's current activity for terminal tabs, docks,
// or session lists.
type Status struct {
	ID       string      // Identifier distinguishing multiple statuses from one application.
	State    StatusState // Current activity state.
	Reason   BlockReason // Why the application is waiting when State is [StatusBlocked].
	Message  string      // Short status description.
	Progress float64     // Completion fraction in [0, 1] when State is [StatusWorking]; 0 means indeterminate.
}

// StatusState identifies the high-level activity state in a [Status].
type StatusState string

// Application status states.
const (
	StatusIdle    StatusState = "idle"
	StatusWorking StatusState = "working"
	StatusBlocked StatusState = "blocked"
	StatusDone    StatusState = "done"
	StatusError   StatusState = "error"
)

// BlockReason specifies the user action required when [Status.State] is
// [StatusBlocked].
type BlockReason string

// Reasons an application is blocked on user input.
const (
	BlockPermission BlockReason = "permission"
	BlockQuestion   BlockReason = "question"
	BlockAuth       BlockReason = "auth"
)

// Resume describes how the terminal can relaunch the application (for example,
// after a session restart).
type Resume struct {
	Command string   // Executable to launch.
	Args    []string // Command-line arguments.
	Dir     string   // Working directory.
	Label   string   // Human-readable session name.
}
