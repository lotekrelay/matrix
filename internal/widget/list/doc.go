// Package list is the components of package component that show many of a kind: List, Table, Tree, Tabs, Accordion and
// the Inspector.
//
// # Collections
//
// List, Table and Tree make rows of what they are given, and a [pane] shows them. It has all that they have in common:
// the selection with its keys, the search field, headings that stay at the top, and that only the rows that show are
// drawn. Those are laid out one below the other, between two boxes as high as all the rows before and after them. So
// they are in their places whatever height they turn out to have, and only the scrollbar has to guess.
//
// Everything that takes the time to look at every item is remembered until there are other items: a [finder] has what
// the query has found, in the order of a sort, and [heights] has the rows of each.
//
// # Other components
//
// What has a list inside of it, such as a select box, embeds a [List] that is Passive. That leaves the focus where it
// is, and takes the keys that [Key] passes on. To have the best matches first, it lists what [Rank] returns.
package list
