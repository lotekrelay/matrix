// Package app runs a tree in a terminal. It is to components what the browser is to React: the window, the document,
// the clipboard and the console.
//
//	err := app.Run(ctx, counter(), nil)
//
// What a component can read about its surroundings is something to [state.Use]:
//
//	th := state.Use(c, app.Theme)
//	wide := state.Use(c, state.Select(app.Viewport, func(s style.Size) bool { return s.W >= 100 }))
//
// What it can do to them are the methods of [App], which it gets as state.Use(c, app.Current).
//
// Where the browser has something, the terminal has it too:
//
//	createRoot, root.render             CreateRoot, Root.Render
//	prerender                           RenderString, Fprint
//	renderToString                      the same, with a context that has ended
//	use(browser())                      state.Use(c, app.Live)
//	<title>, <meta name="theme-color">  Window
//	innerWidth, matchMedia              Viewport, and style.When for styles
//	hasFocus, activeElement             WindowFocused, ActiveElement
//	getElementById                      App.Find
//	window.addEventListener             UseEvents
//	beforeunload, pageshow              UseBeforeQuit, UseResume
//	requestAnimationFrame               UseFrame
//	navigator.clipboard                 App.Clipboard
//	new Notification, window.open       App.Notify, App.Open
//	console                             Console
package app
