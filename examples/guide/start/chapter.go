// Package start is the chapter "Start" of the guide: from the smallest program to the ideas that all others build on.
package start

import (
	"embed"

	"github.com/lotekrelay/matrix/examples/guide/guide"
)

//go:embed *.go
var sources embed.FS

// Chapter is the table of contents.
var Chapter = guide.Chapter{
	Title:   "Start",
	Sources: sources,
	Pages: []guide.Page{
		{
			// The cover of the guide: the film that the library has its name from. Press in the rain or drag across
			// it, and more falls from there. Every few seconds a surge goes through it, and Enter or Space starts one.
			ID: "pill", Title: "The Matrix?",
			Cover: Morpheus(), Aside: About(),
			Examples: []guide.Example{{Title: "Rain", File: "rain.go", Preview: Rain()}},
		},
		{
			ID: "hello", Title: "Hello",
			Prose: []string{
				"A program is a tree of elements and a call of `app.Run`, which shows the tree in the terminal. " +
					"It returns when the user has quit with Ctrl+C, or when its context has ended.",
				"The tree here is a single text. The preview shows it as the program would, but inside of the " +
					"guide: the examples in here run, and the code that goes with a preview is the code that runs.",
			},
			Examples: []guide.Example{{Title: "Hello", File: "hello.go", Preview: Hello()}},
		},
		{
			ID: "elements", Title: "Elements",
			Prose: []string{
				"An element describes something to show. `component.Text` is a piece of text, and `Box`, `Row` " +
					"and `Col` lay out the elements that they are given as children: a row side by side, a column " +
					"below each other.",
				"Before the children come the props, which say what an element is and how it looks. The fields " +
					"of its `style.Style` are written straight into the same literal. What is not set is left to " +
					"the component.",
				"Rest the mouse on the panel of the second example to see its tooltip.",
			},
			Examples: []guide.Example{
				{Title: "A tree", File: "elements.go", Preview: Order()},
				{Title: "Props and style", File: "props.go", Preview: Hours()},
			},
		},
		{
			ID: "components", Title: "Components",
			Prose: []string{
				"A component is a function of its props that returns what to show. `component.New` makes one " +
					"out of the function; keep the result in a package variable. A component is called like those " +
					"of the library, and what it returns is an element like any other, so components are made of " +
					"components.",
				"The first parameter is the context of the render. Hooks take it, as the next page shows.",
				"Elements that come from a list need a key, which `element.Each` asks for. State belongs to the " +
					"key: check a task in the second example and reverse the list, and the mark moves with the " +
					"task.",
			},
			Examples: []guide.Example{
				{Title: "A component", File: "components.go", Preview: Team()},
				{Title: "Keys", File: "keys.go", Preview: Tasks()},
			},
		},
		{
			ID: "state", Title: "State",
			Prose: []string{
				"`state.UseState` declares something that a component remembers. Setting it to another value " +
					"renders the component again: its function is called, and what has changed is drawn. Press the " +
					"buttons and watch the number of renders under Behavior. Setting zero to zero does not add to " +
					"it.",
				"A control takes its value as a `state.Prop`. With `state.Bind` the caller has the value and " +
					"the control changes it there. With `state.Default`, or nothing, the control keeps it.",
				"A component of your own does both with `state.UseBinding`, as the last example shows.",
			},
			Examples: []guide.Example{
				{Title: "A counter", File: "counter.go", Preview: Counter()},
				{Title: "A controlled value", File: "controlled.go", Preview: Greeter()},
				{Title: "A binding", File: "binding.go", Preview: QuietVolume()},
			},
		},
		{
			ID: "effects", Title: "Effects and refs",
			Prose: []string{
				"An effect is for what a component does besides returning a tree: to connect to " +
					"something, or to start something. `state.UseEffect` runs it once the frame is on the " +
					"screen. The function that it returns undoes it. That is called before the effect runs " +
					"again, and when the component unmounts.",
				"The last argument says when it runs again: with `state.On`, when one of the values has " +
					"changed; with `state.OnMount`, never; with `state.OnCommit`, every time. Pick another " +
					"channel in the first example and read the log.",
				"`state.UseInterval` and `state.UseTimeout` are effects for timers. An interval of zero " +
					"and a negative timeout stand still, which is how the stopwatch stops.",
				"`state.UseRef` keeps a variable that renders nothing when it changes. As the `Ref` of " +
					"an element it holds its `element.Host`, which can move the focus and tell the layout. " +
					"Use it in handlers and effects: while rendering there is nothing to hold yet.",
			},
			Examples: []guide.Example{
				{Title: "An effect", File: "effect.go", Preview: Radio()},
				{Title: "Timers", File: "stopwatch.go", Preview: Stopwatch()},
				{Title: "A ref", File: "ref.go", Preview: Measured()},
			},
		},
		{
			ID: "events", Title: "Events and focus",
			Prose: []string{
				"An event is for one element, its target. It goes down to it through the listeners in " +
					"`Capture` of everything around it, and then back up through the others. Click the " +
					"button in the first example to see the way.",
				"`StopPropagation` keeps an event from the listeners that are still to come. It does not " +
					"keep Matrix from what it does itself, such as to move the focus on Tab: that is " +
					"`PreventDefault`.",
				"Keys go to the element that has the focus. A control can have it, and so can anything " +
					"that is `Focusable`. `Matches` compares a key with a pattern such as `ctrl+k`. Click " +
					"into the sky and move the star with the arrow keys, then watch Behavior: the keys " +
					"have the sky as their target.",
				"Tab moves the focus in the order of the tree. `AutoFocus` takes it on mount, and a " +
					"`FocusTrap` keeps it inside. `style.FocusVisible` is the focus after a key press, so " +
					"a click does not light up a seat in the last example, and Tab does.",
			},
			Examples: []guide.Example{
				{Title: "The way of an event", File: "travel.go", Preview: Travel()},
				{Title: "Keys and the mouse", File: "steer.go", Preview: Steer()},
				{Title: "Focus", File: "focus.go", Preview: Seats()},
			},
		},
		{
			ID: "styling", Title: "Styling",
			Prose: []string{
				"A `Material` makes a surface of a box: a neutral `Panel`, a `Tint` with a wash of " +
					"color, or `Solid` color. The `Tone` says what the color means, and the theme has the " +
					"color for it. `Elevation` raises a panel, up to 5, or sinks it in, down to −5. " +
					"A panel that sets none is at 1. Text keeps its contrast on all of them.",
				"`style.When` has styles for the states of an element. They apply without rendering: " +
					"point at a door, press it, or go to it with Tab, and the number of renders under " +
					"Behavior stays the same.",
				"The color of text is `FG`, which the text inside of an element has as well. `Attrs` " +
					"makes a text bold or italic. Take colors from `app.Theme` rather than writing " +
					"numbers, so that they suit a dark and a light page; Alt+T shows both.",
				"`style.Merge` lays styles over each other, and the later one wins. `component.Text` " +
					"does the same with the styles it is given.",
			},
			Examples: []guide.Example{
				{Title: "Surfaces", File: "surfaces.go", Preview: Surfaces()},
				{Title: "States", File: "states.go", Preview: Doors()},
				{Title: "Ink and borders", File: "ink.go", Preview: Report()},
			},
		},
		{
			ID: "layout-basics", Title: "Layout",
			Prose: []string{
				"Everything is measured in cells of the terminal. A plain number is a number of cells, " +
					"`style.Full` is the length of the parent, and both can be computed with: " +
					"`style.Full/2`, `style.Full-4`. For a number that is not a constant there is " +
					"`style.Cells`. What is not set is as long as the content or the layout asks for.",
				"A width includes border and padding. `Padding` is the space inside of the border, " +
					"`Margin` the space around it, and `Gap` the space between children.",
				"A box lays out its children along one axis. `JustifyContent` places them along it, and " +
					"`AlignItems` across it. `FlexGrow` gives a child a share of what is left over, after " +
					"which there is nothing left to justify.",
				"A grid has columns as well as rows, and `style.Fr` shares out its space. A style under " +
					"`style.MinWidth` in a `When` applies where the parent has that much room. The " +
					"last example has two columns with 50 cells or more, and one with less. Resize the " +
					"terminal, or drag the gap beside the preview, to see both. Alt+E hides Behavior, which " +
					"leaves its room to the preview.",
			},
			Examples: []guide.Example{
				{Title: "The box", File: "box.go", Preview: Lengths()},
				{Title: "Flex", File: "flex.go", Preview: Flexing()},
				{Title: "Grid and room", File: "room.go", Preview: Contact()},
			},
		},
		{
			ID: "themes", Title: "Themes",
			Prose: []string{
				"A theme grows from a `style.Seed`: a few colors and settings, from which all others are " +
					"worked out with enough contrast to read. What a seed leaves open is inherited, and at " +
					"the root it comes from the terminal. A program sets its seed as the `Theme` of " +
					"`app.Options`, as this guide does for its slate and its green.",
				"A component reads the theme with `state.Use(c, app.Theme)`. Alt+T changes the scheme of " +
					"this guide, as the button at the top of the page does, and the example follows.",
				"`app.ThemeSeed` is a binding to the seed. The nearest `component.ThemeProvider` has it, " +
					"so the second example changes its own panel and leaves the guide as it is.",
				"Text Mode draws the interface with the cells of the terminal, and Pixel Mode draws " +
					"surfaces and controls as images. `style.RenderAuto` chooses by what the terminal can " +
					"do, and `style.TextMode` stays with cells. Components are the same in both.",
			},
			Examples: []guide.Example{
				{Title: "Reading the theme", File: "palette.go", Preview: Swatches()},
				{Title: "A theme of its own", File: "seed.go", Preview: Garden()},
			},
		},
		{
			ID: "async", Title: "Async",
			Prose: []string{
				"A handler runs between two frames, so it must not wait. Work that takes time is a " +
					"`state.Action`: it runs on a goroutine of its own, and what it sets shows when it has " +
					"ended. A button with an `Action` is busy until then.",
				"A resource is a value that takes time to get. A component that uses one waits for it, " +
					"and the nearest `element.Suspense` shows its fallback. A `state.Cache` has one for " +
					"each key, and loads it once: the second time you pick a city its weather is there.",
				"State that is set in a transition shows when everything it needs is there, and the old " +
					"screen stays until then. `state.UseTransition` tells whether one is going on. Pick a " +
					"new city with and without it.",
				"An error of an action or a resource goes to the nearest `element.ErrorBoundary`, as a " +
					"panic while rendering does. Its `Fallback` shows in place of the children, and " +
					"`reset` mounts them again.",
			},
			Examples: []guide.Example{
				{Title: "An action", File: "save.go", Preview: Saver()},
				{Title: "Waiting for a value", File: "weather.go", Preview: Weather()},
				{Title: "Errors", File: "failure.go", Preview: Launch()},
			},
		},
		{
			ID: "context", Title: "Context",
			Prose: []string{
				"A context passes a value to all components below, without props in between. " +
					"`state.NewContext` makes one with an initial value, `element.Provide` sets it for its " +
					"children, and `state.Use` reads it. Change the currency: the prices in the panel " +
					"follow, and the one below it keeps the initial value.",
				"The library passes on what surrounds a component in the same way: `app.Current` is the " +
					"program, `app.Theme` the theme, `app.Viewport` the size of the terminal.",
				"`state.Select` is a part of a value. A component that uses it renders again only when " +
					"that part has changed. In the second example a new width of the terminal adds no " +
					"render unless it crosses 120 columns, and Alt+T changes the scheme, which does.",
			},
			Examples: []guide.Example{
				{Title: "A context", File: "context.go", Preview: Shop()},
				{Title: "A part of a value", File: "surroundings.go", Preview: Surroundings()},
			},
		},
		{
			ID: "commands", Title: "Commands",
			Prose: []string{
				"A command is something the user can do, with a name and keys. `component.UseCommands` " +
					"makes it available while the component is mounted. A button with a `Command` has its " +
					"label and runs it, and is disabled when it is.",
				"A command gets its keys after the element that has the focus. While you type into the " +
					"note, `p` is a letter, and next to it a command. `Global` takes the keys first: " +
					"`ctrl+n` works in the note as well.",
				"`component.HelpBar` shows commands with their keys, and `component.CommandPalette` lets " +
					"the user search them. Without `Commands` both show those of all components that are " +
					"mounted, so they always tell what is possible right now. The search of this guide and " +
					"the list of its keys, which `?` opens, do that, and have the commands of the example too.",
			},
			Examples: []guide.Example{
				{Title: "Keys, buttons and help", File: "commands.go", Preview: Player()},
				{Title: "A palette", File: "search.go", Preview: Kitchen()},
			},
		},
		{
			ID: "forms", Title: "Forms",
			Prose: []string{
				"A control is a `component.Field`: it has a value, and may be `Required` or have a " +
					"`Validate` that returns what is wrong. `component.Form` edits a struct, with a " +
					"control for each of its fields.",
				"Enter in a control submits the form, and so does a button with `Submit`. If a value is " +
					"missing or wrong, its control gets the focus instead. Leave the name empty and press " +
					"Log in.",
				"The `Action` runs with the value. An error that it returns shows in the form, and what " +
					"was typed stays. Without an error the form starts over.",
				"A component inside of the form reads `component.FormStatus` to know whether the action " +
					"is running or something is wrong. The second example has one beside its button.",
			},
			Examples: []guide.Example{
				{Title: "Logging in", File: "login.go", Preview: LoginForm()},
				{Title: "Validation and status", File: "signup.go", Preview: SignUp()},
			},
		},
		{
			ID: "running", Title: "Running a program",
			Prose: []string{
				"`app.Run` takes the terminal, shows the tree and returns when the program has quit. " +
					"After Ctrl+C the error is `app.ErrInterrupted`. `App.Quit` ends it from a handler, " +
					"unless `app.UseBeforeQuit` returns false.",
				"A program has a screen of its own. With `Screen: app.ScreenInline` it is drawn below " +
					"the shell prompt instead and stays in the scrollback. `App.PrintAbove` prints " +
					"something above it, and `App.Exec` lends the terminal to another program until that " +
					"has ended.",
				"To print a tree once there is `app.Fprint`, which writes plain text if the output is " +
					"not a terminal, and `app.RenderString`, which returns it.",
				"The first two are programs of their own and show only their code. The third shows what " +
					"it would print.",
			},
			Examples: []guide.Example{
				{Title: "Quitting", File: "quit.go"},
				{Title: "Below the prompt", File: "inline.go"},
				{Title: "Printing once", File: "print.go", Preview: Summary()},
			},
		},
		{
			ID: "testing", Title: "Testing",
			Prose: []string{
				"`utility.Render` mounts a tree without a terminal, for a test to use as a user does. " +
					"`Get` finds an element by what it is and what it is called, `Click` and `Type` use " +
					"it, and `ExpectText` fails the test if a text is not on the screen.",
				"The clock of a test stands still until `Advance` moves it, so three seconds take no " +
					"time. Ring the bell in the preview and wait for them yourself: the test in the code " +
					"does the same.",
				"`utility.Run` runs the whole program instead, with bytes for input. " +
					"`utility.AssertGoldenText` compares what shows with a file, and writes that file if " +
					"`UPDATE_GOLDEN` is set.",
			},
			Examples: []guide.Example{
				{Title: "A component", File: "doorbell.go", Preview: Doorbell()},
				{Title: "A live program", File: "live.go"},
			},
		},
	},
}
