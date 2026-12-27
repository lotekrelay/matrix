package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	m "github.com/lotekrelay/matrix"
)

// An inline coding CLI built in a single file using `WithInline()` mode
// Only marginally more complex than counter, even at ~400 loc. If you know react js, the api should be familiar.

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

var slashSuggestions = func() []string {
	out := make([]string, len(slashCommands))
	for i, sc := range slashCommands {
		out[i] = sc.Cmd
	}
	return out
}()

const proposedDiff = `@@ diff.go:142,8 +142,10 @@ func (d *Differ) encodeRow(y int)
  for x := 0; x < w; x++ {
-     buf = append(buf, formatSGR(cur.FG, cur.BG)...)
+     if cur.FG != penFG || cur.BG != penBG {
+         buf = appendSGRFast(buf, cur.FG, cur.BG)
+         penFG, penBG = cur.FG, cur.BG
+     }
  }`

var (
	darkTheme  = m.BuildTheme(m.ThemeOpts{Mode: m.ModeDark, Background: m.Hex("#161922")})
	lightTheme = m.BuildTheme(m.ThemeOpts{Mode: m.ModeLight, Background: m.Hex("#EEF2F8")})
)

var inlineAgent = m.View(func(c *m.Ctx) m.Node {
	app := m.UseApp(c)
	th, updateTheme := m.UseThemeControls(c)
	toggleTheme := func() { updateTheme(func(o *m.Override) { o.Mode = th.Mode.Toggle() }) }
	win := m.UseWindowSize(c)
	short, narrow := win.H < 12, win.W < 40

	prompt, setPrompt := m.UseState(c, "")
	phase, setPhase := m.UseState(c, phaseIdle)
	stepIdx, setStepIdx := m.UseState(c, 0)
	topic, setTopic := m.UseState(c, "")
	confirmExit, setConfirmExit := m.UseState(c, false)
	turns, setTurns := m.UseState(c, 0)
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
		"PASS: 142 tests green.",
	}

	m.UseBeforeQuit(c, func() bool {
		if phase != phaseIdle && !confirmExit {
			setConfirmExit(true)
			return false
		}
		return true
	})

	printStatus := func(glyph string, glyphColor m.Color, msg string, msgColor m.Color, blankAfter bool) {
		line := m.RichText(m.Props{},
			m.S(glyph, m.NewStyle().Bold().FGColor(glyphColor)),
			m.S(msg, m.NewStyle().FGColor(msgColor)),
		)
		if blankAfter {
			app.PrintAbove(line, m.Text(""))
			return
		}
		app.PrintAbove(line)
	}

	finishTurn := func(summary string) {
		printStatus("  ✓ ", th.Success, summary, th.FG, true)
		setPhase(phaseIdle)
		setConfirmExit(false)
		setTurns(turns + 1)
	}

	approvePatch := func() {
		if phase != phaseApproval {
			return
		}
		printStatus("  ✓ ", th.Success, "Approved patch — applying & verifying…", th.FGSecondary, false)
		setStepIdx(0)
		setPhase(phaseTesting)
		setConfirmExit(false)
	}

	rejectPatch := func() {
		if phase != phaseApproval {
			return
		}
		printStatus("  ✕ ", th.Error, "Rejected patch — workspace untouched.", th.FGSecondary, true)
		setPhase(phaseIdle)
		setConfirmExit(false)
	}

	var tick time.Duration
	if phase == phasePlanning || phase == phaseTesting {
		tick = 320 * time.Millisecond
	}
	m.UseInterval(c, tick, func() {
		switch phase {
		case phasePlanning:
			if stepIdx < len(planSteps) {
				printStatus("  • ", th.Primary, planSteps[stepIdx], th.FGSecondary, false)
				setStepIdx(stepIdx + 1)
				return
			}
			setPhase(phaseApproval)
		case phaseTesting:
			if stepIdx < len(testSteps) {
				printStatus("  • ", th.Primary, testSteps[stepIdx], th.FGSecondary, false)
				setStepIdx(stepIdx + 1)
				return
			}
			finishTurn(fmt.Sprintf("Completed %q", topic))
		}
	})

	startRun := func(q string) {
		app.PrintAbove(m.RichText(m.Props{},
			m.S("❯ ", m.NewStyle().Bold().FGColor(th.Primary)),
			m.S(q, m.NewStyle().Bold().FGColor(th.FGHighlight)),
		))
		setPrompt("")
		setHistPos(-1)
		setSlashIdx(0)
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
			toggleTheme()
			setPrompt("")
			setSlashIdx(0)
			app.PrintAbove(m.Markdown(m.MarkdownProps{Content: fmt.Sprintf("Switched theme to **%s**.", th.Mode.Toggle())}))
			return
		case "/help":
			setPrompt("")
			setSlashIdx(0)
			app.PrintAbove(m.Markdown(m.MarkdownProps{
				Content: "**Slash commands:** `/fix` · `/review` · `/bench` · `/theme` · `/help`",
			}))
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
	if phase == phaseIdle && histPos < 0 && strings.HasPrefix(prompt, "/") {
		q := strings.ToLower(prompt)
		for _, sc := range slashCommands {
			if strings.HasPrefix(sc.Cmd, q) {
				slashMatches = append(slashMatches, sc)
			}
		}
	}
	curSlashIdx := 0
	if len(slashMatches) > 0 {
		curSlashIdx = min(slashIdx, len(slashMatches)-1)
	}

	m.UseKey(c, func(ev *m.KeyEvent) {
		if ev.Key == m.KeyEscape {
			if len(slashMatches) > 0 {
				ev.StopPropagation()
				ev.PreventDefault()
				setPrompt("")
				setSlashIdx(0)
				return
			}
			ev.PreventDefault()
			app.Quit()
			return
		}
		if len(slashMatches) > 0 {
			switch ev.Key {
			case m.KeyDown:
				ev.StopPropagation()
				ev.PreventDefault()
				setSlashIdx((curSlashIdx + 1) % len(slashMatches))
			case m.KeyUp:
				ev.StopPropagation()
				ev.PreventDefault()
				setSlashIdx((curSlashIdx - 1 + len(slashMatches)) % len(slashMatches))
			}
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
		m.Command("theme", "Theme", toggleTheme, "alt+t"),
	)

	// Hoist native OSC 9;4 tab progress & OSC 7501 agent status (including BlockPermission)
	winStatus := &m.ProgramStatus{State: m.StatusIdle, Message: "Ready"}
	var winProg *m.ProgressBar
	switch phase {
	case phasePlanning:
		pct := min(60, (stepIdx*60)/len(planSteps))
		winStatus = &m.ProgramStatus{State: m.StatusWorking, Message: "Planning: " + topic, Percent: m.Int(pct)}
		winProg = &m.ProgressBar{State: m.ProgressDefault, Value: pct}
	case phaseApproval:
		winStatus = &m.ProgramStatus{
			State:   m.StatusBlocked,
			Kind:    m.BlockPermission,
			Message: "Approve proposed diff for diff.go",
			Percent: m.Int(65),
		}
		winProg = &m.ProgressBar{State: m.ProgressWarning, Value: 65}
	case phaseTesting:
		pct := 65 + min(35, (stepIdx*35)/len(testSteps))
		winStatus = &m.ProgramStatus{State: m.StatusWorking, Message: "Verifying tests", Percent: m.Int(pct)}
		winProg = &m.ProgressBar{State: m.ProgressDefault, Value: pct}
	}

	var meta m.Node
	if turns > 0 {
		unit := "turns"
		if turns == 1 {
			unit = "turn"
		}
		meta = m.Text(fmt.Sprintf("%d %s", turns, unit), m.NewStyle().FGColor(th.FGSecondary).WrapMode(m.WrapNone))
	}
	header := m.Row(m.Props{Style: m.NewStyle().W(m.Pct(100)).H(m.Cells(1)).Shrink(0).Align(m.AlignCenter)},
		m.Text("agent", m.NewStyle().Bold().FGColor(th.FGHighlight)),
		m.Spacer(),
		meta,
	)

	var activeBlock m.Node
	switch phase {
	case phaseIdle:
		activeBlock = m.Text("Ready · Type a prompt or /fix, /review, /bench",
			m.NewStyle().FGColor(th.FGSecondary).WrapMode(m.WrapTruncate))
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
		activeBlock = m.Col(m.Props{},
			m.Spinner(m.SpinnerProps{Label: label, Role: m.RolePrimary}),
			m.Progress(m.ProgressProps{Value: frac, ShowPercent: true, Role: m.RolePrimary}),
		)
	case phaseApproval:
		hint := "Review patch before verification (Y / N / arrows)"
		if confirmExit {
			hint = "Pending approval — press Esc or Ctrl+C again to quit."
		}
		approve, reject := "Approve & Test", "Reject"
		if narrow {
			approve, reject = "Yes", "No"
		}
		confirm := m.Confirm(m.ConfirmProps{
			ID:           "patch-confirm",
			Inline:       true,
			Affirmative:  approve,
			Negative:     reject,
			DefaultValue: true,
			Role:         m.RoleSuccess,
			AutoFocus:    true,
			OnSubmit: func(ok bool) {
				if ok {
					approvePatch()
				} else {
					rejectPatch()
				}
			},
		})
		if win.H < 10 {
			// The card's frame, title and buttons alone take up more than there is.
			title := "Apply patch?"
			if confirmExit {
				title = hint
			}
			activeBlock = m.Col(m.Props{}, m.Text(title, m.NewStyle().Bold().WrapMode(m.WrapTruncate)), confirm)
			break
		}
		activeBlock = m.Card(m.CardProps{
			Title:     "Proposed Patch · diff.go",
			Subtitle:  hint,
			Elevation: 2,
			Role:      m.RoleWarning,
			Rounded:   m.RadiusLG,
			Style:     m.NewStyle().W(m.Pct(100)).Pad(m.XY(2, 0)).GapAll(1),
			Footer:    confirm,
		}, m.CodeBlock(m.CodeBlockProps{Code: proposedDiff, Lang: "diff"}))
	}

	var slashMenu m.Node
	activeSuggestions := slashSuggestions
	if len(slashMatches) > 0 {
		activeSuggestions = []string{slashMatches[curSlashIdx].Cmd}
		rows := make([]m.Node, 0, len(slashMatches))
		for i, sc := range slashMatches {
			cmd := sc
			rowStyle := m.NewStyle().W(m.Pct(100)).H(m.Cells(1)).Shrink(0).Pad(m.XY(1, 0)).CursorShape(m.MouseShapePointer)
			prefix := "  "
			if i == curSlashIdx {
				rowStyle = rowStyle.BGColor(th.FGHighlightBG)
				prefix = "▸ "
			}
			rows = append(rows, m.Box(m.Props{
				Key:     cmd.Cmd,
				Style:   rowStyle,
				OnClick: func(*m.MouseEvent) { submit(cmd.Cmd) },
			},
				m.RichText(m.Props{Style: m.NewStyle().WrapMode(m.WrapNone).WrapMode(m.WrapTruncate)},
					m.S(prefix, m.NewStyle().Bold().FGColor(th.Primary)),
					m.S(fmt.Sprintf("%-9s ", cmd.Cmd), m.NewStyle().Bold().FGColor(th.Primary)),
					m.S(cmd.Desc, m.NewStyle().FGColor(th.FGSecondary)),
				),
			))
		}
		slashMenu = m.Surface(m.SurfaceProps{
			Elevation: 2,
			Rounded:   m.RadiusMD,
			// The frame and all the rows if there is room, and one row at the least.
			Style: m.NewStyle().W(m.Pct(100)).H(m.Cells(len(rows) + 2)).MinH(m.Cells(3)).Pad(m.XY(1, 0)).Col(),
		}, m.Responsive(m.NewStyle().W(m.Pct(100)).Flex(1), func(r m.Rect) m.Node {
			// Scroll just as far as the selected row needs.
			first := max(0, curSlashIdx-r.H+1)
			return m.Col(m.Props{}, rows[first:min(len(rows), first+r.H)]...)
		}))
	}

	gap, padX := 1, 2
	if short {
		gap = 0
	}
	if narrow {
		padX = 1
	}
	return m.Col(m.Props{
		Style: m.NewStyle().W(m.Pct(100)).MaxW(m.Cells(108)).MaxH(m.Pct(100)).Pad(m.XY(padX, 0)).GapAll(gap),
	},
		m.Window(m.WindowProps{
			Title:    "agent",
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
			Placeholder: "Ask anything or type / for commands (Tab completes)…",
			Suggestions: activeSuggestions,
			Disabled:    phase != phaseIdle,
			Role:        m.RolePrimary,
			OnChange: func(v string) {
				setHistPos(-1)
				setSlashIdx(0)
				setPrompt(v)
			},
			OnSubmit: func(v string) {
				if len(slashMatches) > 0 {
					submit(slashMatches[curSlashIdx].Cmd)
					return
				}
				submit(v)
			},
		}),
		slashMenu,
	)
})

func main() {
	if err := m.Run(inlineAgent(), m.WithInline(), m.WithAutoTheme(darkTheme, lightTheme)); err != nil && !errors.Is(err, m.ErrInterrupted) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
