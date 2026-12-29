// Package app runs a Matrix component tree in a terminal and exposes the host
// environment: window configuration, viewport, focus, clipboard, notifications,
// and console output.
//
//	err := app.Run(ctx, counter(), nil)
//
// Components read terminal state via [state.Use]:
//
//	th := state.Use(c, app.Theme)
//	wide := state.Use(c, state.Select(app.Viewport, func(s style.Size) bool { return s.W >= 100 }))
//
// Imperative host operations live on [App], retrieved with state.Use(c, app.Current).
//
// Browser API equivalents:
//
//	createRoot, root.render             CreateRoot, Root.Render
//	prerender                           RenderString, Fprint
//	renderToString                      RenderString, Fprint with a canceled context
//	use(browser())                      state.Use(c, app.Live)
//	<title>, <meta name="theme-color">  Window
//	innerWidth, matchMedia              Viewport, style.When
//	hasFocus, activeElement             WindowFocused, ActiveElement
//	getElementById                      App.Find
//	window.addEventListener             UseEvents
//	beforeunload, pageshow              UseBeforeQuit, UseResume
//	requestAnimationFrame               UseFrame
//	navigator.clipboard                 App.Clipboard
//	new Notification, window.open       App.Notify, App.Open
//	console                             Console
package app
