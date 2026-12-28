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

// Window is what a program sets about the window of the terminal. A field at its zero value leaves it as it is without
// the program.
type Window struct {
	Title  string
	FG, BG style.Color // The terminal's own colors. One that depends on the scheme is taken for the dark one.
	Status *Status
	Resume *Resume
}

// Status is what the program is doing.
type Status struct {
	ID       string  // Identity, for a program that has several.
	State    string  // One of the states below.
	Reason   string  // What it waits for, if it is StatusBlocked: "permission", "question" or "auth".
	Message  string  // What it is doing in a few words.
	Progress float64 // Share that is done, from 0 to 1, if it is StatusWorking. Zero is not known.
}

// States of a program. The values are those of app.StatusState.
const (
	StatusIdle    = "idle"
	StatusWorking = "working"
	StatusBlocked = "blocked"
	StatusDone    = "done"
	StatusError   = "error"
)

// StatusShape is a struct laid out as app.Status is.
type StatusShape[S, R ~string] interface {
	~struct {
		ID       string
		State    S
		Reason   R
		Message  string
		Progress float64
	}
}

// StatusOf returns a copy of s as a Status, or nil if s is nil.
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

// Resume is how the terminal can start the program again. It has the fields of app.Resume, so that a pointer to one
// converts.
type Resume struct {
	Command string   // Program to run.
	Args    []string // Arguments for it.
	Dir     string   // Directory to run it in.
	Label   string   // Name of the session.
}

func (r *Resume) equal(o *Resume) bool {
	if r == nil || o == nil {
		return r == o
	}
	return r.Command == o.Command && r.Dir == o.Dir && r.Label == o.Label && slices.Equal(r.Args, o.Args)
}

// Sequences that take back what a window has set.
const (
	resetFG  = "\x1b]110\x07"
	resetBG  = "\x1b]111\x07"
	resetBar = "\x1b]9;4;0\x07"
)

// windowState is a Window as the terminal is told about it.
type windowState struct {
	title    string
	fg, bg   string // As hexadecimal numbers, or "".
	bar      string // Sequence for the progress bar, or "".
	status   string // Sequence for the status, or "".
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

// hexOf returns c for a sequence, or "" if it is no color of its own.
func hexOf(c style.Color) string {
	kind := pack.KindOf(uint64(c))
	if c == style.NoColor || kind == pack.ColorDefault || kind == pack.ColorTransparent {
		return ""
	}
	n := chroma.NRGBA(uint64(c))
	return fmt.Sprintf("#%02x%02x%02x", n.R, n.G, n.B)
}

// change returns what turns the window from what it is in s to next. token signs what has to be signed.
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

// percent returns how much is done, and whether that is known.
func (s *Status) percent() (int, bool) {
	if s.State != StatusWorking || !(s.Progress > 0) {
		return 0, false
	}
	return int(math.Round(min(s.Progress, 1) * 100)), true
}

// bar returns the sequence for a progress bar, OSC 9;4, or "" if there is none to show.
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

// maxStatusMessage is how many bytes the message of a status may have.
const maxStatusMessage = 2048

// sequence returns the sequence of the program status protocol, OSC 7501: pairs of keys and values with colons between
// them.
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

// clearStatus returns the sequence that takes back the status with an ID in the form of statusPath.
func clearStatus(id string) string {
	if id != "" {
		id = ":id=" + id
	}
	return "\x1b]7501;state=clear" + id + "\x07"
}

// statusValue returns s with only the characters that the protocol allows in a value.
func statusValue(s string) string {
	return strings.Map(func(r rune) rune {
		if isWordOr(r, "_.,+/=-") {
			return r
		}
		return -1
	}, s)
}

// statusPath returns id as the protocol has it: at most 8 segments with a slash between them, each of 1 to 32
// characters, and 128 bytes in all.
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

// isWordOr reports whether r is an ASCII letter or digit, or one of extra.
func isWordOr(r rune, extra string) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune(extra, r)
}

func base64Of(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

const (
	// tokenEnv is the variable with which a terminal gives a program the right to say how it is started again.
	// Programs that are run by it must not get it.
	tokenEnv = "OSC7577_TOKEN"

	maxResume     = 2048 // Bytes in the sequence.
	maxResumeArgs = 64
)

// signed returns the sequence OSC 7577 with fields about this process, or "" without a token to sign it with.
func signed(token, fields string) string {
	if token == "" {
		return ""
	}
	body := fmt.Sprintf("pid=%d:time=%d:%s", os.Getpid(), time.Now().Unix(), fields)
	mac := sha256.Sum256([]byte(body + ":" + token))
	return "\x1b]7577;" + body + ":mac=" + hex.EncodeToString(mac[:]) + "\x1b\\"
}

// sequence returns the sequence that tells how to start the program again. If that is too long to be sent, it takes
// back what was told before.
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

// x11Shapes are the names of the shapes of the pointer in the cursor font of X11, which is what xterm takes.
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

// pointerSequence returns the sequence that gives the mouse pointer a shape, OSC 22. MouseShapeAuto is the terminal's
// own.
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
