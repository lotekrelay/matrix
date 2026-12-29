package guide

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"strings"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/text"
)

// Chapter groups related guide pages and embeds their Go source files so the
// viewer can display example code alongside each live preview.
type Chapter struct {
	Title   string
	Sources fs.FS
	Pages   []Page
}

// Page describes one topic in the guide.
type Page struct {
	ID       string   // Unique CLI identifier, such as "state".
	Title    string   // Page heading shown in the sidebar and header.
	Prose    []string // Markdown paragraphs.
	Examples []Example

	// Cover replaces the prose and code panes on cover pages and suppresses
	// the breadcrumb in the header.
	Cover element.Node

	// Aside replaces the behavior panel below the preview when non-nil.
	Aside element.Node
}

// Example pairs a runnable preview with its source code in the chapter.
type Example struct {
	Title   string
	File    string       // File name within Chapter.Sources.
	Symbols []string     // Top-level declarations to display; empty shows everything after imports.
	Preview element.Node // Live preview mounted beside the code, or nil for code-only examples.
}

// Guide holds validated chapters and pre-extracted example source code.
type Guide struct {
	pages   []page
	longest int // Cell width of the longest page or chapter title.
}

type page struct {
	Page
	chapter  string
	prose    string
	examples []example
}

type example struct {
	Example
	key   string
	whole string
	code  string
}

