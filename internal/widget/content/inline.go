package content

import (
	"cmp"
	"context"
	"image"
	"slices"
	"strconv"
	"strings"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/markdown"
	"github.com/lotekrelay/matrix/internal/typeset"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/internal/widget/draw"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// text returns content as a paragraph in the style st. Images that can be loaded are not a part of the lines: they
// stand between them, those that follow each other side by side.
func (g *page) text(content markdown.Content, st style.Style) element.Node {
	var parts, images []element.Node
	flush := func() {
		if len(images) > 0 {
			parts = append(parts, widget.Host("Images", widget.Props{Style: style.Style{
				FlexDirection: style.Row, FlexWrap: style.On, ColumnGap: 1,
			}}, images...))
			images = nil
		}
	}
	start := 0
	words := func(end int) {
		if run := trimmed(content[start:end], len(images) > 0, end < len(content)); len(run) > 0 {
			flush()
			parts = append(parts, g.phrase(run, st))
		}
	}
	for i := range content {
		if g.loads && content[i].Kind == markdown.Image && content[i].Source != "" {
			words(i)
			start = i + 1
			images = append(images,
				widget.Render("Image", strconv.Itoa(i), renderPicture, picture{&content[i], g, st.Ink}))
		}
	}
	if start == 0 {
		return g.phrase(content, st)
	}
	words(len(content))
	flush()
	return widget.Host("Paragraph", widget.Props{}, parts...)
}

// trimmed returns content without the blanks at a side where an image stands.
func trimmed(content markdown.Content, before, after bool) markdown.Content {
	content = slices.Clone(content)
	for before && len(content) > 0 {
		if content[0].Text = strings.TrimLeft(content[0].Text, " \n"); content[0].Text != "" {
			break
		}
		content = content[1:]
	}
	for after && len(content) > 0 {
		last := &content[len(content)-1]
		if last.Text = strings.TrimRight(last.Text, " \n"); last.Text != "" {
			break
		}
		content = content[:len(content)-1]
	}
	return content
}

// phrase returns content as text alone, with descriptions in place of images.
func (g *page) phrase(content markdown.Content, st style.Style) *element.Element {
	p := phrase{Props: widget.Props{Style: st}, spans: make([]text.Span, len(content)), open: g.calls.follow}
	for i := range content {
		in := &content[i]
		p.spans[i] = g.span(in)
		if in.Link != nil && in.Link.Title != "" && p.spans[i].Link != "" {
			if p.titles == nil {
				p.titles = make(map[string]string)
			}
			p.titles[p.spans[i].Link] = in.Link.Title
		}
	}
	return p.element()
}

// follow opens a link in the way that the last render says.
func (c *calls) follow(url string) { c.open(url) }

// span returns an inline in its ink.
func (g *page) span(in *markdown.Inline) text.Span {
	s := text.Span{Text: in.Text}
	if in.Emphasis {
		s.Attrs |= style.Italic
	}
	if in.Strong {
		s.Attrs |= style.Bold
	}
	if in.Strikethrough {
		s.Attrs |= style.Strikethrough
	}
	switch in.Kind {
	case markdown.CodeSpan:
		s.FG, s.BG = g.th.FGHighlight, g.band // A patch of its own, as code has on a page.
	case markdown.HTMLTag:
		s.FG = g.th.FGSecondary
	case markdown.Image:
		s.Text = g.describe(in)
		s.FG = g.th.FGSecondary
		s.Attrs |= style.Italic
	}
	if in.Link != nil {
		s.FG, s.Underline = g.th.Primary, style.UnderlineSingle
		s.Link = markdown.Resolve(g.base, in.Link.URL)
	}
	return s
}

// describe returns what shows in place of an image.
func (g *page) describe(in *markdown.Inline) string {
	if about := cmp.Or(strings.TrimSpace(in.Text), in.Title, in.Source); about != "" {
		return "[" + g.image + ": " + about + "]"
	}
	return "[" + g.image + "]"
}

// width returns how many cells content takes up in the longest of its lines, and in the longest of its words.
func (g *page) width(content markdown.Content) (widest, word int) {
	spans := make([]text.Span, len(content))
	for i := range content {
		spans[i].Text = content[i].Text
		if content[i].Kind == markdown.Image {
			spans[i].Text = g.describe(&content[i])
		}
	}
	return typeset.MaxWidth(spans), typeset.MinWidth(spans, style.WrapWord)
}

// picture is the props of an image in a document.
type picture struct {
	*markdown.Inline
	page *page
	ink  style.Ink // That of the text around it.
}

// The most cells that an image in a document takes up.
const (
	pictureColumns = 60
	pictureRows    = 16
)

func renderPicture(c *state.Ctx, p picture) element.Node {
	load, source := p.page.calls.load, markdown.Resolve(p.page.base, p.Source)
	loading := state.UseResource(c, func(ctx context.Context) (image.Image, error) {
		img, err := load(ctx, source)
		if err != nil {
			return nil, nil // Its description says all there is to say.
		}
		return img, nil
	}, state.On(source))
	description := p.page.phrase(markdown.Content{*p.Inline}, style.Style{Ink: p.ink})
	return element.Suspense(description,
		widget.Render("LoadedImage", "", renderLoaded, loaded{p, loading, description}))
}

// loaded is the props of an image that waits for what is loading.
type loaded struct {
	picture
	loading     *state.Resource[image.Image]
	description *element.Element
}

func renderLoaded(c *state.Ctx, p loaded) element.Node {
	img := state.Use(c, p.loading)
	if img == nil || img.Bounds().Empty() {
		return p.description
	}
	props := draw.ImageProps{Source: img}
	props.Label, props.Tooltip = p.Text, p.Title
	pixels := state.Use(c, app.Current).Capabilities().Cell
	if pixels.X <= 0 || pixels.Y <= 0 {
		pixels = image.Pt(10, 20)
	}
	own := img.Bounds().Size()
	size := graphics.CellSize(own, pixels, style.Size{
		W: min((own.X+pixels.X-1)/pixels.X, pictureColumns), H: min((own.Y+pixels.Y-1)/pixels.Y, pictureRows),
	})
	props.Style = style.Style{Width: style.Cells(size.W), MaxWidth: style.Full}
	if p.Link != nil {
		if url := markdown.Resolve(p.page.base, p.Link.URL); url != "" {
			props.MouseShape = style.MouseShapePointer
			props.Tooltip = cmp.Or(p.Link.Title, p.Title)
			props.OnClick = func(ev *event.MouseEvent) {
				ev.StopPropagation()
				p.page.calls.open(url)
			}
		}
	}
	return draw.Image(props)
}
