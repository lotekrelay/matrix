package content

import (
	"context"
	"image"
	"net/url"
	"strconv"
	"strings"
	"unicode"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/internal/markdown"
	"github.com/lotekrelay/matrix/internal/runtime"
	"github.com/lotekrelay/matrix/internal/runtime/handle"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// MarkdownProps are the props of a component.Markdown.
type MarkdownProps struct {
	widget.Props
	Content     string
	BaseURL     string
	Streaming   bool
	LineNumbers bool
	WrapCode    bool
	OnLinkClick func(url string)
	LoadImage   func(ctx context.Context, src string) (image.Image, error)
}

// Markdown is component.Markdown.
func Markdown(p MarkdownProps) *element.Element {
	return widget.Render("Markdown", p.Key, renderMarkdown, p).Memo()
}

// page is what all blocks of a document are drawn with. As long as it is the same, a block that has not changed does
// not render again.
type page struct {
	th      *style.Theme
	base    string
	numbers bool
	wraps   bool
	loads   bool   // There is a function to load images with.
	image   string // What an image is called.
	calls   *calls
}

// calls are the functions of the user as of the last render. They are likely to be others each time, which makes no
// difference to what shows.
type calls struct {
	open func(url string)
	load func(ctx context.Context, src string) (image.Image, error)
}

func renderMarkdown(c *state.Ctx, p MarkdownProps) element.Node {
	th := widget.UseTheme(c)
	host := state.UseRef[*element.Host](c, nil)
	program := state.Use(c, app.Current)
	root := runtime.Of(c)

	last := state.UseRef[*markdown.Document](c, nil)
	doc := state.UseMemo(c, func() *markdown.Document {
		return last.Current.Update(p.Content, p.Streaming)
	}, state.On(p.Content, p.Streaming))

	latest := calls{load: p.LoadImage, open: func(url string) {
		switch name, inside := strings.CutPrefix(url, "#"); {
		case p.OnLinkClick != nil:
			p.OnLinkClick(url)
		case inside:
			root.Do(func() { showHeading(handle.NodeOf(host.Current), name) })
		default:
			_ = program.Open(url) // There is nobody to tell that the user has no program for it.
		}
	}}
	shared := state.UseMemo(c, func() *calls { return &latest }, state.OnMount)
	state.UseInsertionEffect(c, func() state.Cleanup {
		last.Current, *shared = doc, latest
		return nil
	}, state.OnCommit)

	word := widget.UseWords(c).Image
	g := state.UseMemo(c, func() *page {
		return &page{
			th: th, base: p.BaseURL, numbers: p.LineNumbers, wraps: p.WrapCode, loads: p.LoadImage != nil,
			image: word, calls: shared,
		}
	}, state.On(*th, p.BaseURL, p.LineNumbers, p.WrapCode, p.LoadImage != nil, word))

	props := p.Dress(style.Style{Gap: 1}).As("document")
	props.Ref = state.JoinRefs[*element.Host](p.Ref, host)
	return widget.Host("Markdown", props, g.blocks(doc.Blocks, nest{})...)
}

// block is the props of a block. Its pointer tells whether it has changed.
type block struct {
	*markdown.Block
	page *page
	nest nest
}

// nest is how deep a block is.
type nest struct{ lists, quotes int }

// blocks returns the elements of blocks, which render again only if they are others.
func (g *page) blocks(blocks []*markdown.Block, in nest) []element.Node {
	nodes := make([]element.Node, len(blocks))
	for i, b := range blocks {
		nodes[i] = widget.Render("Block", strconv.Itoa(i), renderBlock, block{b, g, in}).Memo()
	}
	return nodes
}

func renderBlock(_ *state.Ctx, b block) element.Node {
	g, th := b.page, b.page.th
	switch b.Kind {
	case markdown.Heading:
		return b.heading()
	case markdown.CodeBlock:
		p := CodeBlockProps{Code: b.Code, Language: b.Language}
		p.LineNumbers = g.numbers
		if g.wraps {
			p.TextWrap = style.WrapChar
		}
		return CodeBlock(p)
	case markdown.HTMLBlock:
		return widget.Text(b.Code, style.Style{Ink: widget.Quiet(th)})
	case markdown.Quote:
		accents := [...]style.Color{th.Primary, th.Secondary, typeColor(th)}
		return widget.Host("Quote", widget.Props{Role: "blockquote", Style: style.Style{
			Gap: 1, Padding: style.Edges{Left: 1}, Ink: widget.Quiet(th), Border: style.Border{
				Frame: style.FrameHeavy, Sides: style.Left, Color: accents[b.nest.quotes%len(accents)],
			},
		}}, g.blocks(b.Children, nest{b.nest.lists, b.nest.quotes + 1})...)
	case markdown.List:
		return b.list()
	case markdown.Rule:
		return widget.Divider(widget.Props{})
	case markdown.Table:
		return b.table()
	}
	return g.text(b.Text, style.Style{})
}

// typeColor returns a third accent, which is that of types in code as well.
func typeColor(th *style.Theme) style.Color { return style.Mix(th.Primary, th.Success, 0.45) }

// headingTag is the name of a heading on the screen, for links to find it by.
const headingTag = "Heading"

// heading returns a heading. The two highest levels have a line below them.
func (b *block) heading() element.Node {
	th := b.page.th
	ink := style.Ink{Attrs: style.Bold}
	box := style.Style{FlexShrink: style.Off}
	switch b.Level {
	case 1:
		ink.FG = th.Primary
		box.Border = style.Border{Frame: style.FrameHeavy, Sides: style.Bottom, Color: th.Primary}
	case 2:
		ink.FG = th.Secondary
		box.Border = style.Border{Frame: style.FrameSingle, Sides: style.Bottom, Color: th.Border}
	case 3:
		ink.FG = typeColor(th)
	case 4:
		ink.FG = th.FGHighlight
	case 5:
	default:
		ink.FG = th.FGSecondary
	}
	return widget.Host(headingTag, widget.Props{Role: "heading", Style: box},
		b.page.text(b.Text, style.Style{Ink: ink}))
}

// showHeading scrolls to the heading in n that a link leads to by its name, as GitHub makes one of the text.
func showHeading(n *dom.Node, name string) {
	if decoded, err := url.PathUnescape(name); err == nil {
		name = decoded
	}
	if n == nil {
		return
	}
	var found *dom.Node
	seen := make(map[string]int)
	n.Walk(func(n *dom.Node) bool {
		if n.Attrs().Tag != headingTag {
			return true
		}
		slug := slugOf(n.TextContent())
		count := seen[slug]
		seen[slug]++
		if count > 0 {
			slug += "-" + strconv.Itoa(count)
		}
		if found == nil && slug == name {
			found = n
		}
		return false
	})
	if found != nil {
		n.Tree().ScrollIntoView(found, style.Start)
	}
}

func slugOf(heading string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == ' ':
			return '-'
		case r == '-' || r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r):
			return unicode.ToLower(r)
		}
		return -1
	}, strings.TrimSpace(heading))
}

