package matrix_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	m "github.com/nickheyer/matrix"
	"github.com/nickheyer/matrix/matrixtest"
)

func TestUseStreamLatestBurstCloseAndReplace(t *testing.T) {
	var renders int
	read := m.Component(func(c *m.Ctx, ch <-chan int) m.Node {
		renders++
		return m.Textf("value=%d", m.UseStream(c, ch, -1))
	})
	h := matrixtest.Render(t, read(nil))
	h.ExpectText("value=-1")
	ch := make(chan int, 10000)
	h.ReRender(read(ch))
	start := renders
	for i := 1; i <= cap(ch); i++ {
		ch <- i
	}
	close(ch)
	// Hold the rendering loop while the subscriber drains this burst.
	waitForReceiver(t, ch, cap(ch))
	h.WaitFor(func() bool { return h.Contains("value=10000") }, time.Second)
	if renders-start > 2 {
		t.Fatalf("a single drained burst caused %d renders", renders-start)
	}

	h.ReRender(read(nil))
	h.ExpectText("value=10000")
	next := make(chan int, 1)
	h.ReRender(read(next))
	h.ExpectText("value=10000")
	next <- 77
	h.WaitFor(func() bool { return h.Contains("value=77") }, time.Second)
	h.ReRender(read(nil))
	h.ExpectText("value=77")
}

func TestUseStreamUnmountWithBlockedReader(t *testing.T) {
	waiting := make(chan int)
	read := m.View(func(c *m.Ctx) m.Node {
		m.UseStream(c, waiting, 0)
		return nil
	})
	h := matrixtest.Render(t, read())
	h.Unmount()
	select {
	case waiting <- 20:
		t.Fatal("latest-value reader still active after unmount")
	default:
	}
}

func TestStreamStaticRenderLargeSearchResolvesSynchronously(t *testing.T) {
	lines := make([]string, 5000)
	for i := range lines {
		lines[i] = fmt.Sprintf("line %d", i)
	}
	lines[4999] = "needle at end"
	out := m.RenderString(m.Stream(m.StreamProps{
		Lines:              lines,
		SoftWrap:           true,
		Searchable:         true,
		DefaultSearchQuery: "needle",
		Style:              m.NewStyle().W(40).H(6),
	}), m.WithWindowSize(40, 6), m.WithColorProfile(m.ProfilePlain))
	if strings.Contains(out, "searching") {
		t.Fatalf("expected static RenderString Stream search to finish synchronously, got:\n%s", out)
	}
	if !strings.Contains(out, "1/1") {
		t.Fatalf("expected match count 1/1 in static Stream output, got:\n%s", out)
	}
}

func waitForReceiver[T any](t *testing.T, ch <-chan T, count int) {
	t.Helper()
	until := time.Now().Add(3 * time.Second)
	for cap(ch)-len(ch) < count {
		if time.Now().After(until) {
			t.Fatalf("receiver did not consume %d values in time", count)
		}
		time.Sleep(time.Millisecond)
	}
}
