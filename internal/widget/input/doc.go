// Package input implements text and scalar input widgets for package component:
// Input, TextArea, NumberInput, Slider, Checkbox, Switch, and Toggle.
//
// # Text
//
// All text widgets share an [editor] that connects the text model in package
// edit with keyboard, mouse, clipboard, and layout events. Event handlers
// mutate the live model ahead of rendering; each render computes its layout
// against a copy and applies the settled state back to the live model on commit.
//
// # Other components
//
// [Search] and [SearchBar] provide embedded filter inputs for multi-item
// widgets such as lists and pickers.
package input
