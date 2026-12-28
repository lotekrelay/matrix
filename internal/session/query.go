package session

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/lotekrelay/matrix/internal/input"
	"github.com/lotekrelay/matrix/style"
)

// asked is what a query asks for.
type asked uint8

const (
	askProbe asked = iota // What the terminal can do.
	askCursor
	askCursorColor
	askClipboard
	askSelection
)

// query is a question that the terminal was asked. The query for the device attributes always follows, which every
// terminal answers. Since they answer in order, its reply tells that there will be no other.
type query struct {
	about    asked
	at       time.Time
	reply    chan any      // Gets the answer.
	over     chan struct{} // Closed when the device attributes have come.
	isOver   bool
	answered bool
	left     time.Time // When whoever asked has stopped waiting, or zero.
}

const (
	// lateGrace is how long the position of the cursor may still come in after nobody waits for it.
	lateGrace = 200 * time.Millisecond
	// clipboardGrace is how long the clipboard may come in after the device attributes. A terminal gets it from the
	// system, and some go on meanwhile.
	clipboardGrace = 100 * time.Millisecond
	// forgetAfter is when a query that was not answered is dropped.
	forgetAfter = 10 * time.Second
)

// ask writes seq as a query.
func (s *Session) ask(about asked, seq string) (*query, error) {
	q := &query{about: about, at: time.Now(), reply: make(chan any, 1), over: make(chan struct{})}
	err := s.say(func(caps Caps) (string, error) {
		s.mu.Lock()
		defer s.mu.Unlock()
		select {
		case <-s.inputDone:
			return "", io.EOF
		default:
		}
		switch {
		case !s.raw:
			return "", ErrNotRunning
		case caps.NoInput:
			return "", ErrNoAnswer
		}
		s.queries = slices.DeleteFunc(s.queries, func(q *query) bool {
			return !q.left.IsZero() && q.at.Before(time.Now().Add(-forgetAfter))
		})
		s.queries = append(s.queries, q)
		return seq + queryAttributes, nil
	})
	if err != nil {
		s.leaveQuery(q, true)
		return nil, err
	}
	return q, nil
}

// leaveQuery says that nobody waits for q any more. With forget it does not count at all.
func (s *Session) leaveQuery(q *query, forget bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	q.left = time.Now()
	if forget || q.isOver {
		s.queries = slices.DeleteFunc(s.queries, func(other *query) bool { return other == q })
	}
}

// await waits for the answer to q. grace is how long that may come in after the device attributes. If it is negative,
// only ctx limits it.
func (s *Session) await(ctx context.Context, q *query, grace time.Duration) (any, error) {
	defer s.leaveQuery(q, false)
	over := q.over
	var late <-chan time.Time
	for {
		var err error
		select {
		case reply := <-q.reply:
			return reply, nil
		case <-over:
			over = nil
			if grace > 0 {
				late = time.After(grace)
			}
			if grace == 0 {
				err = ErrNoAnswer
			}
		case <-late:
			err = ErrNoAnswer
		case <-ctx.Done():
			err = ctx.Err()
		case <-s.inputDone:
			err = io.EOF
		case <-s.quit:
			err = ErrEnded
		}
		if err != nil {
			// The answer may have come at the same time.
			select {
			case reply := <-q.reply:
				return reply, nil
			default:
				return nil, err
			}
		}
	}
}

// answer gives msg to the query that it answers, if there is one.
func (s *Session) answer(msg any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch msg := msg.(type) {
	case input.CursorPosition:
		s.reply(msg, askCursor)
	case input.CursorColor:
		s.reply(msg, askCursorColor)
	case input.Clipboard:
		about, other := askClipboard, askSelection
		if msg.Primary {
			about, other = other, about
		}
		// Not every terminal says which one it is.
		if !s.reply(msg, about) {
			s.reply(msg, other)
		}
	}
}

// reply answers the oldest query about something, and reports whether there is one. The caller holds mu.
func (s *Session) reply(msg any, about asked) bool {
	i := slices.IndexFunc(s.queries, func(q *query) bool { return q.about == about && !q.answered })
	if i < 0 {
		return false
	}
	q := s.queries[i]
	q.answered = true
	q.reply <- msg
	if q.isOver {
		s.queries = slices.Delete(s.queries, i, i+1)
	}
	return true
}

