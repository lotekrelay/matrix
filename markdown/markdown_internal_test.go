package markdown

import (
	"strings"
	"testing"
	"time"

	"github.com/nickheyer/matrix"
)

func TestParserDoSLinearTime(t *testing.T) {
	th := matrix.DefaultDarkTheme()
	base := matrix.NewStyle().FGColor(th.FG)

	blockCases := []struct {
		name string
		src  string
	}{
		{
			name: "nested_blockquotes_20x20",
			src:  strings.Repeat(strings.Repeat("> ", 20)+"x\nx\n", 20),
		},
		{
			name: "alternating_blockquote_lazy_10k",
			src:  strings.Repeat("> x\nx\n", 10000),
		},
		{
			name: "nested_lists_20x20",
			src:  strings.Repeat(strings.Repeat("- ", 20)+"x\nx\n", 20),
		},
		{
			name: "alternating_list_lazy_10k",
			src:  strings.Repeat("- x\nx\n", 10000),
		},
		{
			name: "list_item_indented_lazy_10k",
			src:  "- x\n" + strings.Repeat("  x\nx\n", 10000),
		},
		{
			name: "nested_single_list_item_20x20",
			src:  strings.Repeat("- ", 20) + "x\n" + strings.Repeat(strings.Repeat("  ", 20)+"x\nx\n", 20),
		},
		{
			name: "table_backticks_20k",
			src:  "| " + strings.Repeat("`a ", 20000) + " |\n| --- |",
		},
		{
			name: "table_5000_cols_x_5000_rows",
			src:  strings.Repeat("a|", 5000) + "\n" + strings.Repeat("-|", 5000) + "\n" + strings.Repeat("|\n", 5000),
		},
		{
			name: "table_128_cols_x_5000_rows",
			src:  strings.Repeat("a|", 128) + "\n" + strings.Repeat("-|", 128) + "\n" + strings.Repeat("|\n", 5000),
		},
	}

	for _, tc := range blockCases {
		t.Run("block/"+tc.name, func(t *testing.T) {
			start := time.Now()
			blocks := parseMarkdown(tc.src)
			dur := time.Since(start)
			t.Logf("%s: %v (%d top-level blocks)", tc.name, dur, len(blocks))
			if len(blocks) == 0 {
				t.Fatalf("%s: expected non-empty blocks", tc.name)
			}
			if dur > 500*time.Millisecond {
				t.Fatalf("%s: parseMarkdown took %v (want <= 500ms)", tc.name, dur)
			}
		})
	}

	inlineCases := []struct {
		name string
		src  string
	}{
		{
			name: "unmatched_open_brackets_50k",
			src:  strings.Repeat("[", 50000),
		},
		{
			name: "unmatched_image_brackets_50k",
			src:  strings.Repeat("![", 50000),
		},
		{
			name: "balanced_brackets_no_paren_25k",
			src:  strings.Repeat("[", 25000) + strings.Repeat("]", 25000),
		},
		{
			name: "nested_brackets_trailing_link_25k",
			src:  strings.Repeat("[", 25000) + "a](https://example.com)",
		},
		{
			name: "unclosed_link_parens_20k",
			src:  strings.Repeat("[a](", 20000) + ")",
		},
		{
			name: "unclosed_angle_dest_20k",
			src:  strings.Repeat("[a](<", 20000) + ">)",
		},
		{
			name: "unmatched_angle_brackets_50k",
			src:  strings.Repeat("<", 50000),
		},
		{
			name: "angle_brackets_trailing_gt_50k",
			src:  strings.Repeat("<", 50000) + ">",
		},
		{
			name: "bare_autolink_trailing_parens_50k",
			src:  "https://example.com/" + strings.Repeat(")", 50000),
		},
		{
			name: "bare_autolink_c1_ctrl_10k",
			src:  strings.Repeat("www.(", 10000) + "\u0080",
		},
		{
			name: "unmatched_star_emphasis_30k",
			src:  strings.Repeat("*a ", 30000),
		},
		{
			name: "unmatched_underscore_emphasis_30k",
			src:  strings.Repeat("_a ", 30000),
		},
		{
			name: "unmatched_strikethrough_30k",
			src:  strings.Repeat("~~a ", 30000),
		},
		{
			name: "unmatched_triple_star_30k",
			src:  strings.Repeat("***a ", 30000),
		},
		{
			name: "unmatched_long_backticks_65",
			src:  "x " + strings.Repeat(strings.Repeat("`", 65)+" ", 500),
		},
		{
			name: "backtick_in_link_title_star_10k",
			src:  strings.Repeat("*[a](u \"`\") ", 10000),
		},
		{
			name: "backtick_in_link_title_bracket_10k",
			src:  strings.Repeat("[x [a](u \"`\") ", 10000),
		},
	}

	for _, tc := range inlineCases {
		t.Run("inline/"+tc.name, func(t *testing.T) {
			start := time.Now()
			inlines := parseInline(tc.src, base, th, "")
			dur := time.Since(start)
			t.Logf("%s: %v (%d inline items)", tc.name, dur, len(inlines))
			if len(inlines) == 0 {
				t.Fatalf("%s: expected non-empty inline output", tc.name)
			}
			if dur > 500*time.Millisecond {
				t.Fatalf("%s: parseInline took %v (want <= 500ms)", tc.name, dur)
			}
		})
	}
}

