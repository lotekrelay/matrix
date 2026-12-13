// Workbench uses fixture data. All actions run locally.
package main

import (
	"errors"
	"fmt"
	"math"
	"os"
	"slices"

	m "github.com/nickheyer/matrix"
)

type service struct {
	Name, Region string
	CPU, Latency int
	Status       string
}

var fleet = []service{
	{"edge-gateway", "us-west", 18, 42, "Healthy"},
	{"checkout", "us-east", 62, 86, "Healthy"},
	{"inventory", "eu-central", 34, 113, "Healthy"},
	{"search", "ap-northeast", 79, 196, "Scaling"},
	{"ledger", "us-west", 11, 65, "Healthy"},
	{"events", "eu-west", 47, 98, "Healthy"},
}

var events = func() []string {
	lines := make([]string, 50000)
	actions := []string{"cache warm", "sync done", "new replica", "ready", "probe ok"}
	for i := range lines {
		lines[i] = fmt.Sprintf("%05d   %-13s %s", i, fleet[i%len(fleet)].Name, actions[i%len(actions)])
	}
	return lines
}()

func samples(s service) []float64 {
	values := make([]float64, 100)
	for i := range values {
		t := float64(i - 99)
		values[i] = float64(s.Latency) * (1 + .09*math.Sin(t/5) + .04*math.Sin(t*.89) + .025*math.Sin(t*2.6) + .46*math.Exp(-math.Pow((t+35)/4, 2)))
	}
	return values
}

func services(th m.Theme, current service, narrow bool, selectService, inspect func(service)) m.Node {
	cols := []m.TableColumn[service]{
		{Title: "Service", Render: func(s service) string { return s.Name }},
		{Title: "Region", Width: 14, Render: func(s service) string { return s.Region }},
		{Title: "CPU", Width: 6, Render: func(s service) string { return fmt.Sprintf("%d%%", s.CPU) }},
		{Title: "P95", Width: 8, Render: func(s service) string { return fmt.Sprintf("%d ms", s.Latency) }},
		{Title: "Status", Width: 10, Cell: func(s service, _ bool) m.Node {
			fg := th.Success
			if s.Status == "Scaling" {
				fg = th.Warning
			}
			return m.Text("● "+s.Status, m.NewStyle().FGColor(fg))
		}},
	}
	if narrow {
		cols = []m.TableColumn[service]{cols[0], cols[3], cols[4]}
	}
	return m.Table(m.TableProps[service]{Rows: fleet, Columns: cols, Selected: slices.Index(fleet, current), Controlled: true, AutoFocus: true, ID: "fleet",
		RowKey:   func(s service) string { return s.Name },
		OnSelect: func(_ int, s service) { selectService(s) }, OnActivate: func(_ int, s service) { inspect(s) },
		Style: m.NewStyle().H(len(fleet) + 4).Fixed()})
}

var workbenchBody = m.View(func(c *m.Ctx) m.Node {
	app, tc, toast := m.UseApp(c), m.UseThemeControls(c), m.UseToast(c)
	th, win := tc.Theme, m.UseWindowSize(c)
	current, selectService := m.UseState(c, fleet[0])
	overlay, open := m.UseState(c, "")
	logs, showLogs := m.UseState(c, false)
	closePanel := func() { open("") }
	palette := m.Command("palette", "Commands", func() { open("commands") }, "ctrl+k")
	deploy := m.Command("deploy", "Deploy", func() { open("deploy") }, "d")
	actions := []m.CommandItem{
		m.Command("inspect", "Inspect", func() { open("inspect") }, "i"),
		m.Command("log", "Logs", func() { showLogs(!logs) }, "l"),
		deploy, m.Command("theme", "Theme", tc.ToggleMode, "m"), m.Command("quit", "Quit", app.Quit, "q"),
	}
	bindings := m.UseCommands(c, append([]m.CommandItem{palette}, actions...)...)
	values := m.UseMemo(c, func() []float64 { return samples(current) }, current)
	muted := m.NewStyle().FGColor(th.FGSecondary).Truncate()
	wide := win.W >= 114
	compact := win.W < 72
	var subtitle, primary m.Node
	if !compact {
		subtitle = m.Text("Production   /   6 services", muted)
		primary = deploy.Button(m.ButtonProps{Variant: m.ButtonSolid, Role: m.RolePrimary, Compact: true})
	}
	header := m.HStack(m.Text("◈  ORBIT", m.NewStyle().Bold().FGColor(th.Primary)), subtitle,
		m.Spacer(), palette.Button(m.ButtonProps{Compact: true, Variant: m.ButtonText}), primary).Gap(2).Style(m.NewStyle().H(1).Fixed().Align(m.AlignCenter))
	table := services(th, current, compact, selectService, func(s service) { selectService(s); open("inspect") })
	var chart m.Node = m.VStack(m.HStack(m.Heading(current.Name), m.Text("P95 latency", muted), m.Text(fmt.Sprintf("%d ms", current.Latency), m.NewStyle().FGColor(th.Primary).Bold())).Gap(2),
		m.Plot(m.PlotProps{Values: values, Fill: th.Primary.Alpha(.16), Style: m.NewStyle().Grow(1)}),
		m.HStack(m.Text("− 1 hour", muted), m.Text("now", muted)).Style(m.NewStyle().Justify(m.JustifySpaceBetween)),
	).Style(m.NewStyle().Grow(1).PadXY(2, 0))
	if win.H < 21 {
		chart = nil
	}
	var content m.Node = m.VStack(chart, table).Gap(1).Style(m.NewStyle().Grow(1))
	feed := m.Card(m.CardProps{Title: "Activity", Subtitle: "50,000 sample events", Style: m.NewStyle().HPct(100).WPct(100)},
		m.Stream(m.StreamProps{Lines: events, ID: "stream"}))
	if logs {
		content = feed
	} else if wide {
		content = m.Dock(m.DockProps{Root: m.DockPane{ID: "panels", Ratio: .64, MinFirst: 68, MinSecond: 43, First: &m.DockPane{Content: content}, Second: &m.DockPane{Content: feed}}})
	}
	if compact {
		bindings = bindings[:3]
	}
	return m.VStack(header, m.Box(m.Props{Style: m.NewStyle().Grow(1).Clip()}, content), m.HelpBar(bindings),
		m.CommandPalette(m.CommandPaletteProps{Open: overlay == "commands", Commands: actions, OnClose: closePanel}),
		m.Drawer(m.DrawerProps{Open: overlay == "inspect", Side: m.DrawerRight, Title: "Service details", OnClose: closePanel}, m.Inspector(m.InspectorProps{Value: current, Label: current.Name, AutoFocus: true})),
		m.Dialog(m.DialogProps{Open: overlay == "deploy", Title: "Simulate a deployment?", OnClose: closePanel,
			Footer: m.HStack(m.Button(m.ButtonProps{Label: "Cancel", OnClick: closePanel, AutoFocus: true}), m.Button(m.ButtonProps{Label: "Simulate", Variant: m.ButtonSolid, OnClick: func() {
				closePanel()
				toast.Success("Simulation complete", current.Name+" is ready")
			}})).Gap(1)}, m.Text("Preview a rollout for "+current.Name+" in "+current.Region+".")),
	).Gap(1).Style(m.NewStyle().WPct(100).HPct(100).PadXY(2, 1))
})

func workbench() m.Node {
	return m.ThemeProvider(m.ThemeProviderProps{}, m.ToastProvider(m.ToastViewportProps{}, workbenchBody()))
}

func main() {
	if err := m.Run(workbench()); err != nil && !errors.Is(err, m.ErrInterrupted) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
