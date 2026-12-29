// Package start defines the "Start" chapter of the interactive guide, covering core Matrix concepts from a minimal program to testing.
package start

import (
	"embed"

	"github.com/lotekrelay/matrix/cmd/guide/internal/guide"
)

//go:embed async.go commands.go components.go context.go effects.go elements.go events.go forms.go hello.go layout.go pill.go running.go state.go styling.go testing.go themes.go
var sources embed.FS

// Chapter defines the pages and live examples for the Start chapter.
var Chapter = guide.Chapter{
	Title:   "Start",
	Sources: sources,
	Pages: []guide.Page{
		{
			// Cover page: digital rain inspired by the film. Click or drag to spawn
			// new streams; press Enter or Space to trigger a surge manually.
			ID: "pill", Title: "The Matrix?",
			Cover: Morpheus(), Aside: About(),
			Examples: []guide.Example{{Title: "Rain", File: "pill.go", Symbols: []string{"Rain"}, Preview: Rain()}},
		},
		{
			ID: "hello", Title: "Hello",
			Prose: []string{
				"A Matrix program builds a tree of elements and passes it to `app.Run` to render in the terminal. " +
					"`app.Run` returns when the user quits with Ctrl+C or when its context is canceled.",
				"This example renders a single text element. Every preview in this guide runs live, and the code " +
					"beside it is the exact code driving the preview.",
			},
			Examples: []guide.Example{{Title: "Hello", File: "hello.go", Preview: Hello()}},
		},
		{
			ID: "elements", Title: "Elements",
			Prose: []string{
				"Elements describe what appears on screen. `component.Text` renders text, while `Box`, `Row`, " +
					"and `Col` lay out child elements: horizontally in a `Row` and vertically in a `Col`.",
				"Props come before child elements and configure an element's behavior and appearance. Because " +
					"`style.Style` is embedded in `component.Props`, you write layout and styling fields directly " +
					"in the same struct literal. Unset fields use the component's defaults.",
				"Hover over the panel in the second example to see its tooltip.",
			},
			Examples: []guide.Example{
				{Title: "Element tree", File: "elements.go", Symbols: []string{"Order"}, Preview: Order()},
				{Title: "Props and style", File: "elements.go", Symbols: []string{"Hours"}, Preview: Hours()},
			},
		},
		{
			ID: "components", Title: "Components",
			Prose: []string{
				"A component is a function that takes props and returns an element tree. Wrap it with " +
					"`component.New` and store the constructor in a package-level variable. You call custom " +
					"components just like built-in ones, so you can compose them freely.",
				"The first parameter is the render context (`*state.Ctx`), which you pass to hooks like " +
					"`state.UseState` on the next page.",
				"Elements generated from a slice need a stable key, supplied through `element.Each`. Component " +
					"state tracks the key rather than slice position: check a task in the second example and " +
					"click Reverse; the checkmark moves with the task.",
			},
			Examples: []guide.Example{
				{Title: "Custom component", File: "components.go", Symbols: []string{"Team"}, Preview: Team()},
				{Title: "Keys", File: "components.go", Symbols: []string{"Tasks"}, Preview: Tasks()},
			},
		},
		{
			ID: "state", Title: "State",
			Prose: []string{
				"`state.UseState` stores state that persists across renders. Updating it with a new value " +
					"schedules a re-render and redraws the changed parts of the tree. Click the buttons and watch " +
					"the render count under Behavior: resetting zero to zero triggers no re-render.",
				"Interactive controls accept their value as a `state.Prop`. Pass `state.Bind` to own the state " +
					"in the parent (controlled), or pass `state.Default` (or omit it) to let the control manage " +
					"its own state (uncontrolled).",
				"Custom components can support both controlled and uncontrolled usage with `state.UseBinding`, " +
					"as shown in the third example.",
			},
			Examples: []guide.Example{
				{Title: "Counter", File: "state.go", Symbols: []string{"Counter"}, Preview: Counter()},
				{Title: "Controlled value", File: "state.go", Symbols: []string{"Greeter"}, Preview: Greeter()},
				{Title: "Custom binding", File: "state.go", Symbols: []string{"QuietVolume"}, Preview: QuietVolume()},
			},
		},
		{
			ID: "effects", Title: "Effects and refs",
			Prose: []string{
				"Effects handle side effects outside rendering, such as subscribing to a feed or starting " +
					"background work. `state.UseEffect` runs after the frame commits to the screen. Return a " +
					"cleanup function to tear the effect down; Matrix runs it before re-running the effect and " +
					"when the component unmounts.",
				"The final argument controls when the effect re-runs: `state.On` runs when any listed " +
					"dependency changes, `state.OnMount` runs only once on mount, and `state.OnCommit` runs " +
					"after every render. Switch channels in the first example to see the cleanup and connect log.",
				"`state.UseInterval` and `state.UseTimeout` manage timer effects. Passing a zero interval or " +
					"a negative timeout pauses the timer, stopping the stopwatch.",
				"`state.UseRef` holds a mutable value whose updates do not trigger a re-render. Passed as an " +
					"element's `Ref`, it captures the element's `element.Host`, letting you focus the element or " +
					"inspect its computed layout. Read refs only in event handlers and effects, since they are " +
					"not populated during render.",
			},
			Examples: []guide.Example{
				{Title: "Effects", File: "effects.go", Symbols: []string{"Radio"}, Preview: Radio()},
				{Title: "Timers", File: "effects.go", Symbols: []string{"Stopwatch"}, Preview: Stopwatch()},
				{Title: "Refs", File: "effects.go", Symbols: []string{"Measured"}, Preview: Measured()},
			},
		},
		{
			ID: "events", Title: "Events and focus",
			Prose: []string{
				"Each event targets a single element. It travels down from the root through ancestors' " +
					"`Capture` handlers to the target, then bubbles back up through standard handlers. Click the " +
					"button in the first example to trace the propagation path.",
				"`StopPropagation` stops an event from reaching subsequent listeners. It does not cancel " +
					"built-in Matrix behaviors like moving focus on Tab; call `PreventDefault` for that.",
				"Keyboard events go to the currently focused element. Built-in controls and any element with " +
					"`Focusable: true` can receive focus. Use `Matches` to test a key event against shortcuts " +
					"like `ctrl+k`. Click the sky and move the star with the arrow keys, then check Behavior to " +
					"see the sky listed as the event target.",
				"Tab cycles focus in tree order. `AutoFocus` claims focus on mount, and `FocusTrap` confines " +
					"Tab navigation inside a container. `style.FocusVisible` matches only keyboard focus: in the " +
					"last example, pressing Tab highlights a seat while clicking does not.",
			},
			Examples: []guide.Example{
				{Title: "Event propagation", File: "events.go", Symbols: []string{"Travel"}, Preview: Travel()},
				{Title: "Keyboard and mouse", File: "events.go", Symbols: []string{"Steer"}, Preview: Steer()},
				{Title: "Focus", File: "events.go", Symbols: []string{"Seats"}, Preview: Seats()},
			},
		},
		{
			ID: "styling", Title: "Styling",
			Prose: []string{
				"`Material` gives a box a themed surface: a neutral `Panel`, a softly colored `Tint`, or a " +
					"`Solid` fill. `Tone` selects the semantic color role from the active theme. `Elevation` " +
					"raises a panel up to 5 or recesses it down to −5, defaulting to 1. Text automatically " +
					"maintains readable contrast on every surface.",
				"`style.When` maps interaction states (hover, press, focus, disabled) to style overrides " +
					"without re-rendering the component. Hover over a door, press it, or Tab to it and watch " +
					"the render count under Behavior stay unchanged.",
				"`FG` sets text color and inherits down to child text elements, while `Attrs` applies " +
					"attributes like bold or italic. Read colors from `app.Theme` instead of hardcoding values " +
					"so your UI adapts to both dark and light schemes; press Alt+T to switch.",
				"`style.Merge` combines multiple styles in order, with later styles overriding earlier ones. " +
					"`component.Text` merges any style arguments passed to it the same way.",
			},
			Examples: []guide.Example{
				{Title: "Surfaces", File: "styling.go", Symbols: []string{"Surfaces"}, Preview: Surfaces()},
				{Title: "States", File: "styling.go", Symbols: []string{"Doors"}, Preview: Doors()},
				{Title: "Colors and borders", File: "styling.go", Symbols: []string{"Report"}, Preview: Report()},
			},
		},
		{
			ID: "layout-basics", Title: "Layout",
			Prose: []string{
				"Sizes are measured in terminal cells. Plain integer constants specify cell counts, " +
					"`style.Full` spans the parent, and expressions like `style.Full/2` or `style.Full-4` work " +
					"directly. Use `style.Cells` for runtime values. Omitted dimensions default to content or " +
					"layout size.",
				"Width and height include borders and padding. `Padding` adds space inside the border, " +
					"`Margin` adds space outside it, and `Gap` spaces child elements apart.",
				"Flex containers arrange children along a single axis: `JustifyContent` distributes them " +
					"along the main axis, and `AlignItems` aligns them on the cross axis. `FlexGrow` assigns " +
					"leftover space to a child, leaving no extra space for justification.",
				"Grids arrange children in rows and columns, dividing flexible space with `style.Fr`. In " +
					"`style.When`, a `style.MinWidth` condition applies styles when the container is at least " +
					"that wide. The last example switches from one column to two at 50 cells. Resize the " +
					"terminal, drag the divider beside the preview, or press Alt+E to hide Behavior and give " +
					"the preview more room.",
			},
			Examples: []guide.Example{
				{Title: "Box model", File: "layout.go", Symbols: []string{"Lengths"}, Preview: Lengths()},
				{Title: "Flexbox", File: "layout.go", Symbols: []string{"Flexing"}, Preview: Flexing()},
				{Title: "Responsive grid", File: "layout.go", Symbols: []string{"Contact"}, Preview: Contact()},
			},
		},
		{
			ID: "themes", Title: "Themes",
			Prose: []string{
				"A theme is derived from a `style.Seed`: a small set of base colors and settings from which " +
					"Matrix computes a full, readable palette. Unset fields inherit from parent themes or default " +
					"to the terminal's colors at the root. Pass a root seed via `app.Options.Theme`, as this " +
					"guide does for its slate and green palette.",
				"Components read the resolved theme with `state.Use(c, app.Theme)`. Press Alt+T or click the " +
					"theme button at the top of the page to toggle light and dark schemes and watch the swatches " +
					"update.",
				"`app.ThemeSeed` exposes a writable binding to the nearest `component.ThemeProvider`'s seed. " +
					"Updating it in the second example re-themes only that panel without affecting the rest of " +
					"the guide.",
				"Matrix supports two rendering modes: Text Mode renders the UI using terminal character cells, " +
					"while Pixel Mode renders surfaces and controls as rasterized images. `style.RenderAuto` " +
					"selects the mode based on terminal capabilities, and `style.TextMode` forces cell rendering. " +
					"The same components work identically in both.",
			},
			Examples: []guide.Example{
				{Title: "Reading the theme", File: "themes.go", Symbols: []string{"Swatches"}, Preview: Swatches()},
				{Title: "Scoped theme", File: "themes.go", Symbols: []string{"Garden"}, Preview: Garden()},
			},
		},
		{
			ID: "async", Title: "Async",
			Prose: []string{
				"Event handlers run between frames and must not block. Put slow work in a `state.Action`: " +
					"Matrix runs it on a separate goroutine and commits its state updates once it finishes. A " +
					"button wired to an `Action` automatically enters a busy state while the action runs.",
				"Resources represent asynchronous values. When a component reads an unloaded resource, it " +
					"suspends and the nearest `element.Suspense` renders its fallback. `state.Cache` caches one " +
					"resource per key so each value loads once: selecting a city a second time displays its " +
					"forecast immediately.",
				"Wrapping a state update in a transition keeps the current UI visible until all required " +
					"resources finish loading. `state.UseTransition` reports whether a transition is pending. " +
					"Try switching cities with the transition checkbox off and on to compare.",
				"Errors returned by actions or resources propagate to the nearest `element.ErrorBoundary`, " +
					"just like render panics. The boundary displays its `Fallback` in place of the failed " +
					"subtree and passes a `reset` callback to remount it.",
			},
			Examples: []guide.Example{
				{Title: "Actions", File: "async.go", Symbols: []string{"Saver"}, Preview: Saver()},
				{Title: "Suspense and transitions", File: "async.go", Symbols: []string{"Weather"}, Preview: Weather()},
				{Title: "Error boundaries", File: "async.go", Symbols: []string{"Launch"}, Preview: Launch()},
			},
		},
		{
			ID: "context", Title: "Context",
			Prose: []string{
				"Context passes data down a subtree without threading props through intermediate components. " +
					"Create a context with a default value via `state.NewContext`, override it for a subtree " +
					"with `element.Provide`, and read it with `state.Use`. Change the currency: prices inside " +
					"the panel update, while the price outside keeps the default.",
				"Matrix exposes runtime environment state through built-in contexts: `app.Current` provides " +
					"the running app handle, `app.Theme` provides the active theme, and `app.Viewport` provides " +
					"the terminal dimensions.",
				"`state.Select` derives a slice of a context value so a component re-renders only when that " +
					"derived value changes. In the second example, resizing the terminal triggers a re-render " +
					"only when the width crosses 120 columns, whereas toggling the color scheme with Alt+T " +
					"re-renders immediately.",
			},
			Examples: []guide.Example{
				{Title: "Providing context", File: "context.go", Symbols: []string{"Shop"}, Preview: Shop()},
				{Title: "Context selectors", File: "context.go", Symbols: []string{"Surroundings"}, Preview: Surroundings()},
			},
		},
		{
			ID: "commands", Title: "Commands",
			Prose: []string{
				"A command pairs a user action with a label and keyboard shortcuts. `component.UseCommands` " +
					"registers commands while the component is mounted. Passing a `Command` to a button " +
					"automatically syncs its label, click handler, and disabled state.",
				"By default, commands handle keys only if the focused element does not consume them: while " +
					"typing in the note input, `p` inserts a letter, whereas outside it toggles playback. Set " +
					"`Global: true` to intercept keys before the focused element, so `ctrl+n` advances tracks " +
					"even while editing the note.",
				"`component.HelpBar` displays commands alongside their shortcuts, and " +
					"`component.CommandPalette` makes them searchable. When `Commands` is omitted, both " +
					"automatically list all currently mounted commands. This guide's search bar and shortcut " +
					"overlay (press `?`) work the same way, picking up active example commands too.",
			},
			Examples: []guide.Example{
				{Title: "Commands and help bar", File: "commands.go", Symbols: []string{"Player"}, Preview: Player()},
				{Title: "Command palette", File: "commands.go", Symbols: []string{"Kitchen"}, Preview: Kitchen()},
			},
		},
		{
			ID: "forms", Title: "Forms",
			Prose: []string{
				"Form inputs implement `component.Field`, supporting `Required` checks and custom `Validate` " +
					"functions that return validation errors. `component.Form` binds a struct to a set of " +
					"controls, one per field.",
				"Pressing Enter inside an input or clicking a button with `Submit: true` submits the form. " +
					"If any field is missing or invalid, focus moves to the first invalid control instead. " +
					"Try leaving Name blank and clicking Log in.",
				"When validation passes, the form invokes `Action` with the struct value. If `Action` returns " +
					"an error, the form displays it and preserves the entered values; on success, the form resets.",
				"Components inside a form can read `component.FormStatus` to inspect pending or invalid state, " +
					"as shown next to the Sign up button in the second example.",
			},
			Examples: []guide.Example{
				{Title: "Login form", File: "forms.go", Symbols: []string{"LoginForm"}, Preview: LoginForm()},
				{Title: "Validation and status", File: "forms.go", Symbols: []string{"SignUp"}, Preview: SignUp()},
			},
		},
		{
			ID: "running", Title: "Running a program",
			Prose: []string{
				"`app.Run` attaches to the terminal, renders the element tree, and returns once the program " +
					"exits. Ctrl+C returns `app.ErrInterrupted`. Call `App.Quit` from an event handler to exit " +
					"programmatically; components can intercept quitting by returning false from " +
					"`app.UseBeforeQuit`.",
				"By default, a program runs in the alternate screen buffer. Set `Screen: app.ScreenInline` to " +
					"render inline below the shell prompt and keep output in terminal scrollback. Use " +
					"`App.PrintAbove` to emit persistent output above an inline UI, and `App.Exec` to suspend " +
					"Matrix and hand the terminal to a child process until it exits.",
				"For one-shot CLI output, `app.Fprint` renders a tree once and writes plain text when the " +
					"output is not a terminal; `app.RenderString` returns the rendered string directly.",
				"The first two examples are standalone programs shown as code only. The third previews its " +
					"printed output.",
			},
			Examples: []guide.Example{
				{Title: "Intercepting quit", File: "running.go", Symbols: []string{"NotepadMain"}},
				{Title: "Inline screen and Exec", File: "running.go", Symbols: []string{"RunnerMain"}},
				{Title: "One-shot output", File: "running.go", Symbols: []string{"Summary", "SummaryMain"}, Preview: Summary()},
			},
		},
		{
			ID: "testing", Title: "Testing",
			Prose: []string{
				"`utility.Render` mounts an element tree in a headless test harness without a real terminal. " +
					"Locate elements with `Get` by role and label, drive them with `Click` and `Type`, and " +
					"assert rendered output with `ExpectText`.",
				"The test harness uses a fake clock that only moves when you call `Advance`, so a " +
					"three-second timeout completes instantly in tests. Try ringing the bell in the preview and " +
					"waiting three seconds; the test code exercises the same flow.",
				"`utility.Run` tests a full application end-to-end by feeding raw terminal input bytes. " +
					"`utility.AssertGoldenText` compares the rendered screen against a golden file and updates " +
					"the file when `UPDATE_GOLDEN` is set.",
			},
			Examples: []guide.Example{
				{Title: "Component tests", File: "testing.go", Symbols: []string{"Doorbell", "CheckDoorbell"}, Preview: Doorbell()},
				{Title: "End-to-end and golden tests", File: "testing.go", Symbols: []string{"CheckLive", "CheckLook"}},
			},
		},
	},
}