// bullets are the marks of lists inside of each other.
var bullets = [...]string{"•", "◦", "▪"}

// item is the props of an item of a list.
type item struct {
	*markdown.Block
	page *page
	nest nest
	mark string
	gap  int // Rows between the blocks in it.
}

func (b *block) list() element.Node {
	gap := 0
	if b.Loose {
		gap = 1
	}
	inside := nest{b.nest.lists + 1, b.nest.quotes}
	wide := digits(b.Start + max(len(b.Children)-1, 0))
	nodes := make([]element.Node, len(b.Children))
	for i, child := range b.Children {
		mark := bullets[min(b.nest.lists, len(bullets)-1)]
		if b.Ordered {
			number := strconv.Itoa(b.Start + i)
			mark = strings.Repeat(" ", wide-len(number)) + number + string(rune(b.Delimiter))
		}
		nodes[i] = widget.Render("Item", strconv.Itoa(i), renderItem, item{child, b.page, inside, mark, gap}).Memo()
	}
	return widget.Host("List", widget.Props{Role: "list", Style: style.Style{Gap: style.Cells(gap)}}, nodes...)
}

func renderItem(_ *state.Ctx, i item) element.Node {
	th := i.page.th
	mark, ink := i.mark, style.Ink{FG: th.Primary, Attrs: style.Bold}
	switch i.Task {
	case markdown.Todo:
		mark, ink = "☐", widget.Quiet(th)
	case markdown.Done:
		mark, ink = "☑", style.Ink{FG: th.Success}
	}
	return widget.Host("Item", widget.Props{Role: "listitem", Style: style.Style{FlexDirection: style.Row, Gap: 1}},
		widget.Fixed(mark, ink),
		widget.Host("Content", widget.Props{Style: style.Style{
			FlexGrow: 1, FlexBasis: style.Zero, MinWidth: style.Zero, MinHeight: 1, Gap: style.Cells(i.gap),
		}}, i.page.blocks(i.Children, i.nest)...))
}