func TestGFMTableSafetyCaps(t *testing.T) {
	t.Run("5000_cols_x_5000_rows_falls_back_to_paragraph", func(t *testing.T) {
		src := strings.Repeat("a|", 5000) + "\n" + strings.Repeat("-|", 5000) + "\n" + strings.Repeat("|\n", 5000)
		start := time.Now()
		blocks := parseMarkdown(src)
		dur := time.Since(start)
		t.Logf("5000x5000 table DoS parseMarkdown: %v (%d blocks)", dur, len(blocks))
		if dur > 500*time.Millisecond {
			t.Fatalf("parseMarkdown took %v (want fast fallback)", dur)
		}
		for i, blk := range blocks {
			if blk.kind == mdBlockTable {
				t.Fatalf("block %d: expected >maxTableCols (%d) input to fall back to paragraph, got table with %d cols", i, maxTableCols, len(blk.aligns))
			}
		}
	})

	t.Run("over_max_cols_falls_back_to_paragraph", func(t *testing.T) {
		cols := maxTableCols + 1
		src := strings.Repeat("a|", cols) + "\n" + strings.Repeat("-|", cols) + "\n" + strings.Repeat("v|", cols)
		blocks := parseMarkdown(src)
		if len(blocks) != 1 || blocks[0].kind != mdBlockParagraph {
			t.Fatalf("expected single paragraph fallback for %d cols, got %d blocks (kind0=%v)", cols, len(blocks), blocks[0].kind)
		}
	})

	t.Run("max_cols_body_rows_capped_by_cell_budget", func(t *testing.T) {
		src := strings.Repeat("a|", maxTableCols) + "\n" + strings.Repeat("-|", maxTableCols) + "\n" + strings.Repeat("|\n", 5000)
		blocks := parseMarkdown(src)
		if len(blocks) < 2 {
			t.Fatalf("expected capped table plus trailing paragraph block, got %d block(s)", len(blocks))
		}
		tbl := blocks[0]
		if tbl.kind != mdBlockTable {
			t.Fatalf("block 0: got kind %v, want mdBlockTable", tbl.kind)
		}
		if len(tbl.aligns) != maxTableCols {
			t.Fatalf("got %d cols, want %d", len(tbl.aligns), maxTableCols)
		}
		totalCells := len(tbl.aligns) * (len(tbl.rows) + 1)
		if totalCells > maxTableCells {
			t.Fatalf("table cell count %d exceeds maxTableCells %d", totalCells, maxTableCells)
		}
		wantRows := maxTableCells/maxTableCols - 1
		if len(tbl.rows) != wantRows {
			t.Fatalf("got %d body rows, want %d", len(tbl.rows), wantRows)
		}
		if blocks[1].kind != mdBlockParagraph {
			t.Fatalf("block 1: expected remaining lines as paragraph, got kind %v", blocks[1].kind)
		}
	})
}

