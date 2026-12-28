// Package input is the controls of package component that edit a text or a single value: Input, TextArea, NumberInput,
// Slider, Checkbox, Switch and Toggle.
//
// # Text
//
// All text fields share an [editor], which joins the model in package edit with the keyboard, the mouse, the clipboard
// and the layout. The model that the handlers change is ahead of what is on the screen: a render works on a copy of it,
// and does the same to the model itself once it is committed.
//
// # Other components
//
// [Search] is the field to search in something, for components that have many items.
package input
