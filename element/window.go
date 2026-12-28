package element

import "github.com/lotekrelay/matrix/style"

// ScreenMode selects the terminal screen buffer override in [WindowProps].
type ScreenMode uint8

// Terminal screen modes.
const (
	ScreenInherit ScreenMode = iota // Inherit enclosing window or root mode.
	ScreenAlt                       // Alternate full-screen buffer.
	ScreenInline                    // Inline rendering below the shell prompt.
)

// MouseMode selects the terminal pointer tracking level.
type MouseMode uint8

// Terminal mouse tracking modes.
const (
	MouseModeInherit MouseMode = iota // Inherit enclosing window or root mode.
	MouseModeNone                     // Disable mouse reporting.
	MouseModeCell                     // Report button press, release, drag, and wheel events.
	MouseModeAll                      // Report all pointer movement including hover.
)

// PasteMode selects bracketed paste behavior in [WindowProps].
type PasteMode uint8

// Bracketed paste modes.
const (
	PasteModeInherit   PasteMode = iota // Inherit enclosing window or root mode.
	PasteModeBracketed                  // Enable DEC mode 2004 bracketed paste.
	PasteModePlain                      // Disable DEC mode 2004 bracketed paste.
)

// ProgressBarState selects the OSC 9;4 native terminal progress bar state.
type ProgressBarState uint8

// Terminal progress bar states.
const (
	ProgressNone          ProgressBarState = iota // Clear the terminal progress bar.
	ProgressDefault                               // Normal determinate progress.
	ProgressError                                 // Error-state progress bar.
	ProgressIndeterminate                         // Busy indeterminate progress bar.
	ProgressWarning                               // Warning or paused progress bar.
)

// ProgressBar configures the terminal window's OSC 9;4 progress indicator.
type ProgressBar struct {
	State ProgressBarState // Indicator state.
	Value int              // Completion percentage in [0, 100].
}

// ProgramState identifies a live CLI status reported via OSC 7501.
type ProgramState string

// OSC 7501 program states.
const (
	StatusIdle    ProgramState = "idle"
	StatusWorking ProgramState = "working"
	StatusBlocked ProgramState = "blocked"
	StatusDone    ProgramState = "done"
	StatusError   ProgramState = "error"
	StatusClear   ProgramState = "clear"
)

// ProgramBlockKind classifies why a program is in [StatusBlocked].
type ProgramBlockKind string

// OSC 7501 block kinds.
const (
	BlockNone       ProgramBlockKind = ""
	BlockPermission ProgramBlockKind = "permission"
	BlockQuestion   ProgramBlockKind = "question"
	BlockAuth       ProgramBlockKind = "auth"
)

// ProgramStatus configures live program status reported to supporting terminals via OSC 7501.
type ProgramStatus struct {
	ID      string           // Optional identifier for concurrent status entries.
	State   ProgramState     // Current operational state.
	Kind    ProgramBlockKind // Wait reason when State is StatusBlocked.
	Message string           // Short status summary.
	Percent style.OptInt     // Optional completion percentage in [0, 100].
}

// ProgramResume describes session relaunch metadata sent via OSC 7577.
type ProgramResume struct {
	Command string   // Executable path or command name.
	Args    []string // Arguments passed to Command.
	Dir     string   // Working directory for the relaunched process.
	Label   string   // Human-readable session label.
}

// KeyboardEnhancements configures Kitty keyboard protocol enhancement flags.
type KeyboardEnhancements struct {
	Set                        bool // Must be true to override inherited flags.
	ReportEventTypes           bool // Report key repeats and releases.
	ReportAlternateKeys        bool // Report shifted and base-layout keys.
	ReportAllKeysAsEscapeCodes bool // Escape-encode all keys with alternates and text.
	ReportAssociatedText       bool // Include associated UTF-8 text on key events.
}

// WindowProps declares terminal session overrides hoisted while [Window] is mounted.
type WindowProps struct {
	Title      string               // Window or tab title override.
	HasTitle   bool                 // Apply Title even when empty to clear an inherited title.
	Screen     ScreenMode           // Screen buffer override.
	Mouse      MouseMode            // Mouse tracking override.
	Paste      PasteMode            // Bracketed paste override.
	TerminalFG style.Color          // Dynamic OSC 10 foreground color override.
	TerminalBG style.Color          // Dynamic OSC 11 background color override.
	Progress   *ProgressBar         // Native OSC 9;4 progress bar override.
	Status     *ProgramStatus       // OSC 7501 program status override.
	Resume     *ProgramResume       // OSC 7577 session resume metadata override.
	Keyboard   KeyboardEnhancements // Kitty keyboard enhancement flags override.
}

// Window hoists props to the host terminal while mounted and reverts them on unmount.
func Window(props WindowProps, children ...Node) *Element {
	panic("not implemented")
}
