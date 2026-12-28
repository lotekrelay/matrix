// Package choice is the components of package component to choose with: RadioGroup, Select, MultiSelect, FilePicker,
// HelpBar and CommandPalette. They are made of the lists, the overlays and the text fields of the kit.
//
// # Rows
//
// What there is to choose from is a number of [widget.Item], and [rows] has those of them that a query finds, the best
// first. While something is searched for there are no headings, as they would tear the best matches apart. Each row
// says which group it is from instead.
//
// One of the rows is marked: it is where the keys are. That is a matter of its own next to what is chosen, except in a
// radio group, where the keys choose as they go. Rows are marked by the key of their item, so the mark stays with it
// when others come and go.
//
// # Keys
//
// The user's OnKeyDown comes first, then the component, and last the form around it, which Enter submits. So a control
// has to take the Enter that it has a use for.
package choice
