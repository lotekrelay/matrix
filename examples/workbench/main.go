// Workbench ("ORBIT") is a desktop-class cloud operations console built in a
// single file using Matrix's public API: resizable Dock/SplitPane workspace,
// Tree cluster navigation, KeepMounted Tabs, high-res interactive Plot,
// sortable Table with custom node cells, 1,200-event sticky-group
// VirtualViewport, 50,000-row Stream, live FrameStats engine telemetry,
// Inspector Drawer, CommandPalette, Popover settings, Dialog, and Toasts.
package main

import (
	"errors"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	m "github.com/nickheyer/matrix"
)

type service struct {
	Name, Cluster, Region, Owner string
	CPU, Memory, Latency, RPS    int
	ErrorPct                     float64
	Version, Replicas            int
}

var initialFleet = [...]service{
	{"edge-gateway", "production", "us-west", "platform", 22, 41, 38, 18400, 0.02, 38, 4},
	{"checkout-api", "production", "us-east", "commerce", 64, 71, 84, 9200, 0.08, 24, 4},
	{"inventory-svc", "production", "eu-central", "commerce", 35, 52, 108, 6100, 0.04, 16, 4},
	{"search-index", "production", "ap-northeast", "discovery", 81, 84, 188, 12700, 0.14, 51, 6},
	{"ledger-core", "production", "us-west", "payments", 14, 38, 61, 4900, 0.01, 12, 4},
	{"event-ingest", "production", "eu-west", "data", 49, 63, 94, 24500, 0.05, 30, 6},
	{"auth-signer", "production", "us-east", "security", 28, 34, 29, 15200, 0.01, 44, 4},
	{"canary-router", "staging", "us-west", "platform", 19, 29, 46, 1800, 0.03, 39, 2},
}

type timelineEvent struct {
	ID, Day, Service, Kind, Summary, Detail string
	Role                                    m.ColorRole
}

var timelineData = func() []timelineEvent {
	days := []string{"Today", "Yesterday", "2 days ago", "3 days ago", "4 days ago", "Last week"}
	kinds := []struct {
		kind   string
		detail string
		role   m.ColorRole
	}{
		{"DEPLOY", "Zero-downtime rolling replacement verified health probes across all zones.", m.RoleSuccess},
		{"SCALE", "Horizontal autoscaler adjusted target pods based on P95 latency SLO.", m.RolePrimary},
		{"CANARY", "", m.RoleSecondary},
		{"WARN", "Transient spike in upstream TLS handshakes mitigated by connection pool warmup.", m.RoleWarning},
		{"CONFIG", "", m.RoleDefault},
	}
	out := make([]timelineEvent, 1200)
	for i := range out {
		svc := initialFleet[i%len(initialFleet)]
		k := kinds[i%len(kinds)]
		day := days[min(len(days)-1, i/200)]
		out[i] = timelineEvent{
			ID:      fmt.Sprintf("ev-%04d", i),
			Day:     day,
			Service: svc.Name,
			Kind:    k.kind,
			Summary: fmt.Sprintf("%s · %s in %s (v%d)", k.kind, svc.Name, svc.Region, svc.Version),
			Detail:  k.detail,
			Role:    k.role,
		}
	}
	return out
}()

type rollout struct {
	target   int // -1 when idle
	ready    int
	total    int
	strategy string
}

type workspace struct {
	services [len(initialFleet)]service
	rollout  rollout
	lines    []string
}

func initialWorkspace() workspace {
	w := workspace{
		services: initialFleet,
		rollout:  rollout{target: -1, total: 4, strategy: "Rolling"},
		lines:    make([]string, 50_000),
	}
	verbs := []string{"probe ok", "cache warm", "sync done", "replica ready", "tls rotated", "commit flush"}
	levels := []string{"INFO", "INFO", "OK  ", "INFO", "WARN"}
	for i := range w.lines {
		svc := initialFleet[i%len(initialFleet)]
		w.lines[i] = fmt.Sprintf("%05d  %s  %-14s %-12s %s",
			i, levels[i%len(levels)], svc.Name, svc.Region, verbs[i%len(verbs)])
	}
	return w
}

func (w workspace) record(svcName, region, level, event string) workspace {
	line := fmt.Sprintf("%05d  %-4s  %-14s %-12s %s", len(w.lines), level, svcName, region, event)
	w.lines = append(w.lines, line)
	return w
}

func (w workspace) start(index, replicas int, strategy string) workspace {
	if w.rollout.target >= 0 || index < 0 || index >= len(w.services) {
		return w
	}
	s := w.services[index]
	w.rollout = rollout{target: index, ready: 0, total: max(2, replicas), strategy: strategy}
	return w.record(s.Name, s.Region, "INFO", fmt.Sprintf("%s start v%d (%d replicas)", strategy, s.Version+1, w.rollout.total))
}

func (w workspace) advance() (workspace, bool, string) {
	if w.rollout.target < 0 {
		return w, false, ""
	}
	s := &w.services[w.rollout.target]
	w.rollout.ready++
	if w.rollout.ready < w.rollout.total {
		w = w.record(s.Name, s.Region, "INFO", fmt.Sprintf("replica %d/%d healthy", w.rollout.ready, w.rollout.total))
		return w, false, ""
	}
	s.Version++
	s.Replicas = w.rollout.total
	name := s.Name
	ver := s.Version
	w = w.record(s.Name, s.Region, "OK", fmt.Sprintf("v%d promoted live", ver))
	w.rollout.target, w.rollout.ready = -1, 0
	return w, true, fmt.Sprintf("%s v%d is live", name, ver)
}

