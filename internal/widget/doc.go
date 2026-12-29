// Package widget implements the shared internals for the public component package.
// Package component defines the public props and delegates rendering here and to
// sibling subpackages for component families.
//
// Because widget cannot import component without creating a cycle, it defines
// mirror types for component's structs. Types whose fields come only from lower
// packages share identical layouts and convert directly (for example,
// Props(props.Props)). Types that reference component types use structural
// constraints such as [ItemShape], and types that embed other component types
// are copied field by field.
//
// # Elements
//
// [Host], [HostWith], [Text], [RichText], and [Drawing] construct host elements.
// [Render] constructs a component element with an explicit name and key.
//
// # Styles
//
// Shared control styles centralize interactive states: [ButtonStyle] for buttons,
// [WellStyle] for input wells, [RowStyle] for selectable rows, and [CardStyle]
// for panels. Each uses conditional styles so the runtime updates hover, focus,
// and pressed states without re-rendering. [Dress] layers caller styles on top.
//
// # Fields
//
// [UseField] handles shared form-control behavior: value binding, validation,
// error display, and registration with an enclosing [Form].
package widget