// New validates chapters and extracts the source code for every example.
func New(chapters ...Chapter) (*Guide, error) {
	g := new(Guide)
	known := make(map[string]bool)
	var errs []error

	for _, chapter := range chapters {
		// Track which top-level symbols each example explicitly claims per file
		// so AST extraction does not pull in sibling examples from the same file.
		claimsByFile := make(map[string]map[string]int)
		for _, p := range chapter.Pages {
			for _, x := range p.Examples {
				if len(x.Symbols) == 0 {
					continue
				}
				m := claimsByFile[x.File]
				if m == nil {
					m = make(map[string]int)
					claimsByFile[x.File] = m
				}
				for _, sym := range x.Symbols {
					m[sym]++
				}
			}
		}

		for _, p := range chapter.Pages {
			if p.ID == "" || known[p.ID] {
				errs = append(errs, fmt.Errorf("chapter %q: page %q requires a unique non-empty ID, got %q",
					chapter.Title, p.Title, p.ID))
			}
			known[p.ID] = true
			g.longest = max(g.longest, text.Width(p.Title), text.Width(chapter.Title))
			shown := page{Page: p, chapter: chapter.Title, prose: strings.Join(p.Prose, "\n\n")}

			for i, x := range p.Examples {
				ownedElsewhere := make(map[string]bool)
				if all := claimsByFile[x.File]; len(all) > 0 {
					own := make(map[string]bool, len(x.Symbols))
					for _, sym := range x.Symbols {
						own[sym] = true
					}
					for sym := range all {
						if !own[sym] {
							ownedElsewhere[sym] = true
						}
					}
				}
				whole, code, err := readSource(chapter.Sources, x.File, x.Symbols, ownedElsewhere)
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
		errs = append(errs, errors.New("guide has no pages"))
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return g, nil
}

// PageIDs returns all page IDs in display order.
func (g *Guide) PageIDs() []string {
	ids := make([]string, len(g.pages))
	for i := range g.pages {
		ids[i] = g.pages[i].ID
	}
	return ids
}

// ExampleCode returns the extracted source code for the named example on pageID.
func (g *Guide) ExampleCode(pageID, title string) (string, bool) {
	for i := range g.pages {
		if g.pages[i].ID != pageID {
			continue
		}
		for j := range g.pages[i].examples {
			if g.pages[i].examples[j].Title == title {
				return g.pages[i].examples[j].code, true
			}
		}
	}
	return "", false
}

func (x *example) source(whole bool) string {
	if whole {
		return x.whole
	}
	return x.code
}

type declInfo struct {
	names []string
	refs  map[string]bool
	start int
	end   int
}

// readSource reads name from sources and extracts either the declarations
// reachable from roots (plus their same-file helpers) or the entire file body
// after imports when roots is empty.
func readSource(sources fs.FS, name string, roots []string, ownedElsewhere map[string]bool) (whole, code string, err error) {
	if sources == nil {
		return "", "", fmt.Errorf("%s: chapter has no embedded sources", name)
	}
	content, err := fs.ReadFile(sources, name)
	if err != nil {
		return "", "", err
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, name, content, parser.ParseComments)
	if err != nil {
		return "", "", err
	}
	whole = string(content)

	if len(roots) == 0 {
		end := file.Name.End()
		for _, d := range file.Decls {
			if gd, ok := d.(*ast.GenDecl); ok && gd.Tok == token.IMPORT {
				end = gd.End()
			}
		}
		return whole, strings.TrimSpace(whole[fset.Position(end).Offset:]), nil
	}

	var decls []declInfo
	byName := make(map[string][]int)

	for _, d := range file.Decls {
		if gd, ok := d.(*ast.GenDecl); ok && gd.Tok == token.IMPORT {
			continue
		}
		names := declNames(d)
		startPos := d.Pos()
		if doc := declDoc(d); doc != nil {
			startPos = doc.Pos()
		}
		endPos := trailingCommentEnd(fset, file.Comments, d.End())

		info := declInfo{
			names: names,
			refs:  collectRefs(d),
			start: fset.Position(startPos).Offset,
			end:   fset.Position(endPos).Offset,
		}
		idx := len(decls)
		decls = append(decls, info)
		for _, n := range names {
			byName[n] = append(byName[n], idx)
		}
	}

	selected := make([]bool, len(decls))
	var queue []int
	for _, root := range roots {
		idxs, ok := byName[root]
		if !ok {
			return "", "", fmt.Errorf("%s: symbol %q not found", name, root)
		}
		for _, idx := range idxs {
			if !selected[idx] {
				selected[idx] = true
				queue = append(queue, idx)
			}
		}
	}

	declOwnedElsewhere := func(idx int) bool {
		for _, n := range decls[idx].names {
			if ownedElsewhere[n] {
				return true
			}
		}
		return false
	}

	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for ref := range decls[cur].refs {
			if ownedElsewhere[ref] {
				continue
			}
			for _, dep := range byName[ref] {
				if selected[dep] || declOwnedElsewhere(dep) {
					continue
				}
				selected[dep] = true
				queue = append(queue, dep)
			}
		}
	}

	var parts []string
	for i, d := range decls {
		if selected[i] {
			parts = append(parts, strings.TrimSpace(whole[d.start:d.end]))
		}
	}
	return whole, strings.Join(parts, "\n\n"), nil
}

func declDoc(d ast.Decl) *ast.CommentGroup {
	switch d := d.(type) {
	case *ast.FuncDecl:
		return d.Doc
	case *ast.GenDecl:
		return d.Doc
	default:
		return nil
	}
}

func declNames(d ast.Decl) []string {
	switch d := d.(type) {
	case *ast.FuncDecl:
		if d.Recv != nil && len(d.Recv.List) > 0 {
			if recv := recvBaseType(d.Recv.List[0].Type); recv != "" {
				return []string{recv}
			}
		}
		return []string{d.Name.Name}
	case *ast.GenDecl:
		var names []string
		for _, spec := range d.Specs {
			switch s := spec.(type) {
			case *ast.TypeSpec:
				names = append(names, s.Name.Name)
			case *ast.ValueSpec:
				for _, id := range s.Names {
					if id.Name != "_" {
						names = append(names, id.Name)
					}
				}
			}
		}
		return names
	default:
		return nil
	}
}

func recvBaseType(expr ast.Expr) string {
	for {
		switch e := expr.(type) {
		case *ast.StarExpr:
			expr = e.X
		case *ast.IndexExpr:
			expr = e.X
		case *ast.IndexListExpr:
			expr = e.X
		case *ast.Ident:
			return e.Name
		default:
			return ""
		}
	}
}

func trailingCommentEnd(fset *token.FileSet, groups []*ast.CommentGroup, end token.Pos) token.Pos {
	endLine := fset.Position(end).Line
	for _, cg := range groups {
		if cg.Pos() > end && fset.Position(cg.Pos()).Line == endLine {
			end = cg.End()
		}
	}
	return end
}

// collectRefs walks d and returns all referenced identifier names, excluding
// selector field names and struct composite-literal keys.
func collectRefs(d ast.Decl) map[string]bool {
	refs := make(map[string]bool)
	var walk func(n ast.Node, inStructLit bool)
	walk = func(n ast.Node, inStructLit bool) {
		if n == nil {
			return
		}
		switch node := n.(type) {
		case *ast.SelectorExpr:
			walk(node.X, false)
			return
		case *ast.CompositeLit:
			walk(node.Type, false)
			isStruct := true
			switch node.Type.(type) {
			case *ast.MapType, *ast.ArrayType:
				isStruct = false
			}
			for _, elt := range node.Elts {
				walk(elt, isStruct)
			}
			return
		case *ast.KeyValueExpr:
			if !inStructLit {
				walk(node.Key, false)
			} else if _, isIdent := node.Key.(*ast.Ident); !isIdent {
				walk(node.Key, false)
			}
			walk(node.Value, false)
			return
		case *ast.Ident:
			if node.Name != "_" {
				refs[node.Name] = true
			}
			return
		}
		ast.Inspect(n, func(child ast.Node) bool {
			if child == nil || child == n {
				return true
			}
			walk(child, false)
			return false
		})
	}
	walk(d, false)
	return refs
}
