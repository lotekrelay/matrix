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

// The parts of an example that are tabs, by the ID of the tab.
const (
	partRead    = "Read"
	partPreview = "Preview"
	partCode    = "Code"
	partPicture = "Picture"
)

type exampleProps struct {
	example  *example
	prose    element.Node               // The text of the page.
	cover    element.Node               // The picture of a cover, which shows in place of the text and the code.
	aside    element.Node               // What shows below the preview in place of the behavior.
	scroll   state.Binding[style.Point] // How far the reader is in it, which stays from one example to the next.
	fit      fit
	part     state.Binding[string] // The tab that shows, where parts are tabs.
	whole    bool
	behavior bool
}

// Shares of the room beside each other and above each other, where there is room for all parts of an example.
const (
	readShare, liveShare      = 3, 2 // What there is to read, and the example as it runs.
	stageShare, watchedShare  = 2, 1 // The example, and what happens in it.
	watchedLeast, stageLeast  = 11, 8
	stackedLive, stackedWatch = 3, 2
	readRows, liveRows        = 2, 3 // Where the example is below what there is to read.
)

// exampleView shows an example as a page of documentation does. What there is to read is on the page itself, the text
// and below it the code in a well, and scrolls as one. The example runs in a card beside that, which stays where it is,
// with what happens in it in a card below. Where there is too little room for that, the parts are tabs.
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
		// The gap between the two can be dragged, as the edge of a preview on a page can: that gives the example
		// more or less room without a new size of the terminal. There is no line in it. The gap itself is a cell, so
		// the rest of the space between two parts is before the cards.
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
			// The example needs the rows more than the text does, which scrolls.
			component.Col(grows(readRows, 6), parts(props.part, read, listing)),
			component.Row(component.Props{
				Gap: partGap, FlexGrow: liveRows, FlexBasis: style.Zero, MinWidth: style.Zero, MinHeight: style.Zero,
			}, stage(stackedLive), watched(stackedWatch)),
		)
	}
	// The log has a few rows below the example, which needs what room there is.
	var below element.Node
	if props.behavior {
		below = component.Col(component.Props{Height: 7, FlexShrink: style.Off},
			component.Divider(component.Props{}), behaviorView(behaviorProps{log: log}))
	}
	live := component.Col(component.Props{FlexGrow: 1, FlexBasis: style.Zero, MinHeight: style.Zero},
		previewView(previewProps{node: x.Preview, log: log}).Memo(), below)
	return parts(props.part, read, component.Panel{Label: partPreview, Content: live}, listing)
})

// covered lays out a cover: its picture where a page has its text and its code, and the example beside or below it as
// on any page. The picture has the room that is left, and the example keeps the share that it always has.
func covered(
	fit fit, part state.Binding[string], picture element.Node, stage, watched func(share float64) element.Node,
) element.Node {
	fills := component.Props{FlexGrow: 1, FlexBasis: style.Zero, MinWidth: style.Zero, MinHeight: style.Zero}
	switch fit {
	case fitBeside:
		// The picture ends where the text of a page does, so that the gap to the preview is the same on all pages.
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

// parts shows one of panels at a time. Those that do not show keep their state. Nothing but the gap of the tabs sets
// the bar apart from what is below it, which has no frame of its own here.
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

// previewView runs an example. Whatever goes wrong in it stays in it, and whatever happens in it goes into the log.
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

// failed is what shows in place of an example that has panicked.
func failed(err error, _ element.ErrorInfo, reset func()) element.Node {
	return component.Card(component.CardProps{
		Title: "This example has failed", Tone: style.Danger,
		Actions: component.Button(component.ButtonProps{
			Label: "Start it again", OnClick: func(*event.MouseEvent) { reset() },
		}),
	}, component.Text(err.Error()))
}

type codeActionsProps struct {
	whole bool // The whole file shows.
}

// codeActions is the buttons of the code, at the end of the line with the name of its file: one to show the whole
// file, and one to copy what shows. They are icons, as on a block of code on a page, and say what they do and by which
// key when the mouse is on them.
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

// block returns the code of an example on the fill of a well. It scrolls sideways, which keeps the numbers of its
// lines in place.
func (p codeProps) block(theme style.Theme) element.Node {
	well, _, _ := theme.Paint(style.Surface{Material: style.Panel, Elevation: -1}, 0)
	return component.CodeBlock(component.CodeBlockProps{
		Label: p.example.File, Focusable: true, Overflow: style.OverflowScroll, Padding: style.All(0),
		Code: p.example.source(p.whole), Language: "go", LineNumbers: true,
		Header: element.Fragment(), // What is around it has the name of the file already.
		// The numbers of the lines stay on the well while the code scrolls below them.
		Material: style.Plain, BG: well, FlexShrink: style.Off,
	})
}

// codeWell is the code of an example as a block of code on a page: a well with the name of the file and what the
// reader can do with it above the code. It is as high as its code, and the page around it scrolls.
var codeWell = component.New(func(c *state.Ctx, props codeProps) element.Node {
	theme := state.Use(c, app.Theme)
	return panel(panelProps{
		id: "guide-code", title: props.example.File, sunk: true, fixed: true,
		actions: codeActions(codeActionsProps{whole: props.whole}),
	}, props.block(theme))
})

// codeView is the code of an example where it is a tab, which has the name of the file: a well that scrolls up and
// down by itself.
var codeView = component.New(func(c *state.Ctx, props codeProps) element.Node {
	theme := state.Use(c, app.Theme)
	return panel(panelProps{sunk: true, actions: codeActions(codeActionsProps{whole: props.whole})},
		component.ScrollView(component.ScrollViewProps{ID: "guide-code", Label: "Code", TabIndex: -1},
			props.block(theme)))
})
