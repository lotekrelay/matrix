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

// asked identifies the kind of terminal query.
type asked uint8

const (
	askProbe asked = iota
	askCursor
	askCursorColor
	askClipboard
	askSelection
)

// query tracks an in-flight terminal query. Every query is followed by DA1
// (queryAttributes); because terminals respond in order, the DA1 reply marks
// the end of the response.
type query struct {
	about    asked
	at       time.Time
	reply    chan any      // Buffered (1); receives the parsed reply.
	over     chan struct{} // Closed when the trailing DA1 sentinel arrives.
	isOver   bool
	answered bool
	left     time.Time // Non-zero once the caller stops waiting.
}

const (
	// lateGrace is how long abandoned cursor-position queries remain active to consume late replies.
	lateGrace = 200 * time.Millisecond
	// clipboardGrace is how long to wait for an OSC 52 reply after DA1, since some
	// terminals fetch the system clipboard asynchronously while answering DA1.
	clipboardGrace = 100 * time.Millisecond
	// forgetAfter is the maximum age of an abandoned query before it is pruned.
	forgetAfter = 10 * time.Second
)

// ask enqueues a query and writes seq followed by DA1 to the terminal.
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

// leaveQuery marks q as abandoned by its caller, removing it immediately if forget is true or DA1 already arrived.
func (s *Session) leaveQuery(q *query, forget bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	q.left = time.Now()
	if forget || q.isOver {
		s.queries = slices.DeleteFunc(s.queries, func(other *query) bool { return other == q })
	}
}

// await waits for a reply to q. grace bounds how long to wait after DA1 arrives;
// a negative grace waits until ctx is canceled or a reply arrives.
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
			// Prefer a reply that arrived concurrently with the timeout or cancellation.
			select {
			case reply := <-q.reply:
				return reply, nil
			default:
				return nil, err
			}
		}
	}
}

// answer routes a parsed query reply to the matching pending query.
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
		// Some terminals omit or normalize the selection target in OSC 52 replies.
		if !s.reply(msg, about) {
			s.reply(msg, other)
		}
	}
}

// reply delivers msg to the oldest unanswered query of kind about. The caller must hold mu.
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

// closeQuery completes the oldest open query on a DA1 reply and reports whether new capabilities are ready to adopt.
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
	// Keep clipboard queries open past DA1 while waiting for user confirmation.
	if q.answered || q.about < askClipboard || !q.left.IsZero() {
		s.queries = slices.Delete(s.queries, i, i+1)
	}
	return news
}

// cursorQueries returns the number of pending or recently abandoned cursor-position queries.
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

// drain waits briefly for recent in-flight queries to finish so unread replies
// do not leak into the shell as typed input.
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

// CursorPosition queries the terminal for the current cursor cell.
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

// CursorColor queries the terminal for the current cursor color.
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

// asksUser lists terminals that prompt the user before answering OSC 52 clipboard reads.
var asksUser = []string{"kitty", "ghostty", "iterm", "xterm.js"}

// ReadClipboard reads the system clipboard, or the primary selection when primary
// is true. It tries direct terminal clipboard access first (for non-primary reads),
// then queries via OSC 52. If unsupported or unanswered, it returns the last text
// written via [Session.WriteClipboard], or the configured NoClipboard error.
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

// WriteClipboard writes text to the system clipboard, or to the primary selection
// when primary is true. It always caches text locally for [Session.ReadClipboard],
// even when the terminal lacks clipboard support and an error is returned.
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

// keptText returns the last locally cached clipboard text, or the configured NoClipboard error.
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
