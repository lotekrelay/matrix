package main

import (
	"cmp"
	"fmt"
	"os"
	"time"

	"github.com/nickheyer/matrix"
)

type serviceRow struct {
	Name    string
	Region  string
	CPU     int
	Latency int
	Status  string
}

var servicesData = []serviceRow{
	{Name: "edge-gateway", Region: "us-west", CPU: 18, Latency: 4, Status: "healthy"},
	{Name: "fiber-scheduler", Region: "us-east", CPU: 62, Latency: 9, Status: "healthy"},
	{Name: "oklch-shader", Region: "eu-central", CPU: 34, Latency: 12, Status: "healthy"},
	{Name: "kitty-compositor", Region: "ap-northeast", CPU: 79, Latency: 19, Status: "scaling"},
	{Name: "audit-ingestor", Region: "us-west", CPU: 11, Latency: 6, Status: "healthy"},
	{Name: "telemetry-bus", Region: "eu-west", CPU: 47, Latency: 14, Status: "healthy"},
}

var logStream = func() []string {
	out := make([]string, 50_000)
	levels := []string{"INFO", "INFO", "DEBUG", "WARN", "OK"}
	for i := range out {
		lvl := levels[i%len(levels)]
		out[i] = fmt.Sprintf("[%05d] %-5s  commit=%04x  lane=sync  damage_cells=%d", i, lvl, (i*2654435761)&0xffff, (i*7)%32)
	}
	return out
}()