// closeQuery takes the end of the answers to the oldest query. It reports whether there is something to adopt.
func (s *Session) closeQuery(attrs input.DeviceAttributes) (news bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.IndexFunc(s.queries, func(q *query) bool { return !q.isOver })
	if i < 0 {
		return false
	}
	q := s.queries[i]
	q.isOver = true
	close(q.over)
	if q.about == askProbe {
		s.prober.take(attrs)
		s.learned = true
		news = !s.probing
	}
	// One about the clipboard can still be answered, if the terminal asks the user first.
	if q.answered || q.about < askClipboard || !q.left.IsZero() {
		s.queries = slices.Delete(s.queries, i, i+1)
	}
	return news
}

// cursorQueries returns how many positions of the cursor can still come in.
func (s *Session) cursorQueries() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, q := range s.queries {
		if q.about == askCursor && !q.answered && (q.left.IsZero() || time.Since(q.left) < lateGrace) {
			n++
		}
	}
	return n
}

// drain waits for a moment for answers that are still to come. Nobody would read them later, and the shell would take
// them for something typed.
func (s *Session) drain() {
	s.mu.Lock()
	i := len(s.queries) - 1
	for i >= 0 && s.queries[i].isOver {
		i--
	}
	if i < 0 || !s.raw || s.lent || s.away || time.Since(s.queries[i].at) > drainAge {
		s.mu.Unlock()
		return
	}
	over := s.queries[i].over
	s.mu.Unlock()
	timeout := time.NewTimer(drainGrace)
	defer timeout.Stop()
	select {
	case <-over:
	case <-s.inputDone:
	case <-timeout.C:
	}
}

// CursorPosition asks the terminal which cell its cursor is in.
func (s *Session) CursorPosition(ctx context.Context) (style.Point, error) {
	q, err := s.ask(askCursor, queryCursor)
	if err != nil {
		return style.Point{}, err
	}
	reply, err := s.await(ctx, q, 0)
	if err != nil {
		return style.Point{}, err
	}
	return reply.(input.CursorPosition).Point, nil
}

// CursorColor asks the terminal which color its cursor has.
func (s *Session) CursorColor(ctx context.Context) (style.Color, error) {
	q, err := s.ask(askCursorColor, queryCursorColor)
	if err != nil {
		return style.NoColor, err
	}
	reply, err := s.await(ctx, q, 0)
	if err != nil {
		return style.NoColor, err
	}
	return reply.(input.CursorColor).Color, nil
}

// asksUser are names of terminals that ask the user before they let a program read the clipboard.
var asksUser = []string{"kitty", "ghostty", "iterm", "xterm.js"}

// ReadClipboard returns the text on the clipboard, or that selected last if primary is true. A clipboard that the
// terminal has by itself comes first, and then the terminal is asked with OSC 52. If it has none or does not answer,
// this returns what was written last, or else the error for no clipboard.
func (s *Session) ReadClipboard(ctx context.Context, primary bool) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if s.clipboard != nil && !primary {
		if text, err := s.clipboard.ReadClipboard(); err == nil {
			return text, nil
		}
	}
	caps := s.Caps()
	if !caps.OSC52 || caps.NoInput {
		return s.keptText(primary)
	}
	about, seq := askClipboard, "\x1b]52;c;?\x07"
	if primary {
		about, seq = askSelection, "\x1b]52;p;?\x07"
	}
	q, err := s.ask(about, seq)
	if err != nil {
		return "", err
	}
	grace := clipboardGrace
	if containsAny(strings.ToLower(caps.Name), asksUser) {
		grace = -1
	}
	reply, err := s.await(ctx, q, grace)
	if errors.Is(err, ErrNoAnswer) {
		return s.keptText(primary)
	}
	if err != nil {
		return "", err
	}
	return reply.(input.Clipboard).Text, nil
}

// WriteClipboard puts text on the clipboard, or makes it the text selected last if primary is true. If the terminal
// cannot do that, it returns an error, and only ReadClipboard gets the text.
func (s *Session) WriteClipboard(text string, primary bool) error {
	s.mu.Lock()
	s.kept[keptIndex(primary)] = &text
	s.mu.Unlock()
	if s.clipboard != nil && !primary && s.clipboard.WriteClipboard(text) == nil {
		return nil
	}
	if !s.Caps().OSC52 {
		return s.cfg.NoClipboard
	}
	target := "c"
	if primary {
		target = "p"
	}
	return s.say(func(Caps) (string, error) { return "\x1b]52;" + target + ";" + base64Of(text) + "\x07", nil })
}

// keptText returns what was written to the clipboard last.
func (s *Session) keptText(primary bool) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if text := s.kept[keptIndex(primary)]; text != nil {
		return *text, nil
	}
	return "", s.cfg.NoClipboard
}

func keptIndex(primary bool) int {
	if primary {
		return 1
	}
	return 0
}
