package guide

import (
	"slices"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Tab labels used when an example's sections are arranged into tabs.
const (
	partRead    = "Read"
	partPreview = "Preview"
	partCode    = "Code"
	partPicture = "Picture"
)

type exampleProps struct {
	example  *example
	prose    element.Node
	cover    element.Node               // Replaces prose and code on cover pages.
	aside    element.Node               // Replaces the behavior panel below the preview.
	scroll   state.Binding[style.Point] // Preserved across example switches on the same page.
	fit      fit
	part     state.Binding[string] // Active tab ID in stacked or tabbed layouts.
	whole    bool
	behavior bool
}

// Flex weights and minimum heights for multi-pane example layouts.
const (
	readShare, liveShare      = 3, 2 // Side-by-side split between reading column and preview column.
	stageShare, watchedShare  = 2, 1 // Vertical split between preview card and behavior card.
	watchedLeast, stageLeast  = 11, 8
	stackedLive, stackedWatch = 3, 2
	readRows, liveRows        = 2, 3 // Vertical split in stacked layout.
)

// exampleView lays out an example's prose, source code, live preview, and
// behavior log according to props.fit. In wide viewports, prose and code scroll
// together beside fixed preview and behavior cards; narrower viewports stack or
// collapse sections into tabs.
var exampleView = component.New(func(c *state.Ctx, props exampleProps) element.Node {
	x := props.example
	log := state.UseMemo(c, func() *state.Store[behavior] { return state.NewStore(behavior{}) }, state.OnMount)

	grows := func(share float64, least int) component.Props {
		return component.Props{
			FlexGrow: share, FlexBasis: style.Zero, MinWidth: style.Zero, MinHeight: style.Cells(least),
		}
	}
	stage := func(share float64) element.Node {
		return component.Col(grows(share, stageLeast),
			panel(panelProps{id: "guide-stage", title: "Preview"}, previewView(previewProps{node: x.Preview, log: log}).Memo()))
	}
	watched := func(share float64) element.Node {
		if props.aside != nil {
			return component.Col(grows(share, watchedLeast), panel(panelProps{id: "guide-aside"}, props.aside))
		}
		if !props.behavior {
			return nil
		}
		return component.Col(grows(share, watchedLeast),
			panel(panelProps{id: "guide-watched", title: "Behavior", actions: renderCount(renderProps{log: log})},
				behaviorView(behaviorProps{log: log})))
	}
	read := component.Panel{Label: partRead, Content: reading(props.scroll, props.prose)}
	listing := component.Panel{Label: partCode, Badge: x.File, Content: codeView(codeProps{example: x, whole: props.whole})}

	if props.cover != nil {
		return covered(props.fit, props.part, props.cover, stage, watched)
	}
	switch {
	case props.fit == fitBeside:
		text := reading(props.scroll, props.prose, codeWell(codeProps{example: x, whole: props.whole}))
		if x.Preview == nil {
			return text
		}
		// Use a borderless draggable split so readers can resize the preview without
		// resizing the terminal. SplitPane takes 1 cell for the handle, so add the
		// remaining gap on the right side.
		return component.SplitPane(component.SplitPaneProps{
			ID: "guide-split-example", Label: "Text and preview", Material: style.Plain,
			Ratio:    state.Default(float64(readShare) / (readShare + liveShare)),
			MinFirst: 30, MinSecond: 30, FlexGrow: 1, FlexBasis: style.Zero, MinHeight: style.Zero,
		},
			text,
			component.Col(component.Props{
				Gap: 1, FlexGrow: 1, FlexBasis: style.Zero, MinWidth: style.Zero, MinHeight: style.Zero,
				Padding: style.Edges{Left: partGap - 1},
			}, stage(stageShare), watched(watchedShare)),
		)
	case x.Preview == nil:
		return parts(props.part, read, listing)
	case props.fit == fitStacked:
		return component.Col(component.Props{
			Gap: 1, FlexGrow: 1, FlexBasis: style.Zero, MinWidth: style.Zero, MinHeight: style.Zero,
		},
			// Favor the live preview over the scrollable prose/code tabs.
			component.Col(grows(readRows, 6), parts(props.part, read, listing)),
			component.Row(component.Props{
				Gap: partGap, FlexGrow: liveRows, FlexBasis: style.Zero, MinWidth: style.Zero, MinHeight: style.Zero,
			}, stage(stackedLive), watched(stackedWatch)),
		)
	}
	// Keep the behavior log compact so the preview keeps most of the tab height.
	var below element.Node
	if props.behavior {
		below = component.Col(component.Props{Height: 7, FlexShrink: style.Off},
			component.Divider(component.Props{}), behaviorView(behaviorProps{log: log}))
	}
	live := component.Col(component.Props{FlexGrow: 1, FlexBasis: style.Zero, MinHeight: style.Zero},
		previewView(previewProps{node: x.Preview, log: log}).Memo(), below)
	return parts(props.part, read, component.Panel{Label: partPreview, Content: live}, listing)
})

// covered arranges a cover page, placing the cover graphic where prose and code
// normally sit while keeping the preview proportions consistent with other pages.
func covered(
	fit fit, part state.Binding[string], picture element.Node, stage, watched func(share float64) element.Node,
) element.Node {
	fills := component.Props{FlexGrow: 1, FlexBasis: style.Zero, MinWidth: style.Zero, MinHeight: style.Zero}
	switch fit {
	case fitBeside:
		// Match the reading column's right padding so the gap to the preview stays uniform.
		beside := fills
		beside.Padding = style.Edges{Right: 2}
		return component.SplitPane(component.SplitPaneProps{
			ID: "guide-split-example", Label: "Picture and preview", Material: style.Plain,
			Ratio:    state.Default(float64(readShare) / (readShare + liveShare)),
			MinFirst: 30, MinSecond: 30, FlexGrow: 1, FlexBasis: style.Zero, MinHeight: style.Zero,
		},
			component.Col(beside, picture),
			component.Col(component.Props{
				Gap: 1, FlexGrow: 1, FlexBasis: style.Zero, MinWidth: style.Zero, MinHeight: style.Zero,
				Padding: style.Edges{Left: partGap - 1},
			}, stage(stageShare), watched(watchedShare)),
		)
	case fitStacked:
		above := fills
		above.FlexGrow = readRows
		return component.Col(component.Props{
			Gap: 1, FlexGrow: 1, FlexBasis: style.Zero, MinWidth: style.Zero, MinHeight: style.Zero,
		},
			component.Col(above, picture),
			component.Row(component.Props{
				Gap: partGap, FlexGrow: liveRows, FlexBasis: style.Zero, MinWidth: style.Zero, MinHeight: style.Zero,
			}, stage(stackedLive), watched(stackedWatch)),
		)
	}
	return parts(part,
		component.Panel{Label: partPreview, Content: component.Col(fills, stage(1))},
		component.Panel{Label: partPicture, Content: component.Col(fills, picture)})
}

// parts renders panels in a tab bar while keeping inactive tabs mounted to
// preserve their scroll and component state.
func parts(shown state.Binding[string], panels ...component.Panel) element.Node {
	return component.Tabs(component.TabsProps{
		Label: "Parts", Selected: shown, KeepMounted: true, FlexGrow: 1, FlexBasis: style.Zero, MinHeight: style.Zero,
		Panels: panels,
	})
}

type previewProps struct {
	node element.Node
	log  *state.Store[behavior]
}

// previewView mounts an example inside an error boundary, suspense boundary,
// profiler, and capture-phase event logger.
var previewView = component.New(func(c *state.Ctx, props previewProps) element.Node {
	return component.Box(component.Props{
		ID: "guide-preview", FlexGrow: 1, FlexBasis: style.Zero, MinHeight: style.Zero,
		Overflow: style.OverflowScroll, Listeners: listenIn(props.log),
	},
		element.ErrorBoundary(element.ErrorBoundaryProps{Fallback: failed},
			element.Suspense(component.Spinner(component.SpinnerProps{Label: "Loading"}),
				element.Profiler(element.ProfilerProps{
					ID: "preview",
					OnRender: func(p element.Profile) {
						props.log.Update(func(b behavior) behavior { return b.rendered(p) })
					},
				}, props.node),
			),
		),
	)
})

// failed renders the error boundary fallback when an example panics.
func failed(err error, _ element.ErrorInfo, reset func()) element.Node {
	return component.Card(component.CardProps{
		Title: "This example has failed", Tone: style.Danger,
		Actions: component.Button(component.ButtonProps{
			Label: "Restart", OnClick: func(*event.MouseEvent) { reset() },
		}),
	}, component.Text(err.Error()))
}

type codeActionsProps struct {
	whole bool // Show the complete source file instead of only extracted declarations.
}

// codeActions renders icon buttons in the code panel header to toggle full-file
// view and copy the displayed source.
var codeActions = component.New(func(c *state.Ctx, props codeActionsProps) element.Node {
	all := state.Use(c, component.Commands)
	button := func(id string, icon component.Icon, on bool) element.Node {
		at := slices.IndexFunc(all, func(k component.Command) bool { return k.ID == id })
		if at < 0 {
			return nil
		}
		k := all[at]
		return component.Button(component.ButtonProps{
			Icon: icon, Tooltip: k.Label, Shortcut: k.Keys[0], OnClick: func(*event.MouseEvent) { k.Run() },
			Material: style.Plain, Height: 3, TabIndex: -1, State: style.Selected.If(on),
		})
	}
	return component.Row(component.Props{FlexShrink: style.Off},
		button(wholeID, "⤢", props.whole), button(copyID, "❐", false))
})

type codeProps struct {
	example *example
	whole   bool
}

// block renders the example's Go source in a sunken code block with horizontal
// scrolling and sticky line numbers.
func (p codeProps) block(theme style.Theme) element.Node {
	well, _, _ := theme.Paint(style.Surface{Material: style.Panel, Elevation: -1}, 0)
	return component.CodeBlock(component.CodeBlockProps{
		Label: p.example.File, Focusable: true, Overflow: style.OverflowScroll, Padding: style.All(0),
		Code: p.example.source(p.whole), Language: "go", LineNumbers: true,
		Header: element.Fragment(), // The enclosing panel header already displays the file name.
		// Match the well background so line numbers mask scrolled code cleanly.
		Material: style.Plain, BG: well, FlexShrink: style.Off,
	})
}

// codeWell renders the example's source inline within the scrolling reading
// column, sized to fit all lines without an inner vertical scrollbar.
var codeWell = component.New(func(c *state.Ctx, props codeProps) element.Node {
	theme := state.Use(c, app.Theme)
	return panel(panelProps{
		id: "guide-code", title: props.example.File, sunk: true, fixed: true,
		actions: codeActions(codeActionsProps{whole: props.whole}),
	}, props.block(theme))
})

// codeView renders the example's source inside its own scrollable tab panel.
var codeView = component.New(func(c *state.Ctx, props codeProps) element.Node {
	theme := state.Use(c, app.Theme)
	return panel(panelProps{sunk: true, actions: codeActions(codeActionsProps{whole: props.whole})},
		component.ScrollView(component.ScrollViewProps{ID: "guide-code", Label: "Code", TabIndex: -1},
			props.block(theme)))
})