var workbenchBody = matrix.View(func(c *matrix.Ctx) matrix.Node {
	app := matrix.UseApp(c)
	tc := matrix.UseThemeControls(c)
	th := tc.Theme
	toast := matrix.UseToast(c)

	activeTab, setActiveTab := matrix.UseState(c, "services")
	selectedNode, setSelectedNode := matrix.UseState(c, "prod-cluster")
	showPalette, setShowPalette := matrix.UseState(c, false)
	showDialog, setShowDialog := matrix.UseState(c, false)
	showDrawer, setShowDrawer := matrix.UseState(c, false)

	keys := matrix.UseKeyMap(c,
		matrix.NewBinding("ctrl+k").WithHelp("ctrl+k", "command palette").WithAction(func() {
			setShowPalette(true)
		}),
		matrix.NewBinding("alt+i").WithHelp("alt+i", "inspector drawer").WithAction(func() {
			setShowDrawer(!showDrawer)
		}),
		matrix.NewBinding("alt+d").WithHelp("alt+d", "deploy dialog").WithAction(func() {
			setShowDialog(true)
		}),
		matrix.NewBinding("alt+m").WithHelp("alt+m", "toggle theme").WithAction(tc.ToggleMode),
		matrix.NewBinding("q").WithHelp("q", "quit").WithAction(app.Quit),
	)

	sidebar := matrix.Card(matrix.CardProps{
		Title:     "Clusters",
		Elevation: 1,
		Style:     matrix.NewStyle().WPct(100).HPct(100),
	},
		matrix.Tree(matrix.TreeProps{
			ID:         "cluster-tree",
			SelectedID: selectedNode,
			OnSelect: func(n matrix.TreeNode) {
				setSelectedNode(n.ID)
				toast.Info("Cluster Selected", n.Label)
			},
			Roots: []matrix.TreeNode{
				{
					ID:       "prod-cluster",
					Label:    "production",
					Expanded: true,
					Children: []matrix.TreeNode{
						{ID: "us-west", Label: "us-west-1"},
						{ID: "us-east", Label: "us-east-1"},
						{ID: "eu-central", Label: "eu-central-1"},
					},
				},
				{
					ID:       "staging-cluster",
					Label:    "staging",
					Expanded: true,
					Children: []matrix.TreeNode{
						{ID: "stg-canary", Label: "canary-v2"},
					},
				},
			},
		}),
	)

	mainTabs := matrix.Tabs(matrix.TabsProps{
		ID:          "wb-tabs",
		ActiveID:    activeTab,
		KeepMounted: true,
		OnChange:    setActiveTab,
		Style:       matrix.NewStyle().WPct(100).HPct(100),
		Items: []matrix.TabItem{
			{
				ID:    "services",
				Label: "Services",
				Content: matrix.Table(matrix.TableProps[serviceRow]{
					ID:        "svc-table",
					AutoFocus: true,
					Style:     matrix.NewStyle().WPct(100).Grow(1),
					Rows:      servicesData,
					Columns: []matrix.TableColumn[serviceRow]{
						{
							Title:   "Service",
							Width:   20,
							Render:  func(r serviceRow) string { return r.Name },
							Compare: func(a, b serviceRow) int { return cmp.Compare(a.Name, b.Name) },
						},
						{
							Title:   "Region",
							Width:   14,
							Render:  func(r serviceRow) string { return r.Region },
							Compare: func(a, b serviceRow) int { return cmp.Compare(a.Region, b.Region) },
						},
						{
							Title:   "CPU",
							Width:   8,
							Align:   matrix.TextRight,
							Render:  func(r serviceRow) string { return fmt.Sprintf("%d%%", r.CPU) },
							Compare: func(a, b serviceRow) int { return cmp.Compare(a.CPU, b.CPU) },
						},
						{
							Title:   "p99",
							Width:   8,
							Align:   matrix.TextRight,
							Render:  func(r serviceRow) string { return fmt.Sprintf("%dms", r.Latency) },
							Compare: func(a, b serviceRow) int { return cmp.Compare(a.Latency, b.Latency) },
						},
						{
							Title:  "State",
							Width:  12,
							Render: func(r serviceRow) string { return r.Status },
						},
					},
					OnActivate: func(_ int, r serviceRow) {
						toast.Success("Inspecting "+r.Name, fmt.Sprintf("Region %s • CPU %d%%", r.Region, r.CPU))
					},
				}),
			},
			{
				ID:    "logs",
				Label: "50k Virtual Logs",
				Content: matrix.VirtualList(matrix.VirtualListProps[string]{
					ID:    "virtual-logs",
					Items: logStream,
					Style: matrix.NewStyle().WPct(100).Grow(1),
				}),
			},
			{
				ID:    "architecture",
				Label: "Diagnostics",
				Content: matrix.Accordion(matrix.AccordionProps{
					Multiple: true,
					Items: []matrix.AccordionItem{
						{
							ID:       "react19",
							Title:    "React 19 Concurrent Fiber & <Activity>",
							Expanded: true,
							Content:  matrix.Text("Inactive tabs stay mounted offscreen with preserved scroll & selection state at zero layout/paint cost."),
						},
						{
							ID:       "damage",
							Title:    "Lossless Sub-Region Damage Compositor",
							Expanded: true,
							Content:  matrix.Text("Modals, drawers, toasts, and tooltips composite in z-ordered portals with exact cell occlusion tracking."),
						},
					},
				}),
			},
		},
	})

	commands := []matrix.CommandItem{
		{
			ID:       "tab-svc",
			Title:    "Switch to Services Table",
			Category: "View",
			Action:   func() { setActiveTab("services") },
		},
		{
			ID:       "tab-logs",
			Title:    "Switch to 50,000-Row Virtual Logs",
			Category: "View",
			Action:   func() { setActiveTab("logs") },
		},
		{
			ID:       "deploy",
			Title:    "Trigger Production Rollout",
			Category: "Ops",
			Shortcut: "Alt+D",
			Action:   func() { setShowDialog(true) },
		},
		{
			ID:       "drawer",
			Title:    "Open Telemetry Inspector Drawer",
			Category: "Ops",
			Shortcut: "Alt+I",
			Action:   func() { setShowDrawer(true) },
		},
		{
			ID:       "theme",
			Title:    "Toggle Light / Dark Perceptual Theme",
			Category: "Theme",
			Shortcut: "Alt+M",
			Action:   tc.ToggleMode,
		},
		{
			ID:       "light",
			Title:    "Rotate Directional Light Source",
			Category: "Theme",
			Action:   tc.CycleLight,
		},
	}

	return matrix.Col(matrix.Props{
		Style: matrix.NewStyle().WPct(100).HPct(100).PadXY(1, 0).GapAll(1),
	},
		matrix.Window(matrix.WindowProps{
			Title:    "Matrix Operations Workbench",
			HasTitle: true,
		}),
		matrix.Row(matrix.Props{
			Style: matrix.NewStyle().WPct(100).Justify(matrix.JustifySpaceBetween).Align(matrix.AlignCenter),
		},
			matrix.Row(matrix.Props{Style: matrix.NewStyle().GapAll(2).Align(matrix.AlignCenter)},
				matrix.Tooltip(matrix.TooltipProps{
					Text:  "Pure VDOM Desktop-Class Terminal Workbench",
					Delay: 150 * time.Millisecond,
				}, matrix.Text("MATRIX WORKBENCH", matrix.NewStyle().Bold().FGColor(th.Primary))),
				matrix.Badge(matrix.BadgeProps{Label: selectedNode, Role: matrix.RolePrimary}),
			),
			matrix.Row(matrix.Props{Style: matrix.NewStyle().GapAll(1)},
				matrix.Button(matrix.ButtonProps{
					ID:      "btn-palette",
					Label:   "⌘ Commands (Ctrl+K)",
					Flat:    true,
					OnClick: func() { setShowPalette(true) },
				}),
				matrix.Button(matrix.ButtonProps{
					ID:      "btn-deploy",
					Label:   "Deploy",
					Role:    matrix.RolePrimary,
					OnClick: func() { setShowDialog(true) },
				}),
			),
		),
		matrix.SplitPane(matrix.SplitPaneProps{
			ID:           "wb-split",
			InitialRatio: 0.26,
			MinFirst:     20,
			MinSecond:    36,
			Style:        matrix.NewStyle().WPct(100).Grow(1),
			First:        sidebar,
			Second:       mainTabs,
		}),
		matrix.HelpBar(keys),
		matrix.Dialog(matrix.DialogProps{
			ID:       "deploy-dialog",
			Open:     showDialog,
			Title:    "Confirm Production Rollout",
			Subtitle: "Cluster: " + selectedNode,
			OnClose:  func() { setShowDialog(false) },
			Footer: matrix.Row(matrix.Props{Style: matrix.NewStyle().GapAll(2).Justify(matrix.JustifyEnd)},
				matrix.Button(matrix.ButtonProps{
					ID:      "dlg-cancel",
					Label:   "Cancel",
					Flat:    true,
					OnClick: func() { setShowDialog(false) },
				}),
				matrix.Button(matrix.ButtonProps{
					ID:        "dlg-confirm",
					Label:     "Roll Out Now",
					Role:      matrix.RoleSuccess,
					AutoFocus: true,
					OnClick: func() {
						setShowDialog(false)
						toast.Success("Rollout Started", "Deploying v2.4 to "+selectedNode)
					},
				}),
			),
		},
			matrix.Text("Zero-downtime blue/green rollout will update 6 services across "+selectedNode+"."),
		),
		matrix.Drawer(matrix.DrawerProps{
			ID:      "inspector-drawer",
			Open:    showDrawer,
			Side:    matrix.DrawerRight,
			Title:   "Cluster Telemetry",
			OnClose: func() { setShowDrawer(false) },
		},
			matrix.Text("Active target: "+selectedNode, matrix.NewStyle().Bold()),
			matrix.Progress(matrix.ProgressProps{Value: 0.74, ShowPercent: true, Role: matrix.RoleSuccess}),
			matrix.Text("Frame budget: 16.6ms (60 FPS locked)", matrix.NewStyle().FGColor(th.FGSecondary)),
		),
		matrix.CommandPalette(matrix.CommandPaletteProps{
			ID:       "wb-palette",
			Open:     showPalette,
			Commands: commands,
			OnClose:  func() { setShowPalette(false) },
		}),
	)
})

func main() {
	root := matrix.ThemeProvider(
		matrix.ThemeProviderProps{SyncRoot: true},
		matrix.ToastProvider(matrix.ToastViewportProps{}, workbenchBody()),
	)
	if err := matrix.Run(root); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
