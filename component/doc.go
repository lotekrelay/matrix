// Package component provides Matrix's built-in UI components and constructors for custom components.
//
//	var Counter = component.View(func(c *state.Ctx) element.Node {
//		n, setN := state.UseState(c, 0)
//		return component.Row(component.Props{Gap: 1, Padding: style.XY(2, 1)},
//			component.Text(strconv.Itoa(n), style.Style{Attrs: style.Bold}),
//			component.Button(component.ButtonProps{Label: "+1", OnClick: func(*event.MouseEvent) { setN(n + 1) }}),
//		)
//	})
//
// Component prop structs embed a small set of shared base types, so their fields can be set directly in struct literals:
//
//   - [Props] holds common attributes for every component: identity, [style.Style], focus, and [event.Listeners].
//   - [Field] extends Props for form controls and [Form] with a typed value, validation error, and hint.
//   - [Collection] extends Props for multi-item views with items, selection, and a [Filter].
//   - [Item] describes an individual entry such as an option, tab, or command.
//
// Shared state between a component and its caller uses [state.Prop], typically named Value (control value), Selected
// (active item), Expanded (visible sections or nodes), or Open (overlay visibility).
//
// Equivalents for common HTML elements and attributes:
//
//	<div>, <span>                        Box, Row, Col, Grid, Text
//	<button>, formAction                 Button, Submit, Action
//	<input>                              Input, NumberInput, Slider, Checkbox, Switch, RadioGroup, FilePicker
//	<select>, <textarea>                 Select, MultiSelect, TextArea
//	<form action>, useFormStatus         Form, FormStatus
//	requestSubmit, requestFormReset      FormHandle.Submit, FormHandle.Reset
//	value, checked, selected             Value (on every control)
//	required, setCustomValidity          Required, Validate, Err (on every control)
//	<dialog>, popover, title             Dialog, Popover, Tooltip (on every component)
//	<details>, <progress>, <hr>          Accordion, Progress, Divider
//	<img>, <canvas>                      Image, Canvas
//	role, aria-label, aria-busy          Role, Label, State (on every component)
//	accesskey                            Command with UseCommands
//	draggable, ondrop                    Drag, OnDrop (on every component)
//	hidden, inert                        style.DisplayNone, Disabled
package component
