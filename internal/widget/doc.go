// Package widget is what the components of package component are made of. The public package declares the props and
// hands them over in a single statement. Everything else happens here, and in the packages below for families of
// components.
//
// It cannot name the types of package component, so it has its own for each of them. A type whose fields are all of
// packages below has the same fields here, and one converts to the other: Props(props.Props). Where a field is of a
// type of package component, a constraint such as [ItemShape] tells what it looks like. What embeds another type of
// package component is put together field by field.
//
// # Elements
//
// [Host], [HostWith], [Text], [RichText] and [Drawing] make elements on the screen. [Render] makes one of a component
// of this package, with its name and its key.
//
// # Looks
//
// How a control shows its states is decided in one place: [ButtonStyle] for what is pressed, [WellStyle] for what is
// typed into, [RowStyle] for one of many, and [CardStyle] for panels. They are styles with conditions, so the runtime
// restyles a control under the mouse without rendering it. [Dress] puts the style of the caller over them.
//
// # Fields
//
// [UseField] is all that form controls have in common: the value, what is wrong with it, and the [Form] around.
package widget