func (w workspace) cancel() (workspace, string) {
	if w.rollout.target < 0 {
		return w, ""
	}
	s := w.services[w.rollout.target]
	w = w.record(s.Name, s.Region, "WARN", fmt.Sprintf("aborted rollout, kept v%d", s.Version))
	w.rollout.target, w.rollout.ready = -1, 0
	return w, fmt.Sprintf("Kept %s on v%d", s.Name, s.Version)
}

// perfSnapshot holds live WithFrameStats metrics published through a Store.
type perfSnapshot struct {
	Last      m.FrameStats
	Frames    uint64
	FPS       float64
	HistoryUs []float64
	PeakUs    float64
	AvgUs     float64
}

type perfTracker struct {
	mu          sync.Mutex
	store       *m.Store[perfSnapshot]
	frames      uint64
	winStart    time.Time
	winFrames   int
	fps         float64
	lastPublish time.Time
	history     []float64
	peakUs      float64
	sumUs       float64
}

func newPerfTracker() *perfTracker {
	return &perfTracker{
		store:   m.NewStore(perfSnapshot{HistoryUs: []float64{12, 14, 11, 13, 12}}),
		history: make([]float64, 0, 60),
	}
}

func (pt *perfTracker) Record(st m.FrameStats) {
	now := time.Now()
	totalUs := float64(st.ReconcileDuration+st.LayoutDuration+st.PaintDuration+st.DiffDuration+st.FlushDuration) / float64(time.Microsecond)

	pt.mu.Lock()
	pt.frames++
	pt.sumUs += totalUs
	if totalUs > pt.peakUs {
		pt.peakUs = totalUs
	}
	if len(pt.history) == 60 {
		copy(pt.history, pt.history[1:])
		pt.history[59] = totalUs
	} else {
		pt.history = append(pt.history, totalUs)
	}
	if pt.winStart.IsZero() {
		pt.winStart = now
	} else {
		pt.winFrames++
		if el := now.Sub(pt.winStart); el >= 300*time.Millisecond {
			inst := float64(pt.winFrames) / el.Seconds()
			if pt.fps == 0 {
				pt.fps = inst
			} else {
				pt.fps = pt.fps*0.6 + inst*0.4
			}
			pt.winStart = now
			pt.winFrames = 0
		}
	}
	shouldPublish := pt.lastPublish.IsZero() || now.Sub(pt.lastPublish) >= 250*time.Millisecond
	var snap perfSnapshot
	if shouldPublish {
		pt.lastPublish = now
		snap = perfSnapshot{
			Last:      st,
			Frames:    pt.frames,
			FPS:       pt.fps,
			HistoryUs: slices.Clone(pt.history),
			PeakUs:    pt.peakUs,
			AvgUs:     pt.sumUs / float64(pt.frames),
		}
	}
	pt.mu.Unlock()

	if shouldPublish {
		pt.store.Set(snap)
	}
}

var perf = newPerfTracker()

type metricKind uint8

const (
	metricLatency metricKind = iota
	metricRPS
	metricErrors
)

func seriesFor(s service, kind metricKind) []float64 {
	values := make([]float64, 60)
	phase := float64(s.CPU) / 10.0
	for i := range values {
		t := float64(i - len(values) + 1)
		peak := (t + 20 + phase) / 3.2
		wave := 1 + 0.08*math.Sin(t/5+phase) + 0.04*math.Sin(t*0.85) + 0.02*math.Sin(t*2.4)
		switch kind {
		case metricRPS:
			values[i] = math.Round(float64(s.RPS) * (wave + 0.18*math.Sin(t/12) + 0.22*math.Exp(-peak*peak)))
		case metricErrors:
			values[i] = math.Max(0, math.Round((s.ErrorPct*(wave+1.6*math.Exp(-peak*peak)))*100)/100)
		default:
			values[i] = math.Round(float64(s.Latency) * (wave + 0.45*math.Exp(-peak*peak)))
		}
	}
	switch kind {
	case metricRPS:
		values[len(values)-1] = float64(s.RPS)
	case metricErrors:
		values[len(values)-1] = s.ErrorPct
	default:
		values[len(values)-1] = float64(s.Latency)
	}
	return values
}

func cpuMeter(th m.Theme, pct int) m.Node {
	ink := th.Success
	if pct >= 75 {
		ink = th.Error
	} else if pct >= 55 {
		ink = th.Warning
	}
	filled := max(1, (pct*5+50)/100)
	filled = min(5, filled)
	return m.RichText(m.Props{Style: m.NewStyle().NoWrapText()},
		m.S(strings.Repeat("━", filled), m.NewStyle().FGColor(ink)),
		m.S(strings.Repeat("─", 5-filled), m.NewStyle().FGColor(th.Border)),
		m.S(fmt.Sprintf(" %2d%%", pct), m.NewStyle().FGColor(th.FG)),
	)
}

func kpiTile(th m.Theme, label, value, sub string, role m.ColorRole) m.Node {
	accent := th.RoleColor(role)
	if role == m.RoleDefault {
		accent = th.FGHighlight
	}
	return m.Surface(m.SurfaceProps{
		Elevation: 2,
		Rounded:   m.RadiusMD,
		Style:     m.NewStyle().WPct(100).H(4).Fixed().PadXY(1, 0).Col().Justify(m.JustifyCenter),
	},
		m.HStack(
			m.Text(label, m.NewStyle().FGColor(th.FGSecondary).NoWrapText().Truncate()),
			m.Spacer(),
			m.Text(sub, m.NewStyle().FGColor(accent).NoWrapText().Truncate()),
		).Gap(1),
		m.Text(value, m.NewStyle().Bold().FGColor(accent).NoWrapText().Truncate()),
	)
}