func TestInlineBacktickInLinkAndAutolinkCacheInvalidation(t *testing.T) {
	th := matrix.DefaultDarkTheme()
	base := matrix.NewStyle().FGColor(th.FG)

	t.Run("emphasis_after_backtick_in_link_title", func(t *testing.T) {
		src := "*unclosed [link](https://example.com \"`\") and *italic* `code`"
		items := parseInline(src, base, th, "")
		foundItalic := false
		foundCode := false
		for _, it := range items {
			if it.kind != mdInlineSpan {
				continue
			}
			if it.span.Text == "italic" && it.span.Style.Attrs.Has(matrix.AttrItalic) {
				foundItalic = true
			}
			if it.span.Text == "code" && it.span.Style.BG == th.BGInset {
				foundCode = true
			}
		}
		if !foundItalic {
			t.Fatalf("expected italic span for *italic*, got %+v", items)
		}
		if !foundCode {
			t.Fatalf("expected inline code span for `code`, got %+v", items)
		}
	})

	t.Run("link_after_backtick_in_link_title", func(t *testing.T) {
		src := "[note [docs](https://example.com \"`\") and [home](https://example.com) `code`"
		items := parseInline(src, base, th, "")
		foundHome := false
		foundCode := false
		for _, it := range items {
			if it.kind != mdInlineSpan {
				continue
			}
			if it.span.Text == "home" && it.span.Style.LinkURL == "https://example.com" {
				foundHome = true
			}
			if it.span.Text == "code" && it.span.Style.BG == th.BGInset {
				foundCode = true
			}
		}
		if !foundHome {
			t.Fatalf("expected home link to https://example.com, got %+v", items)
		}
		if !foundCode {
			t.Fatalf("expected inline code span for `code`, got %+v", items)
		}
	})

	t.Run("image_and_autolinks_with_backtick", func(t *testing.T) {
		cases := []struct {
			name string
			src  string
			want string
			link bool
		}{
			{
				name: "image_title_emphasis",
				src:  "*unclosed ![img](https://example.com \"`\") and *italic* `code`",
				want: "italic",
			},
			{
				name: "angle_autolink_emphasis",
				src:  "*unclosed <https://example.com/`> and *italic* `code`",
				want: "italic",
			},
			{
				name: "bare_autolink_emphasis",
				src:  "*unclosed https://example.com/`a and *italic* `code`",
				want: "italic",
			},
			{
				name: "angle_autolink_link",
				src:  "[note <https://example.com/`> and [home](https://example.com) `code`",
				want: "home",
				link: true,
			},
			{
				name: "bare_autolink_link",
				src:  "[note https://example.com/`a and [home](https://example.com) `code`",
				want: "home",
				link: true,
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				items := parseInline(tc.src, base, th, "")
				matched := false
				for _, it := range items {
					if it.kind != mdInlineSpan || it.span.Text != tc.want {
						continue
					}
					if tc.link && it.span.Style.LinkURL == "https://example.com" {
						matched = true
					}
					if !tc.link && it.span.Style.Attrs.Has(matrix.AttrItalic) {
						matched = true
					}
				}
				if !matched {
					t.Fatalf("case %s: did not find expected %q span in %+v", tc.name, tc.want, items)
				}
			})
		}
	})
}

