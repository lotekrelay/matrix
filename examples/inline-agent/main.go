// Inline Agent demonstrates an inline coding CLI built in a single file using
// Matrix's WithInline() mode: native terminal scrollback via PrintAbove,
// contextual '/' slash-command picker, colorized unified diff approval card
// with OSC 7501 BlockPermission + OSC 9;4 tab progress, morphic pill actions,
// prompt history, and UseBeforeQuit abort protection.
package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	m "github.com/nickheyer/matrix"
)

type agentPhase uint8

const (
	phaseIdle agentPhase = iota
	phasePlanning
	phaseApproval
	phaseTesting
)

type slashDef struct {
	Cmd   string
	Desc  string
	Topic string
}

var slashCommands = []slashDef{
	{Cmd: "/fix", Desc: "Optimize diff encoder allocation hot path", Topic: "Optimize diff encoder allocations"},
	{Cmd: "/review", Desc: "Audit staged changes for layout regressions", Topic: "Review staged layout & paint diffs"},
	{Cmd: "/bench", Desc: "Profile 60fps Kitty & cell diff throughput", Topic: "Benchmark Kitty & cell diff loop"},
	{Cmd: "/theme", Desc: "Toggle light / dark theme", Topic: ""},
	{Cmd: "/help", Desc: "Print inline commands to scrollback", Topic: ""},
}

type diffLine struct {
	Kind byte // ' ', '+', '-', '@'
	Text string
}

var proposedDiff = []diffLine{
	{Kind: '@', Text: "@@ diff.go:142,8 +142,10 @@ func (d *Differ) encodeRow(y int)"},
	{Kind: ' ', Text: "  for x := 0; x < w; x++ {"},
	{Kind: '-', Text: "-     buf = append(buf, formatSGR(cur.FG, cur.BG)...)"},
	{Kind: '+', Text: "+     if cur.FG != penFG || cur.BG != penBG {"},
	{Kind: '+', Text: "+         buf = appendSGRFast(buf, cur.FG, cur.BG)"},
	{Kind: '+', Text: "+         penFG, penBG = cur.FG, cur.BG"},
	{Kind: '+', Text: "+     }"},
	{Kind: ' ', Text: "  }"},
}