type kpiStripProps struct {
	Service       service
	ReleaseStatus string
	ReleaseRole   m.ColorRole
}

// kpiStrip isolates spring animation state so selection changes don't re-render
// the entire workbench tree at 60fps during settle.
var kpiStrip = m.Component(func(c *m.Ctx, p kpiStripProps) m.Node {
	th := m.UseTheme(c)
	smoothP95 := m.UseSpring(c, float64(p.Service.Latency), m.SpringSnappy)
	smoothRPS := m.UseSpring(c, float64(p.Service.RPS), m.SpringSnappy)
	return m.Grid(m.Props{
		Style: m.NewStyle().WPct(100).H(4).Fixed().
			Grid(m.Fr(1), m.Fr(1), m.Fr(1), m.Fr(1)).GridRows(m.Fr(1)).GapXY(1, 0),
	},
		kpiTile(th, "P95", fmt.Sprintf("%.0f ms", smoothP95), p.Service.Region, m.RolePrimary),
		kpiTile(th, "RPS", fmt.Sprintf("%.1fk/s", smoothRPS/1000), p.Service.Owner, m.RoleSecondary),
		kpiTile(th, "SLO", fmt.Sprintf("%.2f%%", 100-p.Service.ErrorPct), fmt.Sprintf("%.2f%% err", p.Service.ErrorPct), m.RoleSuccess),
		kpiTile(th, "Release", p.ReleaseStatus, p.Service.Cluster, p.ReleaseRole),
	)
})

var perfTabView = m.View(func(c *m.Ctx) m.Node {
	th := m.UseTheme(c)
	win := m.UseWindowSize(c)
	snap := m.UseStore(c, perf.store)
	st := snap.Last
	totalUs := float64(st.ReconcileDuration+st.LayoutDuration+st.PaintDuration+st.DiffDuration+st.FlushDuration) / float64(time.Microsecond)
	paintUs := float64(st.PaintDuration) / float64(time.Microsecond)
	diffUs := float64(st.DiffDuration) / float64(time.Microsecond)

	var kpis m.Node
	if win.H >= 28 {
		kpis = m.Grid(m.Props{
			Style: m.NewStyle().WPct(100).H(4).Fixed().
				Grid(m.Fr(1), m.Fr(1), m.Fr(1), m.Fr(1)).GridRows(m.Fr(1)).GapXY(1, 0),
		},
			kpiTile(th, "Frame", fmt.Sprintf("%.0f µs", totalUs), fmt.Sprintf("avg %.0f", snap.AvgUs), m.RolePrimary),
			kpiTile(th, "Paint", fmt.Sprintf("%.0f µs", paintUs), fmt.Sprintf("diff %.0f", diffUs), m.RoleSuccess),
			kpiTile(th, "Cells", fmt.Sprintf("%d", st.CellsPainted), fmt.Sprintf("%d diff", st.CellsChanged), m.RoleSecondary),
			kpiTile(th, "Output", fmt.Sprintf("%d B", st.BytesWritten), fmt.Sprintf("%d nodes", st.LayoutVisited), m.RoleWarning),
		)
	}

	plotCard := m.Card(m.CardProps{
		Title:     "Render Latency (µs)",
		Subtitle:  fmt.Sprintf("%d frames · peak %.0f µs", snap.Frames, snap.PeakUs),
		Elevation: 2,
		Rounded:   m.RadiusLG,
		Style:     m.NewStyle().WPct(100).Grow(1).Basis(m.Cells(0)).PadXY(2, 0),
	},
		m.Plot(m.PlotProps{
			Values: snap.HistoryUs,
			Color:  th.Success,
			Fill:   th.Success.Alpha(0.18),
			Style:  m.NewStyle().WPct(100).Grow(1).Basis(m.Cells(0)),
		}),
	)

	var details m.Node
	if win.H >= 28 {
		details = m.Accordion(m.AccordionProps{
			ID: "perf-acc",
			Items: []m.AccordionItem{
				{
					ID:       "pipe",
					Title:    "Pipeline Breakdown",
					Expanded: true,
					Content: m.Textf(
						"Reconcile %s · Layout %s (%d nodes) · Paint %s (%d cells) · Diff %s (%d changed) · Flush %s (%d B)",
						st.ReconcileDuration.Round(time.Microsecond),
						st.LayoutDuration.Round(time.Microsecond), st.LayoutVisited,
						st.PaintDuration.Round(time.Microsecond), st.CellsPainted,
						st.DiffDuration.Round(time.Microsecond), st.CellsChanged,
						st.FlushDuration.Round(time.Microsecond), st.BytesWritten,
					),
				},
			},
		})
	}

	return m.VStack(kpis, plotCard, details).Gap(1).Style(m.NewStyle().WPct(100).HPct(100))
})

var clusterTree = []m.TreeNode{
	{
		ID:       "all",
		Label:    "All Fleet (8)",
		Expanded: true,
		Children: []m.TreeNode{
			{
				ID:       "cluster:production",
				Label:    "production (7)",
				Expanded: true,
				Children: []m.TreeNode{
					{ID: "region:us-west", Label: "us-west"},
					{ID: "region:us-east", Label: "us-east"},
					{ID: "region:eu-central", Label: "eu-central"},
					{ID: "region:ap-northeast", Label: "ap-northeast"},
					{ID: "region:eu-west", Label: "eu-west"},
				},
			},
			{
				ID:       "cluster:staging",
				Label:    "staging (1)",
				Expanded: true,
				Children: []m.TreeNode{
					{ID: "svc:canary-router", Label: "canary-router"},
				},
			},
		},
	},
}

type wbProps struct {
	density    m.Density
	setDensity func(m.Density)
}

