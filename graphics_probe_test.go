package matrix_test

import (
	"regexp"
	"strings"
	"testing"

	m "github.com/nickheyer/matrix"
	"github.com/nickheyer/matrix/matrixtest"
)

func TestGraphicsProbeRejectedControlAndUnderlayRecovery(t *testing.T) {
	term := matrixtest.NewTerminal(20, 8)
	caps := m.DetectCapabilitiesEnv([]string{"TERM=xterm-kitty", "KITTY_WINDOW_ID=1"})
	term.SetCapabilities(caps)
	uploadID := regexp.MustCompile("\x1b_Ga=t,[^;]*?,i=([0-9]+)")
	term.Respond(func(written []byte) []byte {
		id := uploadID.FindSubmatch(written)
		if id != nil {
			return []byte("\x1b_Gi=" + string(id[1]) + ";EINVAL:rejected\x1b\\")
		}
		return nil
	})
	live := matrixtest.Run(t, m.Card(m.CardProps{
		Title: "Deck",
		Style: m.NewStyle().W(20).H(8),
	},
		m.Progress(m.ProgressProps{Value: .5, Style: m.NewStyle().W(12).H(1)}),
	), matrixtest.WithTerminal(term))
	live.WaitText("Deck")
	live.WaitText("━━━━━━━━━━━━")
}

func TestKittyNameDoesNotEnableUnicodeMode(t *testing.T) {
	caps := m.DetectCapabilitiesEnv([]string{"TERM=xterm-kitty", "KITTY_WINDOW_ID=7"})
	if caps.UnicodeCore {
		t.Fatal("inferred DEC mode 2027 from Kitty terminal name")
	}
	term := matrixtest.NewTerminal(20, 4)
	term.SetCapabilities(caps)
	term.Respond(func(written []byte) []byte {
		if strings.Contains(string(written), "\x1b[c") {
			return []byte("\x1b[?2027;2$y\x1b[?1;2c")
		}
		return nil
	})
	live := matrixtest.Run(t, m.Text("ready"), matrixtest.WithTerminal(term), matrixtest.WithProbe())
	live.WaitText("ready")
	if !live.Root().Capabilities().UnicodeCore {
		t.Fatal("probed DEC mode 2027 support was ignored")
	}
}
