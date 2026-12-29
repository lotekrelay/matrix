package guide

import (
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"strings"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/text"
)

// Chapter is a part of the guide: pages on one subject, in the order to read them. Each has a package of its own, which
// embeds its source files so that the guide can show them.
type Chapter struct {
	Title   string
	Sources fs.FS // The source files of the package, which the examples name.
	Pages   []Page
}

// Page explains one thing.
type Page struct {
	ID       string   // Name for the command line, such as "state". No other page of the guide has it.
	Title    string   // Heading.
	Prose    []string // What it says: Markdown, a paragraph each.
	Examples []Example

	// Cover is a picture that the page shows in place of its text and the code of its example, beside the preview. A
	// page with one is a cover: the line at the top does not say where the reader is.
	Cover element.Node

	Aside element.Node // What the page shows below its preview, in place of the behavior of the example.
}

// Example is a source file that the guide shows, together with what the code in it makes.
type Example struct {
	Title   string
	File    string       // Name of the file in the Sources of the chapter.
	Preview element.Node // What the code shows, to be mounted beside it. Without one there is only the code.
}

// Guide is chapters that have been checked, with the code of their examples at hand.
type Guide struct {
	pages   []page // Of all chapters, in order.
	longest int    // Cells of the longest title of a page or a chapter.
}

// page is a [Page] with all there is to show of it.
type page struct {
	Page
	chapter  string
	prose    string
	examples []example
}

// example is an [Example] with its code.
type example struct {
	Example
	key   string // Identity among the examples of all pages.
	whole string // The file.
	code  string // The file from below its imports.
}

// New returns the guide that chapters make. The error names every page without an ID or with that of another, and every
// file that is missing or is not Go.
func New(chapters ...Chapter) (*Guide, error) {
	g, known, errs := new(Guide), make(map[string]bool), []error(nil)
	for _, chapter := range chapters {
		for _, p := range chapter.Pages {
			if p.ID == "" || known[p.ID] {
				errs = append(errs, fmt.Errorf("chapter %q: page %q needs an ID of its own, not %q",
					chapter.Title, p.Title, p.ID))
			}
			known[p.ID] = true
			g.longest = max(g.longest, text.Width(p.Title), text.Width(chapter.Title))
			shown := page{Page: p, chapter: chapter.Title, prose: strings.Join(p.Prose, "\n\n")}
			for i, x := range p.Examples {
				whole, code, err := read(chapter.Sources, x.File)
				if err != nil {
					errs = append(errs, fmt.Errorf("page %q, example %q: %w", p.ID, x.Title, err))
				}
				shown.examples = append(shown.examples, example{
					Example: x, key: fmt.Sprintf("%s/%d", p.ID, i), whole: whole, code: code,
				})
			}
			g.pages = append(g.pages, shown)
		}
	}
	if len(g.pages) == 0 {
		errs = append(errs, errors.New("the guide has no pages"))
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return g, nil
}

// read returns a source file, and what of it is below the imports.
func read(sources fs.FS, name string) (whole, code string, err error) {
	if sources == nil {
		return "", "", fmt.Errorf("%s: the chapter has no sources", name)
	}
	content, err := fs.ReadFile(sources, name)
	if err != nil {
		return "", "", err
	}
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, name, content, parser.ImportsOnly)
	if err != nil {
		return "", "", err
	}
	end := file.Name.End()
	if n := len(file.Decls); n > 0 {
		end = file.Decls[n-1].End()
	}
	whole = string(content)
	return whole, strings.TrimSpace(whole[files.Position(end).Offset:]), nil
}

// PageIDs returns the IDs of all pages in order.
func (g *Guide) PageIDs() []string {
	ids := make([]string, len(g.pages))
	for i := range g.pages {
		ids[i] = g.pages[i].ID
	}
	return ids
}

// source returns the code to show: all of the file, or what is below its imports.
func (x *example) source(whole bool) string {
	if whole {
		return x.whole
	}
	return x.code
}
