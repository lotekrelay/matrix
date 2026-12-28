package runtime

import (
	"bytes"
	"io"
	"os"
	"slices"
	"sync"

	"github.com/lotekrelay/matrix/internal/screen"
)

// consoles are the programs that run, the last one of which has the console.
var consoles struct {
	mu  sync.Mutex
	all []*Root
}

// Console returns the writer behind app.Console.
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

// enterConsole gives the console to r until leave is called, which writes what r has not printed.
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

// printed is something to print above the frame: lines of text, or a frame of its own.
type printed struct {
	text  string
	frame *screen.Frame
}

// log takes text for the console. A line is printed once all of it is there.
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

// printing reports whether something waits to be printed above the frame.
func (r *Root) printing() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.above) > 0
}

// printAbove hands all that is to be printed above the frame to the writer.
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

// unprinted takes the text that was written to the console and is still to be printed.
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