var inlineAgent = m.View(func(c *m.Ctx) m.Node {
	app := m.UseApp(c)
	tc := m.UseThemeControls(c)
	th := tc.Theme

	prompt, setPrompt := m.UseState(c, "")
	phase, setPhase := m.UseState(c, phaseIdle)
	stepIdx, setStepIdx := m.UseState(c, 0)
	topic, setTopic := m.UseState(c, "")
	confirmExit, setConfirmExit := m.UseState(c, false)
	turns, setTurns := m.UseState(c, 0)
	tokens, setTokens := m.UseState(c, 0)
	history, setHistory := m.UseState(c, []string{"/fix", "/review", "Profile 50k virtual table scroll"})
	histPos, setHistPos := m.UseState(c, -1)
	slashIdx, setSlashIdx := m.UseState(c, 0)

	planSteps := []string{
		"Scanning workspace & git index (18 files)…",
		"Tracing hot loop in diff.go and paint_damage.go…",
		"Drafted zero-alloc SGR state cache patch (+4/-1 lines).",
	}
	testSteps := []string{
		"Applying patch to diff.go…",
		"Running go test -race -count=1 ./...",
		"PASS: 142 tests green · BenchmarkDiffCell 1.14 µs/op (0 allocs/op).",
	}

	m.UseBeforeQuit(c, func() bool {
		if phase != phaseIdle && !confirmExit {
			setConfirmExit(true)
			return false
		}
		return true
	})

	finishTurn := func(summary string) {
		app.PrintfAbove("  ✓ %s", summary)
		app.PrintAbove("")
		setPhase(phaseIdle)
		setConfirmExit(false)
		setTurns(turns + 1)
	}

	approvePatch := func() {
		if phase != phaseApproval {
			return
		}
		app.PrintAbove("  ✓ Approved patch — applying & verifying…")
		setStepIdx(0)
		setPhase(phaseTesting)
		setConfirmExit(false)
	}

	rejectPatch := func() {
		if phase != phaseApproval {
			return
		}
		app.PrintAbove("  ✕ Rejected patch — workspace untouched.")
		app.PrintAbove("")
		setPhase(phaseIdle)
		setConfirmExit(false)
	}

	var tick time.Duration
	if phase == phasePlanning || phase == phaseTesting {
		tick = 320 * time.Millisecond
	}
	m.UseInterval(c, tick, func() {
		setTokens(tokens + 148)
		switch phase {
		case phasePlanning:
			if stepIdx < len(planSteps) {
				app.PrintfAbove("  • %s", planSteps[stepIdx])
				setStepIdx(stepIdx + 1)
				return
			}
			setPhase(phaseApproval)
		case phaseTesting:
			if stepIdx < len(testSteps) {
				app.PrintfAbove("  • %s", testSteps[stepIdx])
				setStepIdx(stepIdx + 1)
				return
			}
			finishTurn(fmt.Sprintf("Completed %q", topic))
		}
	})

	startRun := func(q string) {
		app.PrintfAbove("❯ %s", q)
		setPrompt("")
		setHistPos(-1)
		setHistory(append([]string{q}, history...))
		setTopic(q)
		setStepIdx(0)
		setConfirmExit(false)
		setPhase(phasePlanning)
	}

	submit := func(raw string) {
		q := strings.TrimSpace(raw)
		if q == "" || phase != phaseIdle {
			return
		}
		switch q {
		case "/theme":
			tc.ToggleMode()
			setPrompt("")
			app.PrintfAbove("  Switched theme to %s", tc.Mode.Toggle())
			return
		case "/help":
			setPrompt("")
			app.PrintAbove("  Slash commands: /fix  /review  /bench  /theme  /help")
			return
		}
		for _, sc := range slashCommands {
			if q == sc.Cmd && sc.Topic != "" {
				startRun(sc.Topic)
				return
			}
		}
		startRun(q)
	}

	var slashMatches []slashDef
	if phase == phaseIdle && strings.HasPrefix(prompt, "/") {
		q := strings.ToLower(prompt)
		for _, sc := range slashCommands {
			if strings.HasPrefix(sc.Cmd, q) {
				slashMatches = append(slashMatches, sc)
			}
		}
	}
	if slashIdx >= len(slashMatches) {
		slashIdx = max(0, len(slashMatches)-1)
	}

	m.UseKey(c, func(ev *m.KeyEvent) {
		if phase == phaseApproval {
			switch {
			case ev.Matches("y"), ev.Key == m.KeyEnter:
				ev.PreventDefault()
				approvePatch()
			case ev.Matches("n"):
				ev.PreventDefault()
				rejectPatch()
			}
			return
		}
		if len(slashMatches) > 0 {
			switch ev.Key {
			case m.KeyEscape:
				ev.StopPropagation()
				ev.PreventDefault()
				setPrompt("")
				setSlashIdx(0)
				return
			case m.KeyUp:
				ev.StopPropagation()
				ev.PreventDefault()
				setSlashIdx((slashIdx - 1 + len(slashMatches)) % len(slashMatches))
				return
			case m.KeyDown:
				ev.StopPropagation()
				ev.PreventDefault()
				setSlashIdx((slashIdx + 1) % len(slashMatches))
				return
			case m.KeyTab:
				ev.StopPropagation()
				ev.PreventDefault()
				setPrompt(slashMatches[slashIdx].Cmd)
				return
			}
		}
		if ev.Key == m.KeyEscape {
			ev.PreventDefault()
			app.Quit()
			return
		}
		if phase == phaseIdle && (prompt == "" || histPos >= 0) {
			if ev.Key == m.KeyUp && len(history) > 0 {
				next := min(len(history)-1, histPos+1)
				setHistPos(next)
				setPrompt(history[next])
			} else if ev.Key == m.KeyDown && histPos >= 0 {
				next := histPos - 1
				setHistPos(next)
				if next < 0 {
					setPrompt("")
				} else {
					setPrompt(history[next])
				}
			}
		}
	})

	m.UseCommands(c,
		m.Command("theme", "Theme", tc.ToggleMode, "alt+t"),
	)

	// Hoist native OSC 9;4 tab progress & OSC 7501 agent status (including BlockPermission).
	winStatus := m.NewProgramStatus(m.StatusIdle, "Ready")
	var winProg *m.ProgressBar
	switch phase {
	case phasePlanning:
		pct := min(60, (stepIdx*60)/len(planSteps))
		winStatus = &m.ProgramStatus{State: m.StatusWorking, Message: "Planning: " + topic, Percent: pct}
		winProg = m.NewProgressBar(m.ProgressDefault, pct)
	case phaseApproval:
		winStatus = &m.ProgramStatus{
			State:   m.StatusBlocked,
			Kind:    m.BlockPermission,
			Message: "Approve proposed diff for diff.go",
			Percent: 65,
		}
		winProg = m.NewProgressBar(m.ProgressWarning, 65)
	case phaseTesting:
		pct := 65 + min(35, (stepIdx*35)/len(testSteps))
		winStatus = &m.ProgramStatus{State: m.StatusWorking, Message: "Verifying tests", Percent: pct}
		winProg = m.NewProgressBar(m.ProgressDefault, pct)
	}

	var meta m.Node
	switch {
	case turns > 0:
		unit := "turns"
		if turns == 1 {
			unit = "turn"
		}
		meta = m.Text(fmt.Sprintf("%d %s · %d tok", turns, unit, tokens), m.NewStyle().FGColor(th.FGSecondary).NoWrapText())
	case tokens > 0:
		meta = m.Text(fmt.Sprintf("%d tok", tokens), m.NewStyle().FGColor(th.FGSecondary).NoWrapText())
	}
	header := m.HStack(
		m.Text("agent", m.NewStyle().Bold().FGColor(th.FGHighlight)),
		m.Spacer(),
		meta,
	).Style(m.NewStyle().WPct(100).H(1).Fixed().Align(m.AlignCenter))

	var activeBlock m.Node
	switch phase {
	case phaseIdle:
		activeBlock = m.Text("Ready · Type a prompt or /fix, /review, /bench",
			m.NewStyle().FGColor(th.FGSecondary).Truncate())
	case phasePlanning, phaseTesting:
		label := fmt.Sprintf("Planning %q (%d/%d)…", topic, stepIdx, len(planSteps))
		frac := float64(stepIdx) / float64(len(planSteps)) * 0.6
		if phase == phaseTesting {
			label = fmt.Sprintf("Running tests (%d/%d)…", stepIdx, len(testSteps))
			frac = 0.6 + float64(stepIdx)/float64(len(testSteps))*0.4
		}
		if confirmExit {
			label = "Run in progress — press Esc or Ctrl+C again to abort."
		}
		activeBlock = m.VStack(
			m.Spinner(m.SpinnerProps{Label: label, Role: m.RolePrimary}),
			m.Progress(m.ProgressProps{Value: frac, ShowPercent: true, Role: m.RolePrimary}),
		)
	case phaseApproval:
		diffNodes := make([]m.Node, len(proposedDiff))
		for i, dl := range proposedDiff {
			st := m.NewStyle().FGColor(th.FGSecondary).NoWrapText().Truncate()
			switch dl.Kind {
			case '@':
				st = m.NewStyle().FGColor(th.Primary).Bold().NoWrapText().Truncate()
			case '+':
				st = m.NewStyle().FGColor(th.Success).BGColor(th.Success.Alpha(0.12)).NoWrapText().Truncate()
			case '-':
				st = m.NewStyle().FGColor(th.Error).BGColor(th.Error.Alpha(0.12)).NoWrapText().Truncate()
			}
			diffNodes[i] = m.Text(dl.Text, st)
		}
		hint := "Review patch before verification"
		if confirmExit {
			hint = "Pending approval — press Esc or Ctrl+C again to quit."
		}
		activeBlock = m.Card(m.CardProps{
			Title:     "Proposed Patch · diff.go",
			Subtitle:  hint,
			Elevation: 2,
			Role:      m.RoleWarning,
			Rounded:   m.RadiusLG,
			Style:     m.NewStyle().WPct(100).PadXY(2, 0).GapAll(1),
			Footer: m.HStack(
				m.Button(m.ButtonProps{
					ID:        "btn-approve",
					Variant:   m.ButtonSolid,
					Compact:   true,
					Rounded:   m.RadiusPill,
					Role:      m.RoleSuccess,
					AutoFocus: true,
					OnClick:   approvePatch,
				}, m.RichText(m.Props{Style: m.NewStyle().NoWrapText()},
					m.S("Approve & Test"),
					m.S("  Y", m.NewStyle().FGColor(th.BG.Alpha(0.75))),
				)),
				m.Button(m.ButtonProps{
					ID:      "btn-reject",
					Variant: m.ButtonFlat,
					Compact: true,
					Rounded: m.RadiusPill,
					Role:    m.RoleDanger,
					OnClick: rejectPatch,
				}, m.RichText(m.Props{Style: m.NewStyle().NoWrapText()},
					m.S("Reject"),
					m.S("  N", m.NewStyle().FGColor(th.FGSecondary)),
				)),
			).Gap(2),
		}, m.VStack(diffNodes...))
	}

	var slashMenu m.Node
	if len(slashMatches) > 0 {
		rows := make([]m.Node, 0, len(slashMatches))
		for i, sc := range slashMatches {
			cmd := sc
			rowSt := m.NewStyle().WPct(100).Justify(m.JustifyStart)
			if i == slashIdx {
				rowSt = rowSt.BGColor(th.FGHighlightBG)
			}
			rows = append(rows, m.Button(m.ButtonProps{
				Variant: m.ButtonText,
				Compact: true,
				Style:   rowSt,
				OnClick: func() { submit(cmd.Cmd) },
			},
				m.RichText(m.Props{Style: m.NewStyle().NoWrapText().Truncate()},
					m.S(fmt.Sprintf("%-9s ", cmd.Cmd), m.NewStyle().Bold().FGColor(th.Primary)),
					m.S(cmd.Desc, m.NewStyle().FGColor(th.FGSecondary)),
				),
			))
		}
		slashMenu = m.Surface(m.SurfaceProps{
			Elevation: 2,
			Rounded:   m.RadiusMD,
			Style:     m.NewStyle().WPct(100).PadXY(1, 0).Col(),
		}, rows...)
	}

	return m.Col(m.Props{
		Style: m.NewStyle().WPct(100).PadXY(2, 0).GapAll(1),
	},
		m.Window(m.WindowProps{
			Title:    "agent",
			HasTitle: true,
			Status:   winStatus,
			Progress: winProg,
		}),
		header,
		activeBlock,
		m.Input(m.InputProps{
			ID:          "agent-prompt",
			AutoFocus:   phase == phaseIdle,
			Prefix:      "❯",
			Value:       &prompt,
			Placeholder: "Ask anything or type / for commands…",
			Disabled:    phase != phaseIdle,
			Role:        m.RolePrimary,
			OnChange: func(v string) {
				setHistPos(-1)
				setSlashIdx(0)
				setPrompt(v)
			},
			OnSubmit: func(v string) {
				if len(slashMatches) > 0 && strings.TrimSpace(v) != slashMatches[slashIdx].Cmd {
					submit(slashMatches[slashIdx].Cmd)
					return
				}
				submit(v)
			},
		}),
		slashMenu,
	)
})

var agentRoot = m.View(func(c *m.Ctx) m.Node {
	mode, setMode := m.UseState(c, m.ModeDark)
	bg := m.Hex("#161922")
	if mode == m.ModeLight {
		bg = m.Hex("#EEF2F8")
	}
	return m.ThemeProvider(m.ThemeProviderProps{
		Mode:         &mode,
		OnModeChange: setMode,
		Background:   bg,
	}, inlineAgent())
})

func main() {
	if err := m.Run(agentRoot(), m.WithInline()); err != nil && !errors.Is(err, m.ErrInterrupted) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