var workbenchBody = m.Component(func(c *m.Ctx, props wbProps) m.Node {
	app, tc, toast := m.UseApp(c), m.UseThemeControls(c), m.UseToast(c)
	th, win := tc.Theme, m.UseWindowSize(c)

	w, update := m.UseUpdaterInit(c, initialWorkspace)
	scopeID, setScopeID := m.UseState(c, "all")
	filterText, setFilterText := m.UseState(c, "")
	deferredFilter := m.UseDeferredValue(c, filterText)
	selectedName, setSelectedName := m.UseState(c, initialFleet[0].Name)
	activeTab, setActiveTab := m.UseState(c, "overview")
	metric, setMetric := m.UseState(c, metricLatency)
	overlay, setOverlay := m.UseState(c, "")
	showSettings, setShowSettings := m.UseState(c, false)
	showKeys, setShowKeys := m.UseState(c, false)
	splitRatios, setSplitRatios := m.UseState(c, map[string]float64{"wb-main": 0.23})
	deployReplicas, setDeployReplicas := m.UseState(c, 4)
	deployStrategy, setDeployStrategy := m.UseState(c, "Rolling")

	closeOverlay := func() { setOverlay("") }

	// Filter fleet by Tree scope + deferred search input.
	visible := make([]service, 0, len(w.services))
	q := strings.ToLower(strings.TrimSpace(deferredFilter))
	for _, s := range w.services {
		switch {
		case strings.HasPrefix(scopeID, "cluster:") && s.Cluster != strings.TrimPrefix(scopeID, "cluster:"):
			continue
		case strings.HasPrefix(scopeID, "region:") && s.Region != strings.TrimPrefix(scopeID, "region:"):
			continue
		case strings.HasPrefix(scopeID, "svc:") && s.Name != strings.TrimPrefix(scopeID, "svc:"):
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(s.Name+" "+s.Region+" "+s.Owner), q) {
			continue
		}
		visible = append(visible, s)
	}

	selectedIdx := slices.IndexFunc(visible, func(s service) bool { return s.Name == selectedName })
	if selectedIdx < 0 {
		selectedIdx = 0
	}
	current := w.services[0]
	if len(visible) > 0 {
		current = visible[selectedIdx]
	}
	currentGlobalIdx := slices.IndexFunc(w.services[:], func(s service) bool { return s.Name == current.Name })

	// Advance local rollout simulation every second while active.
	var interval time.Duration
	if w.rollout.target >= 0 {
		interval = time.Second
	}
	m.UseInterval(c, interval, func() {
		var doneMsg string
		update(func(prev workspace) workspace {
			next, done, msg := prev.advance()
			if done {
				doneMsg = msg
			}
			return next
		})
		if doneMsg != "" {
			toast.Success("Rollout Complete", doneMsg)
		}
	})

	inspectCmd := m.Command("inspect", "Inspect Service", func() { setOverlay("inspect") }, "i")
	logsCmd := m.Command("logs", "Activity Log (50k)", func() {
		if activeTab == "logs" {
			setActiveTab("overview")
		} else {
			setActiveTab("logs")
		}
	}, "l")
	deployCmd := m.Command("deploy", "Deploy", func() { setOverlay("deploy") }, "d")
	if w.rollout.target >= 0 {
		deployCmd = m.Command("cancel", "Cancel Rollout", func() {
			var msg string
			update(func(prev workspace) workspace {
				next, m := prev.cancel()
				msg = m
				return next
			})
			if msg != "" {
				toast.Warning("Rollout Cancelled", msg)
			}
		}, "d")
	}
	themeCmd := m.Command("theme", "Theme", tc.ToggleMode, "m")
	paletteCmd := m.Command("palette", "Commands", func() { setOverlay("commands") }, "ctrl+k")
	quitCmd := m.Command("quit", "Quit", app.Quit, "q")

	paletteActions := []m.CommandItem{
		{ID: "tab-overview", Title: "Overview Dashboard", Category: "Navigate", Shortcut: "1", Action: func() { setActiveTab("overview") }},
		{ID: "tab-timeline", Title: "Operations Timeline (Sticky Groups)", Category: "Navigate", Shortcut: "2", Action: func() { setActiveTab("timeline") }},
		{ID: "tab-logs", Title: "50,000-Line Activity Stream", Category: "Navigate", Shortcut: "3", Action: func() { setActiveTab("logs") }},
		{ID: "tab-perf", Title: "Live Engine FrameStats", Category: "Navigate", Shortcut: "4", Action: func() { setActiveTab("perf") }},
		{ID: "inspect", Title: "Inspect " + current.Name, Category: "Operations", Shortcut: "i", Action: func() { setOverlay("inspect") }},
		{ID: "deploy", Title: deployCmd.Title, Category: "Operations", Shortcut: "d", Action: deployCmd.Action},
		{ID: "reset-scope", Title: "Show All Clusters", Category: "Workspace", Action: func() { setScopeID("all"); setFilterText("") }},
		{ID: "reset-dock", Title: "Reset Split Ratios", Category: "Workspace", Action: func() {
			setSplitRatios(map[string]float64{"wb-main": 0.23})
			toast.Info("Workspace", "Restored default split layout")
		}},
		{ID: "theme", Title: "Toggle Light / Dark Mode", Category: "Appearance", Shortcut: "m", Action: tc.ToggleMode},
		{ID: "light", Title: "Rotate Directional Light Source", Category: "Appearance", Action: tc.CycleLight},
		{ID: "shader", Title: "Cycle SDF Pixel / Text Shader", Category: "Appearance", Action: tc.CycleRenderMode},
		{ID: "quit", Title: "Quit Orbit", Category: "Workspace", Shortcut: "q", Action: app.Quit},
	}
	m.UseCommands(c,
		paletteCmd, inspectCmd, logsCmd, deployCmd, themeCmd, quitCmd,
		m.Command("keys", "Shortcuts", func() { setShowKeys(!showKeys) }, "?"),
		m.Command("t1", "Overview", func() { setActiveTab("overview") }, "1"),
		m.Command("t2", "Timeline", func() { setActiveTab("timeline") }, "2"),
		m.Command("t3", "Logs", func() { setActiveTab("logs") }, "3"),
		m.Command("t4", "Perf", func() { setActiveTab("perf") }, "4"),
	)

	// Window metadata hoisting: title, native OSC 9;4 progress, OSC 7501 status.
	winTitle := fmt.Sprintf("ORBIT · %s (%s)", current.Name, current.Region)
	winStatus := m.NewProgramStatus(m.StatusIdle, "Monitoring 8 services")
	var winProg *m.ProgressBar
	if w.rollout.target >= 0 {
		rs := w.services[w.rollout.target]
		pct := (w.rollout.ready * 100) / max(1, w.rollout.total)
		winTitle = fmt.Sprintf("ORBIT · Deploying %s v%d (%d/%d)", rs.Name, rs.Version+1, w.rollout.ready, w.rollout.total)
		winStatus = &m.ProgramStatus{State: m.StatusWorking, Message: "Rolling out " + rs.Name, Percent: pct}
		winProg = m.NewProgressBar(m.ProgressDefault, pct)
	}

	// Header bar: brand, truthful fleet health, View popover, Command Palette, Shortcuts, CTA.
	healthyCount := 0
	for _, s := range w.services {
		if s.ErrorPct < 1.0 {
			healthyCount++
		}
	}
	var statusBadge m.Node
	if w.rollout.target >= 0 {
		rs := w.services[w.rollout.target]
		statusBadge = m.Spinner(m.SpinnerProps{
			Label: fmt.Sprintf("%s v%d→v%d (%d/%d)", rs.Name, rs.Version, rs.Version+1, w.rollout.ready, w.rollout.total),
			Role:  m.RoleWarning,
		})
	} else if win.W >= 68 {
		statusBadge = m.Badge(m.BadgeProps{Label: fmt.Sprintf("● %d/%d healthy", healthyCount, len(w.services)), Role: m.RoleSuccess})
	}

	var scopePill m.Node
	if scopeID != "all" {
		scopeLabel := scopeID
		if idx := strings.IndexByte(scopeLabel, ':'); idx >= 0 {
			scopeLabel = scopeLabel[idx+1:]
		}
		scopePill = m.Pill(m.PillProps{Label: scopeLabel, Tinted: true})
	}

	settingsPopover := m.Popover(m.PopoverProps{
		Open:    showSettings,
		Width:   40,
		Height:  11,
		OnClose: func() { setShowSettings(false) },
		Content: m.VStack(
			m.Heading("Appearance"),
			m.HStack(
				m.Button(m.ButtonProps{Label: "Mode: " + tc.Mode.String(), Compact: true, Variant: m.ButtonFlat, OnClick: tc.ToggleMode}),
				m.Button(m.ButtonProps{Label: "Render: " + tc.RenderMode.String(), Compact: true, Variant: m.ButtonFlat, OnClick: tc.CycleRenderMode}),
			).Gap(1),
			m.Button(m.ButtonProps{Label: "Light: " + tc.Light.String(), Compact: true, Variant: m.ButtonFlat, OnClick: tc.CycleLight}),
			m.Text("Density", m.NewStyle().FGColor(th.FGSecondary)),
			m.RadioGroup(m.RadioGroupProps[m.Density]{
				Horizontal: true,
				Value:      &props.density,
				OnChange:   props.setDensity,
				Options: []m.Choice[m.Density]{
					{Label: "Compact", Value: m.DensityCompact},
					{Label: "Comfy", Value: m.DensityComfortable},
					{Label: "Spacious", Value: m.DensitySpacious},
				},
			}),
		).Gap(1),
	}, m.Button(m.ButtonProps{
		ID:      "btn-settings",
		Label:   "View",
		Variant: m.ButtonFlat,
		Compact: true,
		OnClick: func() { setShowSettings(!showSettings) },
	}))

	keyRow := func(k, desc string) m.Node {
		return m.HStack(
			m.Text(k, m.NewStyle().W(9).Bold().FGColor(th.Primary).NoWrapText().Fixed()),
			m.Text(desc, m.NewStyle().FGColor(th.FGSecondary).NoWrapText()),
		)
	}
	keysPopover := m.Popover(m.PopoverProps{
		Open:    showKeys,
		Width:   34,
		Height:  9,
		OnClose: func() { setShowKeys(false) },
		Content: m.VStack(
			m.Heading("Shortcuts"),
			keyRow("Ctrl+K", "Command palette"),
			keyRow("1 – 4", "Switch tabs"),
			keyRow("Enter / I", "Inspect service"),
			keyRow("D", "Deploy / Cancel"),
			keyRow("L / M", "Activity / Theme"),
			keyRow("Q", "Quit"),
		),
	}, m.Button(m.ButtonProps{
		ID:      "btn-keys",
		Label:   "?",
		Variant: m.ButtonFlat,
		Compact: true,
		OnClick: func() { setShowKeys(!showKeys) },
	}))

	var viewBtn m.Node
	if win.W >= 88 {
		viewBtn = settingsPopover
	}
	headerTools := m.HStack(
		viewBtn,
		m.Tooltip(m.TooltipProps{Text: "Command palette (Ctrl+K)"},
			paletteCmd.Button(m.ButtonProps{Label: "Ctrl+K", Variant: m.ButtonFlat, Compact: true})),
		keysPopover,
	).Gap(1).Style(m.NewStyle().Align(m.AlignCenter))

	deployRole := m.RolePrimary
	deployLabel := "Deploy"
	if w.rollout.target >= 0 {
		deployRole = m.RoleWarning
		deployLabel = "Cancel"
	}
	header := m.HStack(
		m.Text("ORBIT", m.NewStyle().Bold().Gradient(th.Primary, th.Secondary).Fixed()),
		scopePill,
		statusBadge,
		m.Spacer(),
		headerTools,
		m.Button(m.ButtonProps{Label: deployLabel, Variant: m.ButtonSolid, Compact: true, Role: deployRole, OnClick: deployCmd.Action}),
	).Gap(1).Style(m.NewStyle().WPct(100).H(1).Fixed().Align(m.AlignCenter))

	// Overview Tab: Spring KPI Strip + Interactive Metric Plot + Sortable Fleet Table.
	releaseStatus := fmt.Sprintf("v%d · %d/%d", current.Version, current.Replicas, current.Replicas)
	releaseRole := m.RoleSuccess
	if w.rollout.target == currentGlobalIdx {
		releaseStatus = fmt.Sprintf("v%d %d/%d", current.Version+1, w.rollout.ready, w.rollout.total)
		releaseRole = m.RoleWarning
	}

	var kpiRow m.Node
	if win.H >= 32 {
		kpiRow = kpiStrip(kpiStripProps{
			Service:       current,
			ReleaseStatus: releaseStatus,
			ReleaseRole:   releaseRole,
		})
	}

	values := m.UseMemo(c, func() []float64 { return seriesFor(current, metric) }, current, metric)
	metricColor := th.Primary
	metricReadout := fmt.Sprintf("%d ms", current.Latency)
	switch metric {
	case metricRPS:
		metricColor = th.Secondary
		metricReadout = fmt.Sprintf("%d req/s", current.RPS)
	case metricErrors:
		metricColor = th.Warning
		metricReadout = fmt.Sprintf("%.2f%%", current.ErrorPct)
	}

	plotHeader := m.HStack(
		m.Heading(current.Name),
		m.RadioGroup(m.RadioGroupProps[metricKind]{
			ID:         "rg-metric",
			Horizontal: true,
			Value:      &metric,
			OnChange:   setMetric,
			Options: []m.Choice[metricKind]{
				{Label: "P95", Value: metricLatency},
				{Label: "RPS", Value: metricRPS},
				{Label: "Err%", Value: metricErrors},
			},
		}),
		m.Spacer(),
		m.Text(metricReadout, m.NewStyle().Bold().FGColor(metricColor).NoWrapText()),
	).Gap(2).Style(m.NewStyle().WPct(100).Align(m.AlignCenter))

	var chartCard m.Node
	if win.H >= 22 {
		chartCard = m.Card(m.CardProps{
			Header:    plotHeader,
			Elevation: 2,
			Rounded:   m.RadiusLG,
			Style:     m.NewStyle().WPct(100).Grow(1).Basis(m.Cells(0)).PadXY(2, 0),
		},
			m.Plot(m.PlotProps{
				Values: values,
				Color:  metricColor,
				Fill:   metricColor.Alpha(0.18),
				Style:  m.NewStyle().WPct(100).Grow(1).Basis(m.Cells(0)),
			}),
		)
	}

	cols := []m.TableColumn[service]{
		{
			Title:   "Service",
			Compare: m.CompareOrdered(func(s service) string { return s.Name }),
			Cell: func(s service, sel bool) m.Node {
				st := m.NewStyle().Truncate()
				if sel {
					st = st.Bold()
				}
				return m.Text(s.Name, st)
			},
		},
		{
			Title:   "Region",
			Width:   12,
			Compare: m.CompareOrdered(func(s service) string { return s.Region }),
			Cell: func(s service, _ bool) m.Node {
				return m.Text(s.Region, m.NewStyle().FGColor(th.FGSecondary).Truncate())
			},
		},
		{
			Title:   "CPU",
			Width:   11,
			Compare: m.CompareOrdered(func(s service) int { return s.CPU }),
			Cell:    func(s service, _ bool) m.Node { return cpuMeter(th, s.CPU) },
		},
		{
			Title:   "P95",
			Width:   7,
			Align:   m.TextRight,
			Compare: m.CompareOrdered(func(s service) int { return s.Latency }),
			Cell:    func(s service, _ bool) m.Node { return m.Textf("%d ms", s.Latency) },
		},
		{
			Title:   "Release",
			Width:   12,
			Compare: m.CompareOrdered(func(s service) int { return s.Version }),
			Cell: func(s service, _ bool) m.Node {
				lbl, ink := fmt.Sprintf("● v%d", s.Version), th.Success
				if w.rollout.target >= 0 && s.Name == w.services[w.rollout.target].Name {
					lbl = fmt.Sprintf("◐ v%d %d/%d", s.Version+1, w.rollout.ready, w.rollout.total)
					ink = th.Warning
				}
				return m.Text(lbl, m.NewStyle().FGColor(ink).NoWrapText().Truncate())
			},
		},
	}

	tableHeight := min(max(1, len(visible))+4, max(6, (win.H-14)/2))
	var fleetTable m.Node
	if len(visible) == 0 {
		fleetTable = m.Card(m.CardProps{
			Elevation: 1,
			Rounded:   m.RadiusLG,
			Style:     m.NewStyle().WPct(100).H(tableHeight).Fixed().Justify(m.JustifyCenter).Align(m.AlignCenter),
		}, m.Text("No matching services", m.NewStyle().FGColor(th.FGSecondary)))
	} else {
		fleetTable = m.Table(m.TableProps[service]{
			ID:         "fleet",
			AutoFocus:  activeTab == "overview",
			Rows:       visible,
			Columns:    cols,
			Selected:   &selectedIdx,
			RowKey:     func(s service) string { return s.Name },
			OnSelect:   func(_ int, s service) { setSelectedName(s.Name) },
			OnActivate: func(_ int, s service) { setSelectedName(s.Name); setOverlay("inspect") },
			Style:      m.NewStyle().WPct(100).H(tableHeight).Fixed(),
		})
	}

	filterBar := m.HStack(
		m.Input(m.InputProps{
			ID:          "fleet-filter",
			Prefix:      "/",
			Value:       &filterText,
			Placeholder: "Filter services, regions, owners…",
			Style:       m.NewStyle().Grow(1),
			OnChange:    setFilterText,
		}),
		m.Text(fmt.Sprintf("%d services", len(visible)), m.NewStyle().FGColor(th.FGSecondary).Fixed()),
	).Gap(2).Style(m.NewStyle().WPct(100).H(1).Fixed().Align(m.AlignCenter))

	overviewTab := m.VStack(kpiRow, chartCard, filterBar, fleetTable).Gap(1).Style(m.NewStyle().WPct(100).HPct(100))

	// Timeline Tab: 1,200 variable-height events with sticky day headers.
	timelineTab := m.Card(m.CardProps{
		Title:     "Operations Timeline",
		Subtitle:  "1,200 events grouped by day",
		Elevation: 2,
		Rounded:   m.RadiusLG,
		Style:     m.NewStyle().WPct(100).HPct(100).PadXY(2, 0),
	},
		m.VirtualViewport(m.VirtualViewportProps[timelineEvent]{
			ID:        "ops-timeline",
			AutoFocus: activeTab == "timeline",
			Items:     timelineData,
			ItemKey:   func(e timelineEvent) string { return e.ID },
			ItemHeight: func(e timelineEvent) int {
				if e.Detail == "" {
					return 1
				}
				return 2
			},
			Group: func(e timelineEvent) string { return e.Day },
			RenderItem: func(e timelineEvent, _ int) m.Node {
				row := m.HStack(
					m.Badge(m.BadgeProps{Label: e.Kind, Role: e.Role}),
					m.Text(e.Summary, m.NewStyle().Bold().Truncate()),
				).Gap(1)
				if e.Detail == "" {
					return row
				}
				return m.VStack(
					row,
					m.Text("  "+e.Detail, m.NewStyle().FGColor(th.FGSecondary).Truncate()),
				)
			},
			Style: m.NewStyle().WPct(100).Grow(1).Basis(m.Cells(0)),
		}),
	)

	// Logs Tab: 50,000+ live-appending lines with follow/select/copy.
	logsTab := m.Card(m.CardProps{
		Title:     fmt.Sprintf("Activity Log (%d lines)", len(w.lines)),
		Subtitle:  "Scroll to pause · Shift+↑/↓ select · Y copy · End resume",
		Elevation: 2,
		Rounded:   m.RadiusLG,
		Style:     m.NewStyle().WPct(100).HPct(100).PadXY(2, 0),
	},
		m.Stream(m.StreamProps{
			ID:        "stream",
			Lines:     w.lines,
			AutoFocus: activeTab == "logs",
			OnCopy: func(text string) {
				n := strings.Count(text, "\n") + 1
				toast.Success("Copied", fmt.Sprintf("%d log line(s) captured", n))
			},
		}),
	)

	tabs := m.Tabs(m.TabsProps{
		ID:          "wb-tabs",
		ActiveID:    &activeTab,
		KeepMounted: true,
		OnChange:    setActiveTab,
		Style:       m.NewStyle().WPct(100).HPct(100),
		Items: []m.TabItem{
			{ID: "overview", Label: "Overview", Content: overviewTab},
			{ID: "timeline", Label: "Timeline", Badge: "1.2k", Content: timelineTab},
			{ID: "logs", Label: "Activity", Badge: fmt.Sprintf("%dk", len(w.lines)/1000), Content: logsTab},
			{ID: "perf", Label: "Engine Perf", Content: perfTabView()},
		},
	})

	// Left Sidebar: Cluster Tree + Selected Service Release Card inside a resizable Dock/SplitPane.
	ready := current.Replicas
	totalRep := current.Replicas
	relLabel := "Serving"
	relVer := fmt.Sprintf("v%d", current.Version)
	if w.rollout.target == currentGlobalIdx {
		ready, totalRep = w.rollout.ready, w.rollout.total
		relLabel = w.rollout.strategy
		relVer = fmt.Sprintf("v%d→v%d", current.Version, current.Version+1)
	}

	sidebar := m.VStack(
		m.Card(m.CardProps{
			Title:     "Clusters",
			Elevation: 2,
			Rounded:   m.RadiusLG,
			Style:     m.NewStyle().WPct(100).Grow(1).Basis(m.Cells(0)).PadXY(1, 0),
		},
			m.Tree(m.TreeProps{
				ID:         "cluster-tree",
				Roots:      clusterTree,
				SelectedID: &scopeID,
				OnSelect:   func(n m.TreeNode) { setScopeID(n.ID) },
			}),
		),
		m.Card(m.CardProps{
			Title:     current.Name,
			Subtitle:  current.Region + " · " + current.Owner,
			Elevation: 2,
			Rounded:   m.RadiusLG,
			Style:     m.NewStyle().WPct(100).H(9).Fixed().PadXY(1, 0),
		},
			m.HStack(m.Text(relLabel, m.NewStyle().FGColor(th.FGSecondary)), m.Spacer(), m.Heading(relVer)),
			m.Progress(m.ProgressProps{Value: float64(ready) / float64(max(1, totalRep)), ShowPercent: true, Role: releaseRole}),
			m.HStack(
				inspectCmd.Button(m.ButtonProps{Label: "Inspect", Variant: m.ButtonFlat, Compact: true, Style: m.NewStyle().Grow(1).Basis(m.Cells(0))}),
				deployCmd.Button(m.ButtonProps{Label: deployLabel, Variant: m.ButtonSolid, Compact: true, Role: deployRole, Style: m.NewStyle().Grow(1).Basis(m.Cells(0))}),
			).Gap(1),
		),
	).Gap(1).Style(m.NewStyle().WPct(100).HPct(100))

	var workspaceNode m.Node = tabs
	if win.W >= 102 {
		workspaceNode = m.Dock(m.DockProps{
			Ratios:   splitRatios,
			OnChange: setSplitRatios,
			Style:    m.NewStyle().WPct(100).HPct(100),
		},
			m.SplitPane(m.SplitPaneProps{
				ID:           "wb-main",
				DefaultRatio: 0.23,
				MinFirst:     24,
				MinSecond:    64,
				Style:        m.NewStyle().WPct(100).HPct(100),
			}, sidebar, tabs),
		)
	}

	confirmRollout := func() {
		closeOverlay()
		update(func(prev workspace) workspace { return prev.start(currentGlobalIdx, deployReplicas, deployStrategy) })
		toast.Info("Rollout Started", fmt.Sprintf("%s v%d (%s, %d replicas)", current.Name, current.Version+1, deployStrategy, deployReplicas))
	}

	return m.VStack(
		m.Window(m.WindowProps{
			Title:    winTitle,
			HasTitle: true,
			Status:   winStatus,
			Progress: winProg,
		}),
		header,
		m.Box(m.Props{Style: m.NewStyle().WPct(100).Grow(1).Basis(m.Cells(0)).Clip()}, workspaceNode),
		m.CommandPalette(m.CommandPaletteProps{
			ID:       "wb-palette",
			Open:     overlay == "commands",
			Commands: paletteActions,
			OnClose:  closeOverlay,
		}),
		m.Drawer(m.DrawerProps{
			ID:      "wb-drawer",
			Open:    overlay == "inspect",
			Side:    m.DrawerRight,
			Size:    44,
			Title:   "Service Inspector",
			OnClose: closeOverlay,
		},
			m.Inspector(m.InspectorProps{
				Value:     current,
				Label:     current.Name,
				AutoFocus: true,
			}),
		),
		m.Dialog(m.DialogProps{
			ID:       "wb-deploy",
			Open:     overlay == "deploy",
			Title:    fmt.Sprintf("Deploy %s v%d?", current.Name, current.Version+1),
			Subtitle: fmt.Sprintf("Cluster %s · Region %s", current.Cluster, current.Region),
			OnClose:  closeOverlay,
			Footer: m.HStack(
				m.Button(m.ButtonProps{Label: "Cancel", Variant: m.ButtonText, OnClick: closeOverlay, AutoFocus: true}),
				m.Button(m.ButtonProps{Label: "Start rollout", Compact: true, Variant: m.ButtonSolid, Role: m.RolePrimary, OnClick: confirmRollout}),
			).Gap(1),
		},
			m.VStack(
				m.Text("Replaces one replica per second.", m.NewStyle().FGColor(th.FGSecondary)),
				m.HStack(
					m.Text("Strategy", m.NewStyle().FGColor(th.FGSecondary).Fixed()),
					m.RadioGroup(m.RadioGroupProps[string]{
						Horizontal: true,
						Value:      &deployStrategy,
						OnChange:   setDeployStrategy,
						Options: []m.Choice[string]{
							{Label: "Rolling", Value: "Rolling"},
							{Label: "Canary", Value: "Canary"},
							{Label: "Blue/Green", Value: "Blue/Green"},
						},
					}),
				).Gap(2).Style(m.NewStyle().Align(m.AlignCenter)),
				m.HStack(
					m.Text("Replicas", m.NewStyle().FGColor(th.FGSecondary).Fixed()),
					m.RadioGroup(m.RadioGroupProps[int]{
						Horizontal: true,
						Value:      &deployReplicas,
						OnChange:   setDeployReplicas,
						Options: []m.Choice[int]{
							{Label: "4", Value: 4},
							{Label: "6", Value: 6},
							{Label: "8", Value: 8},
						},
					}),
				).Gap(2).Style(m.NewStyle().Align(m.AlignCenter)),
			).Gap(1),
		),
	).Gap(1).Style(m.NewStyle().WPct(100).HPct(100).PadXY(2, 0))
})

var workbench = m.View(func(c *m.Ctx) m.Node {
	mode, setMode := m.UseState(c, m.ModeDark)
	density, setDensity := m.UseState(c, m.DensityComfortable)
	bg, text := m.Hex("#151820"), m.Hex("#ECEFF4")
	if mode == m.ModeLight {
		bg, text = m.Hex("#ECF0F6"), m.Hex("#1D222C")
	}
	return m.ThemeProvider(m.ThemeProviderProps{
		Mode:         &mode,
		OnModeChange: setMode,
		Density:      density,
		Background:   bg,
		Text:         text,
	}, m.ToastProvider(m.ToastProviderProps{Top: true},
		workbenchBody(wbProps{density: density, setDensity: setDensity}),
	))
})

func main() {
	if err := m.Run(workbench(), m.WithFPS(60), m.WithFrameStats(perf.Record)); err != nil && !errors.Is(err, m.ErrInterrupted) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
