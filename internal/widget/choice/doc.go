// Package choice implements selection and command widgets for package component:
// RadioGroup, Select, MultiSelect, FilePicker, HelpBar, and CommandPalette.
// They compose lists, overlays, and text fields from the widget kit.
//
// # Rows
//
// Selectable options are represented as [widget.Item] values, and [rows] holds
// the subset matching a search query, ranked best match first. While a search
// query is active, group headings are hidden so top matches stay together, and
// each row displays its group name inline instead.
//
// One row carries the active keyboard highlight. This highlight is independent
// of the selected value, except in a radio group where arrow navigation also
// updates the selection. The highlight is tracked by item key so it follows the
// same item as other items are added or removed.
//
// # Keys
//
// Key events run the caller's OnKeyDown handler first, then the widget's own
// handler, and finally any enclosing form, which submits on Enter. Controls
// that handle Enter must consume the event so it does not submit the form.
package choice
