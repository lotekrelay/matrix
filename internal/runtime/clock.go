package runtime

import (
	"sync"
	"time"
)

// systemClock implements [Clock] using the standard time package.
type systemClock struct{}

func (systemClock) Now() time.Time { return time.Now() }

func (systemClock) AfterFunc(d time.Duration, fn func()) (stop func()) {
	if fn == nil {
		return func() {}
	}
	t := time.AfterFunc(d, fn)
	return func() { t.Stop() }
}

func (systemClock) Every(d time.Duration, fn func()) (stop func()) {
	if fn == nil || d <= 0 {
		return func() {}
	}
	done := make(chan struct{})
	go func() {
		t := time.NewTicker(d)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				fn()
			case <-done:
				return
			}
		}
	}()
	return sync.OnceFunc(func() { close(done) })
}