func TestOpenParaTrackerAndBlockquoteEdgeCases(t *testing.T) {
	t.Run("quoted_empty_task_items_reject_lazy", func(t *testing.T) {
		for _, prefix := range []string{"- [ ]", "- [x]", "- [X]"} {
			blocks := parseMarkdown("> " + prefix + "\nlazy")
			if len(blocks) != 2 {
				t.Fatalf("%q: got %d blocks, want 2 (blockquote + paragraph): %+v", prefix, len(blocks), blocks)
			}
			if blocks[0].kind != mdBlockQuote || blocks[1].kind != mdBlockParagraph || blocks[1].text != "lazy" {
				t.Fatalf("%q: unexpected blocks: %+v", prefix, blocks)
			}
		}
	})

	t.Run("quoted_second_empty_task_item_rejects_lazy", func(t *testing.T) {
		blocks := parseMarkdown("> - first\n> - [ ]\nlazy")
		if len(blocks) != 2 || blocks[0].kind != mdBlockQuote || blocks[1].kind != mdBlockParagraph || blocks[1].text != "lazy" {
			t.Fatalf("unexpected blocks: %+v", blocks)
		}
	})

	t.Run("quoted_task_item_with_fenced_code_rejects_lazy", func(t *testing.T) {
		for _, src := range []string{
			"> - [ ] ```go\nlazy",
			"> - [ ] ```go\n>   x\nlazy",
		} {
			blocks := parseMarkdown(src)
			if len(blocks) != 2 || blocks[0].kind != mdBlockQuote || blocks[1].kind != mdBlockParagraph || blocks[1].text != "lazy" {
				t.Fatalf("%q: expected blockquote + outside paragraph 'lazy', got %+v", src, blocks)
			}
			if len(blocks[0].children) != 1 || blocks[0].children[0].kind != mdBlockList {
				t.Fatalf("%q: expected list inside blockquote, got %+v", src, blocks[0].children)
			}
			item := blocks[0].children[0].items[0]
			if item.task != mdTaskUnchecked || len(item.children) != 1 || item.children[0].kind != mdBlockCode {
				t.Fatalf("%q: expected unchecked task item with fenced code block, got %+v", src, item)
			}
		}
	})

	t.Run("quoted_task_item_fenced_code_followed_by_unindented_quote_line", func(t *testing.T) {
		blocks := parseMarkdown("> - [ ] ```go\n> x\nlazy")
		if len(blocks) != 1 || blocks[0].kind != mdBlockQuote {
			t.Fatalf("expected 1 blockquote, got %+v", blocks)
		}
		if len(blocks[0].children) != 2 || blocks[0].children[0].kind != mdBlockList || blocks[0].children[1].kind != mdBlockParagraph {
			t.Fatalf("expected list (fenced code) + paragraph inside blockquote, got %+v", blocks[0].children)
		}
		codeBlk := blocks[0].children[0].items[0].children[0]
		if codeBlk.kind != mdBlockCode || codeBlk.code != "" {
			t.Fatalf("expected empty fenced code block (not swallowing x/lazy), got %+v", codeBlk)
		}
		if blocks[0].children[1].text != "x lazy" {
			t.Fatalf("expected paragraph 'x lazy' inside blockquote, got %q", blocks[0].children[1].text)
		}
	})

	t.Run("top_level_empty_task_item_rejects_lazy", func(t *testing.T) {
		blocks := parseMarkdown("- [ ]\nlazy")
		if len(blocks) != 2 || blocks[0].kind != mdBlockList || blocks[1].kind != mdBlockParagraph || blocks[1].text != "lazy" {
			t.Fatalf("unexpected blocks: %+v", blocks)
		}
	})

	t.Run("quoted_nonempty_task_item_still_accepts_lazy", func(t *testing.T) {
		blocks := parseMarkdown("> - [ ] open\nlazy")
		if len(blocks) != 1 || blocks[0].kind != mdBlockQuote {
			t.Fatalf("expected single blockquote, got %+v", blocks)
		}
		got := blocks[0].children[0].items[0].children[0].text
		if got != "open lazy" {
			t.Fatalf("got %q, want %q", got, "open lazy")
		}
	})

	t.Run("blockquote_lazy_line_forming_table_stops_following_lazy", func(t *testing.T) {
		blocks := parseMarkdown("> a | b\n--- | ---\nlazy")
		if len(blocks) != 2 {
			t.Fatalf("got %d blocks, want 2 (blockquote with table + paragraph 'lazy'): %+v", len(blocks), blocks)
		}
		if blocks[0].kind != mdBlockQuote || len(blocks[0].children) != 1 || blocks[0].children[0].kind != mdBlockTable {
			t.Fatalf("expected blockquote containing single table, got %+v", blocks[0])
		}
		if blocks[1].kind != mdBlockParagraph || blocks[1].text != "lazy" {
			t.Fatalf("expected top-level paragraph 'lazy', got %+v", blocks[1])
		}
	})

	t.Run("nested_blockquote_and_list_lazy_table_stops_following_lazy", func(t *testing.T) {
		bq := parseMarkdown("> > a | b\n--- | ---\nlazy")
		if len(bq) != 2 || bq[0].kind != mdBlockQuote || bq[1].kind != mdBlockParagraph || bq[1].text != "lazy" {
			t.Fatalf("nested blockquote: unexpected blocks %+v", bq)
		}
		lst := parseMarkdown("- x\n  a | b\n--- | ---\nlazy")
		if len(lst) != 2 || lst[0].kind != mdBlockList || lst[1].kind != mdBlockParagraph || lst[1].text != "lazy" {
			t.Fatalf("list: unexpected blocks %+v", lst)
		}
	})

	t.Run("nested_blockquote_lazy_table_then_indented_code_rejects_lazy", func(t *testing.T) {
		blocks := parseMarkdown("> > a | b\n> --- | ---\n>     indented\nlazy")
		if len(blocks) != 2 {
			t.Fatalf("got %d blocks, want 2 (blockquote + top-level paragraph 'lazy'): %+v", len(blocks), blocks)
		}
		if blocks[0].kind != mdBlockQuote {
			t.Fatalf("block 0: got kind %v, want mdBlockQuote", blocks[0].kind)
		}
		if len(blocks[0].children) != 2 || blocks[0].children[0].kind != mdBlockQuote || blocks[0].children[1].kind != mdBlockCode {
			t.Fatalf("outer blockquote children: want [nested blockquote, indented code], got %+v", blocks[0].children)
		}
		if blocks[1].kind != mdBlockParagraph || blocks[1].text != "lazy" {
			t.Fatalf("block 1: want top-level paragraph 'lazy', got %+v", blocks[1])
		}
	})

	t.Run("nested_blockquote_lazy_table_then_paragraph_accepts_lazy", func(t *testing.T) {
		blocks := parseMarkdown("> > a | b\n> --- | ---\n> x | y\nlazy")
		if len(blocks) != 1 || blocks[0].kind != mdBlockQuote {
			t.Fatalf("got %d blocks, want 1 blockquote: %+v", len(blocks), blocks)
		}
		if len(blocks[0].children) != 2 || blocks[0].children[0].kind != mdBlockQuote || blocks[0].children[1].kind != mdBlockParagraph {
			t.Fatalf("outer blockquote children: want [nested blockquote, paragraph], got %+v", blocks[0].children)
		}
		if got := blocks[0].children[1].text; got != "x | y lazy" {
			t.Fatalf("outer blockquote trailing paragraph = %q, want %q", got, "x | y lazy")
		}
	})

	t.Run("quoted_list_lazy_table_with_indented_delim_then_code_rejects_lazy", func(t *testing.T) {
		blocks := parseMarkdown("> - x\n> a | b\n>   --- | ---\n>     code\nlazy")
		if len(blocks) != 2 {
			t.Fatalf("got %d blocks, want 2 (blockquote + top-level paragraph 'lazy'): %+v", len(blocks), blocks)
		}
		if blocks[0].kind != mdBlockQuote {
			t.Fatalf("block 0: got kind %v, want mdBlockQuote", blocks[0].kind)
		}
		if len(blocks[0].children) != 3 ||
			blocks[0].children[0].kind != mdBlockList ||
			blocks[0].children[1].kind != mdBlockTable ||
			blocks[0].children[2].kind != mdBlockCode {
			t.Fatalf("outer blockquote children: want [list, table, code], got %+v", blocks[0].children)
		}
		if blocks[1].kind != mdBlockParagraph || blocks[1].text != "lazy" {
			t.Fatalf("block 1: want top-level paragraph 'lazy', got %+v", blocks[1])
		}
	})

	t.Run("quoted_list_lazy_table_then_paragraph_accepts_lazy", func(t *testing.T) {
		blocks := parseMarkdown("> - x\n>   a | b\n> --- | ---\n> x | y\nlazy")
		if len(blocks) != 1 || blocks[0].kind != mdBlockQuote {
			t.Fatalf("got %d blocks, want 1 blockquote: %+v", len(blocks), blocks)
		}
		if len(blocks[0].children) != 2 || blocks[0].children[0].kind != mdBlockList || blocks[0].children[1].kind != mdBlockParagraph {
			t.Fatalf("outer blockquote children: want [list, paragraph], got %+v", blocks[0].children)
		}
		if got := blocks[0].children[1].text; got != "x | y lazy" {
			t.Fatalf("outer blockquote trailing paragraph = %q, want %q", got, "x | y lazy")
		}
	})

	t.Run("quoted_list_marker_table_header_rejects_lazy", func(t *testing.T) {
		blocks := parseMarkdown("> - a | b\n> --- | ---\n> x | y\nlazy")
		if len(blocks) != 2 {
			t.Fatalf("got %d blocks, want 2 (blockquote with table + paragraph 'lazy'): %+v", len(blocks), blocks)
		}
		if blocks[0].kind != mdBlockQuote || len(blocks[0].children) != 1 || blocks[0].children[0].kind != mdBlockTable {
			t.Fatalf("block 0: want blockquote containing single table, got %+v", blocks[0])
		}
		if blocks[1].kind != mdBlockParagraph || blocks[1].text != "lazy" {
			t.Fatalf("block 1: want top-level paragraph 'lazy', got %+v", blocks[1])
		}
	})

	t.Run("tab_indented_table_header_and_delimiter_are_not_tables", func(t *testing.T) {
		t.Run("quoted_tab_header_matches_openParaTracker", func(t *testing.T) {
			blocks := parseMarkdown("> \ta | b\n> --- | ---\n> x | y\nlazy")
			if len(blocks) != 1 || blocks[0].kind != mdBlockQuote {
				t.Fatalf("got %d blocks, want 1 blockquote: %+v", len(blocks), blocks)
			}
			children := blocks[0].children
			if len(children) != 2 || children[0].kind != mdBlockCode || children[1].kind != mdBlockParagraph {
				t.Fatalf("blockquote children: want [indented code, paragraph], got %+v", children)
			}
			if children[0].code != "a | b" {
				t.Fatalf("code = %q, want %q", children[0].code, "a | b")
			}
			if children[1].text != "--- | --- x | y lazy" {
				t.Fatalf("paragraph = %q, want %q", children[1].text, "--- | --- x | y lazy")
			}
		})

		t.Run("top_level_tab_header_is_indented_code", func(t *testing.T) {
			blocks := parseMarkdown("\ta | b\n--- | ---\nx | y")
			if len(blocks) != 2 || blocks[0].kind != mdBlockCode || blocks[1].kind != mdBlockParagraph {
				t.Fatalf("want [indented code, paragraph], got %+v", blocks)
			}
			if blocks[0].code != "a | b" {
				t.Fatalf("code = %q, want %q", blocks[0].code, "a | b")
			}
			if blocks[1].text != "--- | --- x | y" {
				t.Fatalf("paragraph = %q, want %q", blocks[1].text, "--- | --- x | y")
			}
		})

		t.Run("tab_indented_delimiter_is_paragraph", func(t *testing.T) {
			blocks := parseMarkdown("a | b\n\t--- | ---")
			if len(blocks) != 1 || blocks[0].kind != mdBlockParagraph {
				t.Fatalf("want single paragraph (not GFM table), got %+v", blocks)
			}
			if blocks[0].text != "a | b --- | ---" {
				t.Fatalf("paragraph = %q, want %q", blocks[0].text, "a | b --- | ---")
			}
		})
	})
}

