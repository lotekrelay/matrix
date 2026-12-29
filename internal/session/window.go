package session

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lotekrelay/matrix/internal/ansi"
	"github.com/lotekrelay/matrix/internal/chroma"
	"github.com/lotekrelay/matrix/internal/pack"
	"github.com/lotekrelay/matrix/style"
)

// Window describes terminal window properties managed by a [Session].
// Zero-valued fields leave or reset the corresponding terminal property.
type Window struct {
	Title  string
	FG, BG style.Color // Terminal default foreground and background colors; adaptive colors resolve using the dark variant.
	Status *Status
	Resume *Resume
}

// Status reports the program's current activity to the terminal via OSC 9;4 and OSC 7501.
type Status struct {
	ID       string  // Optional identifier when a program reports multiple statuses.
	State    string  // One of the Status* constants.
	Reason   string  // Wait reason when State is StatusBlocked: "permission", "question", or "auth".
	Message  string  // Brief status description.
	Progress float64 // Completion fraction in [0, 1] when State is StatusWorking; zero means indeterminate.
}

// Status states matching app.StatusState.
const (
	StatusIdle    = "idle"
	StatusWorking = "working"
	StatusBlocked = "blocked"
	StatusDone    = "done"
	StatusError   = "error"
)

// StatusShape constrains types whose struct layout matches app.Status.
type StatusShape[S, R ~string] interface {
	~struct {
		ID       string
		State    S
		Reason   R
		Message  string
		Progress float64
	}
}

// StatusOf converts a structurally compatible status struct pointer s to [*Status], or returns nil if s is nil.
func StatusOf[T StatusShape[S, R], S, R ~string](s *T) *Status {
	if s == nil {
		return nil
	}
	f := struct {
		ID       string
		State    S
		Reason   R
		Message  string
		Progress float64
	}(*s)
	return &Status{f.ID, string(f.State), string(f.Reason), f.Message, f.Progress}
}

// Resume describes how the terminal can restart the session via OSC 7577.
// Its struct layout matches app.Resume for direct pointer conversion.
type Resume struct {
	Command string   // Executable to run.
	Args    []string // Command arguments.
	Dir     string   // Working directory.
	Label   string   // Human-readable session label.
}

func (r *Resume) equal(o *Resume) bool {
	if r == nil || o == nil {
		return r == o
	}
	return r.Command == o.Command && r.Dir == o.Dir && r.Label == o.Label && slices.Equal(r.Args, o.Args)
}

// Reset sequences for window properties.
const (
	resetFG  = "\x1b]110\x07"
	resetBG  = "\x1b]111\x07"
	resetBar = "\x1b]9;4;0\x07"
)

// windowState holds the normalized, encoded representation of a [Window] last sent to the terminal.
type windowState struct {
	title    string
	fg, bg   string // Hex "#rrggbb" strings, or "".
	bar      string // Encoded OSC 9;4 progress bar sequence, or "".
	status   string // Encoded OSC 7501 status sequence, or "".
	statusID string
	resume   *Resume
}

func (w Window) state() windowState {
	s := windowState{title: ansi.Scrub(w.Title, ""), fg: hexOf(w.FG), bg: hexOf(w.BG)}
	if w.Status != nil && w.Status.State != "" {
		s.bar, s.status, s.statusID = w.Status.bar(), w.Status.sequence(), statusPath(w.Status.ID)
	}
	if w.Resume != nil && (w.Resume.Command != "" || len(w.Resume.Args) > 0) {
		resume := *w.Resume
		resume.Args = slices.Clone(resume.Args)
		s.resume = &resume
	}
	return s
}

// hexOf formats c as "#rrggbb", or returns "" for unset, default, or transparent colors.
func hexOf(c style.Color) string {
	kind := pack.KindOf(uint64(c))
	if c == style.NoColor || kind == pack.ColorDefault || kind == pack.ColorTransparent {
		return ""
	}
	n := chroma.NRGBA(uint64(c))
	return fmt.Sprintf("#%02x%02x%02x", n.R, n.G, n.B)
}

// change returns the escape sequences needed to transition window state from s to next.
func (s windowState) change(next windowState, token string) string {
	var sb strings.Builder
	if next.title != s.title {
		sb.WriteString("\x1b]2;" + next.title + "\x07")
	}
	replace := func(was, is, set, reset string) {
		switch {
		case is == was:
		case is != "":
			sb.WriteString(set)
		default:
			sb.WriteString(reset)
		}
	}
	replace(s.fg, next.fg, "\x1b]10;"+next.fg+"\x07", resetFG)
	replace(s.bg, next.bg, "\x1b]11;"+next.bg+"\x07", resetBG)
	replace(s.bar, next.bar, next.bar, resetBar)
	if s.status != "" && next.status != "" && s.statusID != next.statusID {
		sb.WriteString(clearStatus(s.statusID))
	}
	replace(s.status, next.status, next.status, clearStatus(s.statusID))
	if !next.resume.equal(s.resume) {
		if next.resume != nil {
			sb.WriteString(next.resume.sequence(token))
		} else {
			sb.WriteString(clearResume(token))
		}
	}
	return sb.String()
}

// percent returns the rounded completion percentage (0-100) and whether progress is determinate.
func (s *Status) percent() (int, bool) {
	if s.State != StatusWorking || !(s.Progress > 0) {
		return 0, false
	}
	return int(math.Round(min(s.Progress, 1) * 100)), true
}

// bar returns the OSC 9;4 progress bar sequence for s, or "" if none applies.
func (s *Status) bar() string {
	switch s.State {
	case StatusWorking:
		if percent, ok := s.percent(); ok {
			return "\x1b]9;4;1;" + strconv.Itoa(percent) + "\x07"
		}
		return "\x1b]9;4;3\x07"
	case StatusError:
		return "\x1b]9;4;2;100\x07"
	case StatusBlocked:
		return "\x1b]9;4;4;100\x07"
	}
	return ""
}