// leastColumn is how narrow a column of a table can get where there is little room.
const leastColumn = 3

// table returns a table that is as wide as its text needs, or as the room that there is. If there is too little, the
// widest columns give it up first.
func (b *block) table() element.Node {
	th := b.page.th
	columns := len(b.Header)
	grid := style.Style{
		Display: style.DisplayGrid, AlignSelf: style.Start, MaxWidth: style.Full, FlexShrink: style.Off,
		Border: style.Border{Frame: style.FrameRounded, Color: th.Border}, Overflow: style.OverflowHidden,
	}
	cells := make([]element.Node, 0, columns*(len(b.Rows)+1))
	widest, least := make([]int, columns), make([]int, columns)
	row := func(name string, contents []markdown.Content, st style.Style) {
		for i := range columns {
			var content markdown.Content
			if i < len(contents) {
				content = contents[i]
			}
			width, word := b.page.width(content)
			widest[i], least[i] = max(widest[i], width+2), max(least[i], word+2)
			props := cell{content: content, page: b.page, style: st}
			if i < len(b.Align) {
				props.style.TextAlign = alignments[b.Align[i]]
			}
			cells = append(cells, widget.Render("Cell", name+strconv.Itoa(i), renderCell, props).Memo())
		}
	}
	row("h", b.Header, style.Style{Ink: style.Ink{FG: th.FGHighlight, BG: th.BGSecondary, Attrs: style.Bold}})
	for i, contents := range b.Rows {
		var st style.Style
		if i%2 == 1 {
			st.BG = style.Mix(th.BG, th.BGSecondary, 0.5) // Where text wraps this tells the rows apart.
		}
		row(strconv.Itoa(i)+".", contents, st)
	}
	broken, whole, room := make([]style.Dimension, columns), make([]style.Dimension, columns), 2
	for i, w := range widest {
		broken[i] = style.MinMax(style.Cells(min(w, leastColumn)), style.Cells(w))
		whole[i] = style.MinMax(style.Cells(least[i]), style.Cells(w))
		room += least[i]
	}
	grid.GridTemplateColumns = broken
	grid.When = style.When{style.MinWidth(room): {GridTemplateColumns: whole}} // No word has to be broken there.
	return widget.Host("Table", widget.Props{Role: "table", Style: grid}, cells...)
}

var alignments = [...]style.Align{
	markdown.AlignLeft: style.Start, markdown.AlignCenter: style.Center, markdown.AlignRight: style.End,
}

// cell is the props of a cell of a table.
type cell struct {
	content markdown.Content
	page    *page
	style   style.Style
}

func renderCell(_ *state.Ctx, p cell) element.Node {
	return widget.Host("Cell", widget.Props{Style: style.Style{
		Padding: style.XY(1, 0), TextAlign: p.style.TextAlign, Ink: style.Ink{BG: p.style.BG},
	}}, p.page.text(p.content, style.Style{Ink: style.Ink{FG: p.style.FG, Attrs: p.style.Attrs}}))
}
