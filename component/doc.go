// Package component has everything that shows something, and makes components of your own.
//
//	var Counter = component.View(func(c *state.Ctx) element.Node {
//		n, setN := state.UseState(c, 0)
//		return component.Row(component.Props{Gap: 1, Padding: style.XY(2, 1)},
//			component.Text(strconv.Itoa(n), style.Style{Attrs: style.Bold}),
//			component.Button(component.ButtonProps{Label: "+1", OnClick: func(*event.MouseEvent) { setN(n + 1) }}),
//		)
//	})
//
// All props are made of the same few parts. They are embedded, so their fields are written straight into the literal:
//
//   - [Props] is what every component has: identity, a [style.Style], focus, and [event.Listeners].
//   - [Field] is a form control: Props with a value of some type, an error and a hint. A [Form] is one as well.
//   - [Collection] is a view of many items: Props with the items, a selection and a [Filter].
//   - [Item] is what there is to say about one of many: an option, a tab, a command.
//
// State that a component shares with its caller is a [state.Prop]. Most have one of four names: Value for what a
// control edits, Selected for the current one of many, Expanded for what shows its content, and Open for what is on top.
//
// What HTML has built in is here too:
//
//	<div>, <span>                        Box, Row, Col, Grid, Text
//	<button>, and with a formAction      Button, and with Submit and an Action
//	<input>, by its type                 Input, NumberInput, Slider, Checkbox, Switch, RadioGroup, FilePicker
//	<select>, <textarea>                 Select, MultiSelect, TextArea
//	<form action>, useFormStatus         Form, FormStatus
//	requestSubmit, requestFormReset      Submit and Reset of a FormHandle
//	value, checked, selected             Value, on every control
//	required, setCustomValidity          Required, and Validate or Err, on every control
//	<dialog>, popover, title             Dialog, Popover, and Tooltip on everything
//	<details>, <progress>, <hr>          Accordion, Progress, Divider
//	<img>, <canvas>                      Image, Canvas
//	role, aria-label, aria-busy          Role, Label and State, on everything
//	accesskey                            Command, with UseCommands
//	draggable, ondrop                    Drag and OnDrop, on everything
//	hidden, inert                        Display of style.DisplayNone, and Disabled
package component