func TestBacktickCacheNoBackwardPoisoning(t *testing.T) {
	th := matrix.DefaultDarkTheme()
	base := matrix.NewStyle().FGColor(th.FG)
	codeFG := matrix.Mix(th.Primary, th.Success, 0.45)

	isCodeSpan := func(it mdInline, text string) bool {
		return it.kind == mdInlineSpan && it.span.Text == text &&
			it.span.Style.BG == th.BGInset && it.span.Style.FG == codeFG
	}

	t.Run("unclosed_star_with_trailing_stray_backtick", func(t *testing.T) {
		cases := []struct {
			name     string
			src      string
			wantCode string
		}{
			{
				name:     "short_code_and_stray",
				src:      "*foo `bar` `",
				wantCode: "bar",
			},
			{
				name:     "math_expr_and_stray",
				src:      "2 *3 using `mul(2, 3)` and stray `",
				wantCode: "mul(2, 3)",
			},
			{
				name:     "long_65_backticks_and_stray",
				src:      "*foo " + strings.Repeat("`", 65) + "bar" + strings.Repeat("`", 65) + " " + strings.Repeat("`", 65),
				wantCode: "bar",
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				items := parseInline(tc.src, base, th, "")
				found := false
				for _, it := range items {
					if isCodeSpan(it, tc.wantCode) {
						found = true
						break
					}
				}
				if !found {
					t.Fatalf("case %s (%q): expected inline code span %q, got %+v", tc.name, tc.src, tc.wantCode, items)
				}
			})
		}
	})

	t.Run("code_span_over_link_precedence_not_poisoned", func(t *testing.T) {
		// Per CommonMark §6.1/§6.5, the backtick inside [a ` b] pairs with the opening
		// backtick of `code` to form a code span taking precedence over the link and
		// emphasis; the trailing stray backtick must NOT poison that earlier code span.
		src := "*unclosed [a ` b](https://example.com) and *italic* `code`"
		items := parseInline(src, base, th, "")
		wantCode := "b](https://example.com) and *italic*"
		foundCode := false
		for _, it := range items {
			if it.kind == mdInlineSpan && it.span.Style.LinkURL != "" {
				t.Fatalf("unexpected link %q in %+v (code span must take precedence)", it.span.Style.LinkURL, items)
			}
			if isCodeSpan(it, wantCode) {
				foundCode = true
			}
		}
		if !foundCode {
			t.Fatalf("expected inline code span %q, got %+v", wantCode, items)
		}
	})

	t.Run("backtick_in_link_dest_preserves_following_italic_and_code", func(t *testing.T) {
		src := "*unclosed [a](https://example.com/`x) and *italic* `code`"
		items := parseInline(src, base, th, "")
		foundItalic := false
		foundCode := false
		for _, it := range items {
			if it.kind != mdInlineSpan {
				continue
			}
			if it.span.Text == "italic" && it.span.Style.Attrs.Has(matrix.AttrItalic) {
				foundItalic = true
			}
			if isCodeSpan(it, "code") {
				foundCode = true
			}
		}
		if !foundItalic {
			t.Fatalf("expected italic span for *italic*, got %+v", items)
		}
		if !foundCode {
			t.Fatalf("expected inline code span for `code`, got %+v", items)
		}
	})

	t.Run("many_code_label_links_do_not_exhaust_invalidation_budget", func(t *testing.T) {
		prefix := strings.Repeat("[`fn`](https://example.com) ", maxTickInvalidations+2)
		src := prefix + "*unclosed [link](https://example.com \"`\") and *italic* `code`"
		items := parseInline(src, base, th, "")
		foundItalic := false
		foundCode := false
		for _, it := range items {
			if it.kind != mdInlineSpan {
				continue
			}
			if it.span.Text == "italic" && it.span.Style.Attrs.Has(matrix.AttrItalic) {
				foundItalic = true
			}
			if isCodeSpan(it, "code") {
				foundCode = true
			}
		}
		if !foundItalic || !foundCode {
			t.Fatalf("expected both *italic* (%v) and `code` (%v) after %d code-label links, got %+v",
				foundItalic, foundCode, maxTickInvalidations+2, items)
		}
	})

	t.Run("backtick_cache_lastStart_index_unit", func(t *testing.T) {
		var c backtickCache
		s := "a`b`c`d " + strings.Repeat("`", 65) + "x"
		// Trailing 1-tick search from index 6 misses and builds the single-pass index.
		if _, _, ok := c.find(s, 6, 1); ok {
			t.Fatalf("expected no closing backtick from 6")
		}
		if !c.indexed {
			t.Fatalf("expected backtickCache.indexed == true after first miss")
		}
		if c.lastSmall[1] != 6 {
			t.Fatalf("lastSmall[1] = %d, want 6 (lastStart=5 + 1)", c.lastSmall[1])
		}
		if c.lastSmall[2] != 0 {
			t.Fatalf("lastSmall[2] = %d, want 0 (absent)", c.lastSmall[2])
		}
		if c.lastBig[65] != 9 {
			t.Fatalf("lastBig[65] = %d, want 9 (lastStart=8 + 1)", c.lastBig[65])
		}
		// Earlier query at index 2 must still find index 3 (<= lastStart=5).
		cs, ce, ok := c.find(s, 2, 1)
		if !ok || cs != 3 || ce != 4 {
			t.Fatalf("find(2, 1) = (%d, %d, %v), want (3, 4, true)", cs, ce, ok)
		}
		// Earlier query at index 4 must still find index 5 (== lastStart=5).
		cs, ce, ok = c.find(s, 4, 1)
		if !ok || cs != 5 || ce != 6 {
			t.Fatalf("find(4, 1) = (%d, %d, %v), want (5, 6, true)", cs, ce, ok)
		}
		// Query past lastStart=5 fails in O(1).
		if _, _, ok := c.find(s, 6, 1); ok {
			t.Fatalf("expected cached miss at 6")
		}
		// Absent 2-tick run fails in O(1).
		if _, _, ok := c.find(s, 1, 2); ok {
			t.Fatalf("expected no 2-tick match from 1")
		}
		// Big 65-tick run matches at start 8 and misses past it.
		cs, ce, ok = c.find(s, 0, 65)
		if !ok || cs != 8 || ce != 73 {
			t.Fatalf("find(0, 65) = (%d, %d, %v), want (8, 73, true)", cs, ce, ok)
		}
		if _, _, ok := c.find(s, 73, 65); ok {
			t.Fatalf("expected no 65-tick match past 73")
		}
	})
}