// maxStatusMessage caps the raw byte length of an OSC 7501 status message before base64 encoding.
const maxStatusMessage = 2048

// sequence encodes s as an OSC 7501 colon-separated key=value status sequence.
func (s *Status) sequence() string {
	var sb strings.Builder
	sb.WriteString("\x1b]7501;state=" + statusValue(s.State))
	if id := statusPath(s.ID); id != "" {
		sb.WriteString(":id=" + id)
	}
	if s.State == StatusBlocked && s.Reason != "" {
		sb.WriteString(":kind=" + statusValue(s.Reason))
	}
	if percent, ok := s.percent(); ok {
		sb.WriteString(":progress=" + strconv.Itoa(percent))
	}
	if msg := ansi.Scrub(s.Message, ""); msg != "" {
		if len(msg) > maxStatusMessage {
			cut := maxStatusMessage
			for !utf8.RuneStart(msg[cut]) {
				cut--
			}
			msg = msg[:cut]
		}
		sb.WriteString(":msg=" + base64Of(msg))
	}
	sb.WriteByte('\a')
	return sb.String()
}

// clearStatus returns the OSC 7501 sequence clearing the status identified by a normalized id.
func clearStatus(id string) string {
	if id != "" {
		id = ":id=" + id
	}
	return "\x1b]7501;state=clear" + id + "\x07"
}

// statusValue strips characters not allowed in OSC 7501 values.
func statusValue(s string) string {
	return strings.Map(func(r rune) rune {
		if isWordOr(r, "_.,+/=-") {
			return r
		}
		return -1
	}, s)
}

// statusPath normalizes id into an OSC 7501 path: at most 8 slash-separated
// segments of 1 to 32 allowed bytes each, capped at 128 bytes total.
func statusPath(id string) string {
	var path []string
	size := 0
	for segment := range strings.SplitSeq(id, "/") {
		segment = strings.Map(func(r rune) rune {
			if isWordOr(r, "_.+-") {
				return r
			}
			return '_'
		}, segment)
		segment = segment[:min(len(segment), 32)]
		if segment == "" || len(path) == 8 || size+len(segment)+1 > 128 {
			continue
		}
		path = append(path, segment)
		size += len(segment) + 1
	}
	return strings.Join(path, "/")
}

// isWordOr reports whether r is an ASCII alphanumeric character or appears in extra.
func isWordOr(r rune, extra string) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune(extra, r)
}

func base64Of(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

const (
	// tokenEnv names the environment variable carrying the terminal's OSC 7577
	// signing token. It must be stripped from child process environments.
	tokenEnv = "OSC7577_TOKEN"

	maxResume     = 2048 // Maximum payload bytes in an OSC 7577 sequence.
	maxResumeArgs = 64
)

// signed wraps fields in a MAC-authenticated OSC 7577 sequence, or returns "" if token is empty.
func signed(token, fields string) string {
	if token == "" {
		return ""
	}
	body := fmt.Sprintf("pid=%d:time=%d:%s", os.Getpid(), time.Now().Unix(), fields)
	mac := sha256.Sum256([]byte(body + ":" + token))
	return "\x1b]7577;" + body + ":mac=" + hex.EncodeToString(mac[:]) + "\x1b\\"
}

// sequence encodes r as a signed OSC 7577 resume sequence, returning a clear
// sequence if the argument count or payload exceeds protocol limits.
func (r *Resume) sequence(token string) string {
	argv := r.Args
	if r.Command != "" {
		argv = append([]string{r.Command}, r.Args...)
	}
	if len(argv) > maxResumeArgs {
		return clearResume(token)
	}
	encoded := make([]string, len(argv))
	for i, arg := range argv {
		encoded[i] = base64Of(arg)
	}
	fields := "argv=" + strings.Join(encoded, ",")
	if r.Dir != "" {
		fields += ":cwd=" + base64Of(r.Dir)
	}
	if label := ansi.Scrub(r.Label, ""); label != "" {
		fields += ":label=" + base64Of(label)
	}
	seq := signed(token, fields)
	if len(seq)-len("\x1b]7577;\x1b\\") > maxResume {
		return clearResume(token)
	}
	return seq
}

func clearResume(token string) string { return signed(token, "clear=1") }

// x11Shapes maps mouse shapes to the X11 cursor font names expected by xterm.
var x11Shapes = map[style.MouseShape]string{
	style.MouseShapeDefault:    "left_ptr",
	style.MouseShapePointer:    "hand2",
	style.MouseShapeText:       "xterm",
	style.MouseShapeCrosshair:  "crosshair",
	style.MouseShapeMove:       "fleur",
	style.MouseShapeGrab:       "hand1",
	style.MouseShapeGrabbing:   "hand1",
	style.MouseShapeResizeEW:   "sb_h_double_arrow",
	style.MouseShapeResizeNS:   "sb_v_double_arrow",
	style.MouseShapeNotAllowed: "X_cursor",
	style.MouseShapeWait:       "watch",
	style.MouseShapeProgress:   "watch",
	style.MouseShapeHelp:       "question_arrow",
}

// pointerSequence returns the OSC 22 sequence for setting the mouse cursor shape.
// [style.MouseShapeAuto] resets the cursor to the terminal default.
func pointerSequence(shape style.MouseShape, caps Caps) string {
	var name string
	if xtermVersion(strings.ToLower(caps.Name)) > 0 {
		if name = x11Shapes[shape]; name == "" {
			name = "xterm"
		}
	} else if shape != style.MouseShapeAuto {
		name = shape.String()
	}
	return "\x1b]22;" + name + "\x1b\\"
}
