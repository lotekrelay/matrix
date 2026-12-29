package runtime

import (
	"bytes"
	"io"
	"os"
	"slices"
	"sync"

	"github.com/lotekrelay/matrix/internal/screen"
)

// consoles tracks active roots; the most recently started root receives console writes.
var consoles struct {
	mu  sync.Mutex
	all []*Root
}

// Console returns the [io.Writer] backing app.Console. Writes route to the
// most recently started [Root], or to os.Stderr when no root is running.
func Console() io.Writer { return console{} }

type console struct{}

func (console) Write(p []byte) (int, error) {
	consoles.mu.Lock()
	defer consoles.mu.Unlock()
	if n := len(consoles.all); n > 0 {
		consoles.all[n-1].log(p)
		return len(p), nil
	}
	return os.Stderr.Write(p)
}

// enterConsole registers r as the active console sink and returns a cleanup
// function that unregisters r and flushes any buffered console output to os.Stderr.
func enterConsole(r *Root) (leave func()) {
	consoles.mu.Lock()
	defer consoles.mu.Unlock()
	consoles.all = append(consoles.all, r)
	return func() {
		consoles.mu.Lock()
		defer consoles.mu.Unlock()
		consoles.all = slices.DeleteFunc(consoles.all, func(o *Root) bool { return o == r })
		if rest := r.unprinted(); len(rest) > 0 {
			_, _ = os.Stderr.Write(rest)
		}
	}
}

// printed holds an item queued to print above an inline frame, either raw text
// lines or a pre-rendered frame.
type printed struct {
	text  string
	frame *screen.Frame
}

// log buffers console bytes for r and queues complete newline-terminated lines
// for printing above the frame.
func (r *Root) log(p []byte) {
	r.mu.Lock()
	r.partial = append(r.partial, p...)
	end := bytes.LastIndexByte(r.partial, '\n')
	if end >= 0 {
		r.above = append(r.above, printed{text: string(r.partial[:end])})
		r.partial = append(r.partial[:0], r.partial[end+1:]...)
	}
	r.mu.Unlock()
	if end >= 0 {
		notify(r.wake)
	}
}

// printing reports whether any output is queued to print above the frame.
func (r *Root) printing() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.above) > 0
}

// printAbove flushes all queued above-frame text and frames to the screen writer.
func (r *Root) printAbove() {
	r.mu.Lock()
	above := r.above
	r.above = nil
	r.mu.Unlock()
	for _, p := range above {
		if p.frame != nil {
			r.writer.PrintFrame(p.frame)
		} else {
			r.writer.Print(p.text)
		}
	}
}

// unprinted drains and returns any buffered console text that has not yet been
// printed to the terminal.
func (r *Root) unprinted() (rest []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, p := range r.above {
		if p.frame == nil {
			rest = append(append(rest, p.text...), '\n')
		}
	}
	if len(r.partial) > 0 {
		rest = append(append(rest, r.partial...), '\n')
	}
	r.above, r.partial = nil, nil
	return rest
}