func TestDistinctBacktickRunLengthsLinearTime(t *testing.T) {
	const distinctRuns = 600
	var sb strings.Builder
	for k := 1; k <= distinctRuns; k++ {
		sb.WriteString(strings.Repeat("`", k))
		sb.WriteByte(' ')
	}
	sb.WriteString(strings.Repeat("a", 100_000))
	payload := sb.String()

	th := matrix.DefaultDarkTheme()
	base := matrix.NewStyle().FGColor(th.FG)

	t.Run("paragraph_parseInline", func(t *testing.T) {
		start := time.Now()
		inlines := parseInline(payload, base, th, "")
		dur := time.Since(start)
		t.Logf("distinct_backticks_inline (K=%d, len=%d): %v (%d items)", distinctRuns, len(payload), dur, len(inlines))
		if len(inlines) == 0 {
			t.Fatalf("expected non-empty inline output")
		}
		if dur > 250*time.Millisecond {
			t.Fatalf("parseInline on %d distinct backtick run lengths took %v (want <= 250ms)", distinctRuns, dur)
		}
	})

	t.Run("table_splitTableRow", func(t *testing.T) {
		tableSrc := "| " + payload + " |\n| --- |"
		start := time.Now()
		blocks := parseMarkdown(tableSrc)
		dur := time.Since(start)
		t.Logf("distinct_backticks_table (K=%d, len=%d): %v (%d blocks)", distinctRuns, len(tableSrc), dur, len(blocks))
		if len(blocks) != 1 || blocks[0].kind != mdBlockTable {
			t.Fatalf("expected single table block, got %+v", blocks)
		}
		if dur > 250*time.Millisecond {
			t.Fatalf("parseMarkdown table with %d distinct backtick run lengths took %v (want <= 250ms)", distinctRuns, dur)
		}
	})
}
