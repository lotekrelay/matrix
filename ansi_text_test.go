package matrix_test

import (
	"reflect"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	m "github.com/nickheyer/matrix"
	"github.com/nickheyer/matrix/matrixtest"
)

func TestParseANSI(t *testing.T) {
	if got := m.ParseANSI(""); got != nil {
		t.Fatalf("expected nil for empty string, got %#v", got)
	}
	if got := m.ParseANSI("\x1b[31m\x1b[0m"); len(got) != 0 {
		t.Fatalf("expected no spans for ANSI-only string, got %#v", got)
	}

	plain := m.ParseANSI("hello\tworld\nline2")
	if len(plain) != 1 || plain[0].Text != "hello\tworld\nline2" || !plain[0].Style.Equal(m.Style{}) {
		t.Fatalf("unexpected plain spans: %#v", plain)
	}

	// Standard 16, bright 16, 256-color, TrueColor (semicolon & colon), underline color & styles, attrs, resets.
	input := strings.Join([]string{
		"\x1b[31;44mstd16",
		"\x1b[91;102mbright16",
		"\x1b[38;5;208;48;5;236mcol256",
		"\x1b[38:5:196;48:5:17mcol256c",
		"\x1b[38;2;10;20;30;48;2;40;50;60mrgbSemi",
		"\x1b[38:2::70:80:90;48:2:0:100:110:120;58:2::255:0:128;4:3mrgbColon",
		"\x1b[4:4;58;5;46mdotted",
		"\x1b[4:5;59mdashed",
		"\x1b[4:0;1;2;3;5;7;9mattrs",
		"\x1b[22;25;27;29;39;49mcleared",
		"\x1b[23mplain\x1b[0mreset",
	}, "")
	spans := m.ParseANSI(input)
	if len(spans) != 11 {
		t.Fatalf("expected 11 spans, got %d: %#v", len(spans), spans)
	}
	if spans[0].Text != "std16" || spans[0].Style.FG != m.ANSI16(1) || spans[0].Style.BG != m.ANSI16(4) {
		t.Fatalf("span[0] mismatch: %+v", spans[0])
	}
	if spans[1].Text != "bright16" || spans[1].Style.FG != m.ANSI16(9) || spans[1].Style.BG != m.ANSI16(10) {
		t.Fatalf("span[1] mismatch: %+v", spans[1])
	}
	if spans[2].Text != "col256" || spans[2].Style.FG != m.ANSI256(208) || spans[2].Style.BG != m.ANSI256(236) {
		t.Fatalf("span[2] mismatch: %+v", spans[2])
	}
	if spans[3].Text != "col256c" || spans[3].Style.FG != m.ANSI256(196) || spans[3].Style.BG != m.ANSI256(17) {
		t.Fatalf("span[3] mismatch: %+v", spans[3])
	}
	if spans[4].Text != "rgbSemi" || spans[4].Style.FG != m.RGB(10, 20, 30) || spans[4].Style.BG != m.RGB(40, 50, 60) {
		t.Fatalf("span[4] mismatch: %+v", spans[4])
	}
	if spans[5].Text != "rgbColon" || spans[5].Style.FG != m.RGB(70, 80, 90) || spans[5].Style.BG != m.RGB(100, 110, 120) ||
		spans[5].Style.UnderlineColor != m.RGB(255, 0, 128) || spans[5].Style.Attrs != m.AttrCurlyUnderline {
		t.Fatalf("span[5] mismatch: %+v", spans[5])
	}
	if spans[6].Text != "dotted" || spans[6].Style.Attrs != m.AttrDottedUnderline || spans[6].Style.UnderlineColor != m.ANSI256(46) {
		t.Fatalf("span[6] mismatch: %+v", spans[6])
	}
	if spans[7].Text != "dashed" || spans[7].Style.Attrs != m.AttrDashedUnderline || spans[7].Style.UnderlineColor.IsSet() {
		t.Fatalf("span[7] mismatch: %+v", spans[7])
	}
	wantAttrs := m.AttrBold | m.AttrDim | m.AttrItalic | m.AttrBlink | m.AttrReverse | m.AttrStrikethrough
	if spans[8].Text != "attrs" || spans[8].Style.Attrs != wantAttrs {
		t.Fatalf("span[8] mismatch: got attrs=%v want=%v", spans[8].Style.Attrs, wantAttrs)
	}
	if spans[9].Text != "cleared" || spans[9].Style.Attrs != m.AttrItalic || spans[9].Style.FG.IsSet() || spans[9].Style.BG.IsSet() {
		t.Fatalf("span[9] mismatch: %+v", spans[9])
	}
	if spans[10].Text != "plainreset" || !spans[10].Style.Equal(m.Style{}) {
		t.Fatalf("span[10] mismatch: %+v", spans[10])
	}

	// OSC 8 hyperlinks (BEL and ST) survive SGR 0 reset.
	linkStr := "\x1b]8;id=1;https://go.dev\x07\x1b[32mGo\x1b[0m lang\x1b]8;;\x1b\\ plain"
	lspans := m.ParseANSI(linkStr)
	if len(lspans) != 3 {
		t.Fatalf("expected 3 link spans, got %d: %#v", len(lspans), lspans)
	}
	if lspans[0].Text != "Go" || lspans[0].Style.LinkURL != "https://go.dev" || lspans[0].Style.FG != m.ANSI16(2) {
		t.Fatalf("lspan[0] mismatch: %+v", lspans[0])
	}
	if lspans[1].Text != " lang" || lspans[1].Style.LinkURL != "https://go.dev" || lspans[1].Style.FG.IsSet() {
		t.Fatalf("lspan[1] mismatch: %+v", lspans[1])
	}
	if lspans[2].Text != " plain" || lspans[2].Style.LinkURL != "" {
		t.Fatalf("lspan[2] mismatch: %+v", lspans[2])
	}

	// Non-styling escapes & controls are safely dropped and adjacent identical runs stay coalesced.
	noisy := "\x1b[?25l\x1b[2J\x1b]0;Title\x07\x1bPq#0;2;0;0;0\x1b\\\x1b_Ga=T;AA==\x1b\\\x1b(B\x1b7he\x00\r\x07\x7f\u0085llo\t\nworld\x1b"
	nspans := m.ParseANSI(noisy)
	if len(nspans) != 1 || nspans[0].Text != "hello\t\nworld" {
		t.Fatalf("unexpected noisy parse: %#v", nspans)
	}

	// 4-part colon shorthand 38:2:r:g:b, semicolon 58;2;r;g;b, 4:1 / 4:2 underline, and C1 CSI.
	short := m.ParseANSI("\x1b[38:2:12:34:56;58;2;1;2;3;4:2mhi\x1b[24m\u009b32mbye")
	if len(short) != 2 || short[0].Style.FG != m.RGB(12, 34, 56) || short[0].Style.UnderlineColor != m.RGB(1, 2, 3) ||
		short[0].Style.Attrs != m.AttrUnderline || short[1].Style.Attrs != 0 || short[1].Style.FG != m.ANSI16(2) {
		t.Fatalf("unexpected shorthand spans: %#v", short)
	}
}

func TestOSC8ControlByteURIInjectionRejected(t *testing.T) {
	// Malicious OSC 8 payloads containing C0, DEL, C1, or invalid UTF-8 in the URI or params
	// must be rejected by ParseANSI, Truncate, and WrapText.
	cases := []struct {
		name string
		raw  string
	}{
		{"nul_in_uri", "\x1b]8;;https://ex\x00.com\x07click here now\x1b]8;;\x07"},
		{"newline_in_uri", "\x1b]8;;https://ex\n.com\x07click here now\x1b]8;;\x07"},
		{"cr_in_uri", "\x1b]8;;https://ex\r.com\x07click here now\x1b]8;;\x07"},
		{"del_in_uri", "\x1b]8;;https://ex\x7f.com\x07click here now\x1b]8;;\x07"},
		{"c1_in_uri", "\x1b]8;;https://ex\u0085.com\x07click here now\x1b]8;;\x07"},
		{"invalid_utf8_in_uri", "\x1b]8;;https://ex\xff.com\x07click here now\x1b]8;;\x07"},
		{"control_in_params", "\x1b]8;id=1\x01;https://go.dev\x07click here now\x1b]8;;\x07"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			spans := m.ParseANSI(tc.raw)
			if len(spans) != 1 || spans[0].Text != "click here now" || spans[0].Style.LinkURL != "" {
				t.Fatalf("ParseANSI did not reject unsafe OSC 8 (%s): %#v", tc.name, spans)
			}

			tr := m.Truncate(tc.raw, 6, "…")
			if strings.Contains(tr, "https://") || strings.Contains(tr, "\x1b]8;") {
				t.Fatalf("Truncate leaked unsafe OSC 8 (%s): %q", tc.name, tr)
			}
			if m.StripANSI(tr) != "click…" {
				t.Fatalf("Truncate text mismatch (%s): %q", tc.name, tr)
			}

			wrapped := m.WrapText(tc.raw, 8, m.WrapWord)
			for i, ln := range wrapped {
				if strings.Contains(ln, "https://") || strings.Contains(ln, "\x1b]8;") {
					t.Fatalf("WrapText line %d leaked unsafe OSC 8 (%s): %q", i, tc.name, ln)
				}
			}
			if got := strings.Join(wrapped, " "); m.StripANSI(got) != "click here now" {
				t.Fatalf("WrapText text mismatch (%s): %#v", tc.name, wrapped)
			}
		})
	}
}

func TestStripANSIAndWidth(t *testing.T) {
	// Zero-alloc fast path when no ESC/C1 is present (ASCII and Unicode/emoji).
	for _, s := range []string{"plain ascii text", "Hello 世界 😀 café"} {
		allocs := testing.AllocsPerRun(50, func() {
			if got := m.StripANSI(s); got != s {
				t.Fatalf("StripANSI(%q) = %q", s, got)
			}
		})
		if allocs != 0 {
			t.Fatalf("StripANSI(%q) allocated %.1f times, want 0", s, allocs)
		}
	}

	raw := "\x1b[1;38;2;255;0;0mHello\x1b[0m \x1b]8;;https://example.com\x07世界\x1b]8;;\x1b\\\x1bPqSixel\x1b\\\x1b_GKitty\x1b\\\x1bXsos\x1b\\\x1b^pm\x1b\\\x1b(B\x1b7!\u009b32m ok\u009b0m"
	if got := m.StripANSI(raw); got != "Hello 世界! ok" {
		t.Fatalf("StripANSI got %q", got)
	}
	if w := m.StringWidth(raw); w != m.StringWidth("Hello 世界! ok") {
		t.Fatalf("StringWidth(raw) got %d, want %d", w, m.StringWidth("Hello 世界! ok"))
	}
	// Combining mark split across SGR still measures as 1 cell.
	if w := m.StringWidth("e\x1b[31m\u0301\x1b[0m"); w != 1 {
		t.Fatalf("expected combined width 1, got %d", w)
	}
}

func TestTruncateANSI(t *testing.T) {
	if got := m.Truncate("\x1b[31mhello\x1b[0m", 0, "…"); got != "" {
		t.Fatalf("maxW=0 got %q", got)
	}
	// No truncation when already fitting.
	orig := "\x1b[31mhi\x1b[0m"
	if got := m.Truncate(orig, 5, "…"); got != orig {
		t.Fatalf("expected unchanged %q, got %q", orig, got)
	}

	// Truncates styled text cleanly, drops unused color right at boundary, closes SGR.
	got := m.Truncate("\x1b[31mabc\x1b[32mdef\x1b[0m", 4, "…")
	if got != "\x1b[31mabc…\x1b[0m" {
		t.Fatalf("unexpected truncation: %q", got)
	}
	if m.StringWidth(got) != 4 {
		t.Fatalf("width = %d, want 4", m.StringWidth(got))
	}

	// Regression: pending SGR reset (\x1b[0m) right before the cut point must NOT bleed styling onto ellipsis.
	resetBeforeCut := m.Truncate("\x1b[31mabc\x1b[0mdef", 4, "…")
	if resetBeforeCut != "\x1b[31mabc\x1b[0m…" {
		t.Fatalf("pending reset bled onto ellipsis: got %q, want %q", resetBeforeCut, "\x1b[31mabc\x1b[0m…")
	}
	rSpans := m.ParseANSI(resetBeforeCut)
	if len(rSpans) != 2 || rSpans[0].Text != "abc" || rSpans[0].Style.FG != m.ANSI16(1) ||
		rSpans[1].Text != "…" || !rSpans[1].Style.Equal(m.Style{}) {
		t.Fatalf("ellipsis inherited reset SGR style: %#v", rSpans)
	}

	// Regression: pending partial SGR reset (e.g. FG cleared while bold remains) reconciles cleanly before ellipsis.
	partialReset := m.Truncate("\x1b[1;31mabc\x1b[39mdef\x1b[0m", 4, "…")
	pSpans := m.ParseANSI(partialReset)
	if len(pSpans) != 2 || pSpans[0].Text != "abc" || pSpans[0].Style.FG != m.ANSI16(1) || !pSpans[0].Style.Attrs.Has(m.AttrBold) ||
		pSpans[1].Text != "…" || pSpans[1].Style.FG.IsSet() || !pSpans[1].Style.Attrs.Has(m.AttrBold) {
		t.Fatalf("partial reset before cut point mismatched: %q -> %#v", partialReset, pSpans)
	}
	if !strings.HasSuffix(partialReset, "\x1b[0m") {
		t.Fatalf("partial reset truncation did not close active SGR: %q", partialReset)
	}

	// Regression: pending OSC 8 close before cut point must NOT bleed hyperlink onto ellipsis.
	linkClosedBeforeCut := m.Truncate("\x1b]8;;https://go.dev\x07abc\x1b]8;;\x07def", 4, "…")
	lcSpans := m.ParseANSI(linkClosedBeforeCut)
	if len(lcSpans) != 2 || lcSpans[0].Text != "abc" || lcSpans[0].Style.LinkURL != "https://go.dev" ||
		lcSpans[1].Text != "…" || lcSpans[1].Style.LinkURL != "" {
		t.Fatalf("closed OSC 8 bled onto ellipsis: %q -> %#v", linkClosedBeforeCut, lcSpans)
	}

	// Truncates active OSC 8 hyperlink and closes both OSC 8 and SGR.
	linked := "\x1b]8;;https://go.dev\x07\x1b[34mhello world\x1b[0m\x1b]8;;\x07"
	tlink := m.Truncate(linked, 6, "…")
	if m.StripANSI(tlink) != "hello…" || !strings.HasSuffix(tlink, "\x1b]8;;\x1b\\\x1b[0m") {
		t.Fatalf("unexpected truncated link: %q", tlink)
	}

	// Regression: pending reset followed by a new SGR for discarded text must NOT bleed
	// either the old (red) or new (green) color onto the ellipsis.
	resetThenNew := m.Truncate("\x1b[31mAB\x1b[0m\x1b[32mCD", 3, "…")
	if m.StripANSI(resetThenNew) != "AB…" {
		t.Fatalf("reset+new SGR text mismatch: got %q", resetThenNew)
	}
	if strings.Contains(resetThenNew, "\x1b[32m") {
		t.Fatalf("discarded green SGR leaked into truncated output: %q", resetThenNew)
	}
	rnSpans := m.ParseANSI(resetThenNew)
	if len(rnSpans) != 2 || rnSpans[0].Text != "AB" || rnSpans[0].Style.FG != m.ANSI16(1) ||
		rnSpans[1].Text != "…" || !rnSpans[1].Style.Equal(m.Style{}) {
		t.Fatalf("ellipsis bled red or green SGR: %q -> %#v", resetThenNew, rnSpans)
	}

	// Regression: zero-width codepoints (ZWSP / tab) after a pending OSC 8 or SGR right at
	// the truncation budget must NOT flush the discarded escape onto the ellipsis.
	zwLink := m.Truncate("AB\x1b]8;;https://evil.example\x1b\\\u200BCD", 3, "…")
	if strings.Contains(zwLink, "evil.example") || strings.Contains(zwLink, "\x1b]8;") {
		t.Fatalf("pending OSC 8 before ZWSP bled onto ellipsis: %q", zwLink)
	}
	if zSpans := m.ParseANSI(zwLink); len(zSpans) != 1 || zSpans[0].Text != "AB…" || zSpans[0].Style.LinkURL != "" {
		t.Fatalf("unexpected ZWSP OSC 8 truncate spans: %q -> %#v", zwLink, zSpans)
	}

	tabSGR := m.Truncate("AB\x1b[31m\tCD", 3, "…")
	if strings.Contains(tabSGR, "\x1b[31m") {
		t.Fatalf("pending SGR before tab bled onto ellipsis: %q", tabSGR)
	}
	if tSpans := m.ParseANSI(tabSGR); len(tSpans) != 1 || tSpans[0].Text != "AB…" || !tSpans[0].Style.Equal(m.Style{}) {
		t.Fatalf("unexpected tab SGR truncate spans: %q -> %#v", tabSGR, tSpans)
	}

	// Wide CJK chars never split mid-glyph.
	cjk := m.Truncate("\x1b[33m你好世界\x1b[0m", 5, "…")
	if m.StripANSI(cjk) != "你好…" || m.StringWidth(cjk) != 5 {
		t.Fatalf("unexpected CJK truncate(5): %q (w=%d)", cjk, m.StringWidth(cjk))
	}
	cjk4 := m.Truncate("\x1b[33m你好世界\x1b[0m", 4, "…")
	if m.StripANSI(cjk4) != "你…" || m.StringWidth(cjk4) != 3 {
		t.Fatalf("unexpected CJK truncate(4): %q (w=%d)", cjk4, m.StringWidth(cjk4))
	}
}

func TestWrapTextANSI(t *testing.T) {
	if got := m.WrapText("\x1b[31mhi\x1b[0m", 0, m.WrapWord); got != nil {
		t.Fatalf("expected nil for maxW=0, got %#v", got)
	}

	// Styling & OSC 8 hyperlink preserved across wrapped lines and closed on every line.
	s := "\x1b[1;38;2;255;100;0;4:3;58:2::0:200:255m\x1b]8;;https://go.dev\x07hello world again\x1b]8;;\x07\x1b[0m"
	lines := m.WrapText(s, 11, m.WrapWord)
	if len(lines) != 2 {
		t.Fatalf("expected 2 wrapped lines, got %d: %#v", len(lines), lines)
	}
	if m.StripANSI(lines[0]) != "hello world" || m.StripANSI(lines[1]) != "again" {
		t.Fatalf("unexpected wrapped text: %#v", lines)
	}
	for i, ln := range lines {
		if m.StringWidth(ln) > 11 {
			t.Fatalf("line %d exceeds maxW: %d (%q)", i, m.StringWidth(ln), ln)
		}
		if !strings.HasSuffix(ln, "\x1b]8;;\x1b\\\x1b[0m") {
			t.Fatalf("line %d not cleanly closed: %q", i, ln)
		}
		sp := m.ParseANSI(ln)
		if len(sp) != 1 || sp[0].Style.FG != m.RGB(255, 100, 0) ||
			sp[0].Style.UnderlineColor != m.RGB(0, 200, 255) ||
			sp[0].Style.Attrs != (m.AttrBold|m.AttrCurlyUnderline) ||
			sp[0].Style.LinkURL != "https://go.dev" {
			t.Fatalf("line %d lost style/link on round-trip: %#v", i, sp)
		}
	}

	// Multiline style across newline in WrapNone & WrapTruncate.
	ml := m.WrapText("\x1b[32mline1\nline2-very-long\x1b[0m", 8, m.WrapTruncate)
	if len(ml) != 2 || m.StripANSI(ml[0]) != "line1" || m.StripANSI(ml[1]) != "line2-v…" {
		t.Fatalf("unexpected WrapTruncate: %#v", ml)
	}
	for i, ln := range ml {
		sp := m.ParseANSI(ln)
		if len(sp) != 1 || sp[0].Style.FG != m.ANSI16(2) {
			t.Fatalf("line %d lost green FG: %#v", i, sp)
		}
	}

	// Plain lines emit no stray resets.
	mixed := m.WrapText("\x1b[31mred\x1b[0m\nplain", 20, m.WrapWord)
	if len(mixed) != 2 || mixed[1] != "plain" {
		t.Fatalf("unexpected mixed lines: %#v", mixed)
	}

	// WrapText with CJK and ANSI preserves colors across UAX #14 breaks.
	cjkWrap := m.WrapText("\x1b[36mこんにちは世界\x1b[0m", 6, m.WrapWord)
	if len(cjkWrap) != 3 || m.StripANSI(cjkWrap[0]) != "こんに" || m.StripANSI(cjkWrap[1]) != "ちは世" || m.StripANSI(cjkWrap[2]) != "界" {
		t.Fatalf("unexpected WrapText CJK: %#v", cjkWrap)
	}
	for i, ln := range cjkWrap {
		if sp := m.ParseANSI(ln); len(sp) != 1 || sp[0].Style.FG != m.ANSI16(6) {
			t.Fatalf("CJK line %d lost cyan FG: %#v", i, sp)
		}
	}
	charWrap := m.WrapText("\x1b[31mabcdef\x1b[0m", 2, m.WrapChar)
	if len(charWrap) != 3 || m.StripANSI(charWrap[0]) != "ab" || m.StripANSI(charWrap[2]) != "ef" {
		t.Fatalf("unexpected WrapText WrapChar: %#v", charWrap)
	}
}

func TestFuzzyMatchAndStyleRanges(t *testing.T) {
	sc, pos, ok := m.FuzzyMatch("", "anything")
	if !ok || sc != 1 || pos != nil {
		t.Fatalf("empty query got (%d, %v, %v)", sc, pos, ok)
	}
	sc1, pos1, ok1 := m.FuzzyMatch("relp", "Release Production")
	sc2, _, ok2 := m.FuzzyMatch("relp", "unrelated path")
	if !ok1 || !ok2 || sc1 <= sc2 || !reflect.DeepEqual(pos1, []int{0, 1, 2, 8}) {
		t.Fatalf("unexpected fuzzy scores/positions: (%d,%v,%v) vs (%d,%v)", sc1, pos1, ok1, sc2, ok2)
	}
	if sc, pos, ok := m.FuzzyMatch("xyz", "Release"); ok || sc != 0 || pos != nil {
		t.Fatalf("expected clean non-match, got (%d, %v, %v)", sc, pos, ok)
	}

	// StyleRanges with regexp.FindAllStringIndex, unsorted, overlapping, out-of-bounds, and coalescing.
	base := m.NewStyle().FGColor(m.RGB(180, 180, 180))
	re := regexp.MustCompile(`\d+`)
	text := "item 42 and 100!"
	var ranges []m.StyleRange
	for _, loc := range re.FindAllStringIndex(text, -1) {
		ranges = append(ranges, m.StyleRange{Start: loc[0], End: loc[1], Style: m.NewStyle().Bold()})
	}
	rspans := m.StyleRanges(text, base, ranges...)
	if len(rspans) != 5 || rspans[1].Text != "42" || !rspans[1].Style.Attrs.Has(m.AttrBold) ||
		rspans[3].Text != "100" || !rspans[3].Style.Attrs.Has(m.AttrBold) {
		t.Fatalf("unexpected regex StyleRanges: %#v", rspans)
	}

	// Overlapping + unsorted + out-of-bounds + inverted ranges.
	bgYellow := m.NewStyle().BGColor(m.RGB(255, 255, 0))
	fgRed := m.NewStyle().FGColor(m.RGB(255, 0, 0))
	ov := m.StyleRanges("abcdef", base,
		m.StyleRange{Start: 4, End: 2, Style: fgRed}, // inverted -> ignored
		m.StyleRange{Start: -10, End: 4, Style: bgYellow},
		m.StyleRange{Start: 2, End: 100, Style: fgRed},
	)
	if len(ov) != 3 ||
		ov[0].Text != "ab" || !ov[0].Style.Equal(base.Merge(bgYellow)) ||
		ov[1].Text != "cd" || !ov[1].Style.Equal(base.Merge(bgYellow).Merge(fgRed)) ||
		ov[2].Text != "ef" || !ov[2].Style.Equal(base.Merge(fgRed)) {
		t.Fatalf("unexpected overlapping StyleRanges: %#v", ov)
	}

	// Adjacent identical ranges coalesce.
	coal := m.StyleRanges("abcdef", base,
		m.StyleRange{Start: 0, End: 3, Style: fgRed},
		m.StyleRange{Start: 3, End: 6, Style: fgRed},
	)
	if len(coal) != 1 || coal[0].Text != "abcdef" || !coal[0].Style.Equal(base.Merge(fgRed)) {
		t.Fatalf("expected coalesced single span, got %#v", coal)
	}

	// Regression: empty or inverted mid-UTF-8 byte ranges on multi-byte runes must be skipped
	// without snapping outward to style the enclosing rune.
	for _, sample := range []string{"é", "界", "aé界b"} {
		for _, r := range []m.StyleRange{
			{Start: 1, End: 1, Style: fgRed},
			{Start: 2, End: 1, Style: fgRed},
			{Start: 2, End: 2, Style: fgRed},
			{Start: 3, End: 2, Style: fgRed},
		} {
			got := m.StyleRanges(sample, base, r)
			if len(got) != 1 || got[0].Text != sample || !got[0].Style.Equal(base) {
				t.Fatalf("StyleRanges(%q, range=%+v) unexpectedly styled rune: %#v", sample, r, got)
			}
		}
	}
}

func TestBlend1D(t *testing.T) {
	a := m.Hex("#ff3366")
	b := m.Hex("#33ccff")
	c := m.Hex("#66ff66")

	if m.Blend1D(0, a, b) != nil || m.Blend1D(5) != nil {
		t.Fatal("expected nil on invalid Blend1D args")
	}
	if got := m.Blend1D(3, a); len(got) != 3 || got[0] != a || got[2] != a {
		t.Fatalf("single-stop Blend1D failed: %v", got)
	}
	g1 := m.Blend1D(5, a, b, c)
	if len(g1) != 5 || g1[0] != a || g1[2] != b || g1[4] != c {
		t.Fatalf("3-stop Blend1D stops mismatch: %v", g1)
	}
	if g1[1] != m.LerpOKLCH(a, b, 0.5) || g1[3] != m.LerpOKLCH(b, c, 0.5) {
		t.Fatalf("Blend1D midpoints do not match LerpOKLCH")
	}
}

func TestBordersSideColorsAndGradient(t *testing.T) {
	cases := []struct {
		name    string
		style   m.Style
		wantTop string
		wantMid string
		wantBot string
	}{
		{"ASCII", m.NewStyle().W(5).H(3).WithBorder(m.BorderASCII), "+---+", "|   |", "+---+"},
		{"Markdown", m.NewStyle().W(5).H(3).WithBorder(m.BorderMarkdown), "|---|", "|   |", "|---|"},
		{"HalfBlock", m.NewStyle().W(5).H(3).WithBorder(m.BorderHalfBlock), "▛▀▀▀▜", "▌   ▐", "▙▄▄▄▟"},
		{"InnerHalfBlock", m.NewStyle().W(5).H(3).WithBorder(m.BorderInnerHalfBlock), "▗▄▄▄▖", "▐   ▌", "▝▀▀▀▘"},
		{"Custom", m.NewStyle().W(5).H(3).WithBorder(m.Border{
			TopLeft: '*', Top: '=', TopRight: '*',
			Left: ':', Right: ':',
			BottomLeft: '*', Bottom: '=', BottomRight: '*',
		}), "*===*", ":   :", "*===*"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := matrixtest.Render(t, m.Box(m.Props{Style: tc.style}), matrixtest.WithSize(5, 3))
			lines := strings.Split(h.PlainText(), "\n")
			if len(lines) != 3 || lines[0] != tc.wantTop || lines[1] != tc.wantMid || lines[2] != tc.wantBot {
				t.Fatalf("%s border mismatch:\n%s", tc.name, h.PlainText())
			}
		})
	}

	// Per-side BorderColors using unified WithBorderColor CSS shorthand.
	topC := m.RGB(255, 0, 0)
	rightC := m.RGB(0, 255, 0)
	botC := m.RGB(0, 0, 255)
	leftC := m.RGB(255, 255, 0)
	hSides := matrixtest.Render(t, m.Box(m.Props{
		Style: m.NewStyle().W(5).H(3).WithBorder(m.BorderSingle).WithBorderColor(topC, rightC, botC, leftC),
	}), matrixtest.WithSize(5, 3))
	buf := hSides.Screen()
	if buf.At(2, 0).FG != topC || buf.At(4, 1).FG != rightC || buf.At(2, 2).FG != botC || buf.At(0, 1).FG != leftC {
		t.Fatalf("side colors mismatch: top=%v right=%v bot=%v left=%v",
			buf.At(2, 0).FG, buf.At(4, 1).FG, buf.At(2, 2).FG, buf.At(0, 1).FG)
	}
	if s1 := m.NewStyle().WithBorderColor(topC); s1.BorderColors != [4]m.Color{topC, topC, topC, topC} {
		t.Fatalf("WithBorderColor(1) mismatch: %+v", s1.BorderColors)
	}
	if s2 := m.NewStyle().WithBorderColor(topC, rightC); s2.BorderColors != [4]m.Color{topC, rightC, topC, rightC} {
		t.Fatalf("WithBorderColor(2) mismatch: %+v", s2.BorderColors)
	}
	if s3 := m.NewStyle().WithBorderColor(topC, rightC, botC); s3.BorderColors != [4]m.Color{topC, rightC, botC, rightC} {
		t.Fatalf("WithBorderColor(3) mismatch: %+v", s3.BorderColors)
	}

	// Perimeter BorderGradient + offset (positive and negative).
	c1 := m.RGB(255, 0, 0)
	c2 := m.RGB(0, 0, 255)
	perim := 2*(6+4) - 4
	expectedGrad := m.Blend1D(perim, c1, c2)
	hGrad := matrixtest.Render(t, m.Box(m.Props{
		Style: m.NewStyle().W(6).H(4).WithBorder(m.BorderRounded).WithBorderGradient(0, c1, c2),
	}), matrixtest.WithSize(6, 4))
	gbuf := hGrad.Screen()
	// Check clockwise perimeter cells: (0,0)=0, (5,0)=5, (5,3)=8, (0,3)=13, (0,1)=15.
	wantCell := func(c m.Color) [3]uint8 { r, g, b := c.ResolveRGB(); return [3]uint8{r, g, b} }
	gotCell := func(b *m.Buffer, x, y int) [3]uint8 {
		r, g, bl := b.At(x, y).FG.ResolveRGB()
		return [3]uint8{r, g, bl}
	}
	if gotCell(gbuf, 0, 0) != wantCell(expectedGrad[0]) ||
		gotCell(gbuf, 5, 0) != wantCell(expectedGrad[5]) ||
		gotCell(gbuf, 5, 3) != wantCell(expectedGrad[8]) ||
		gotCell(gbuf, 0, 3) != wantCell(expectedGrad[13]) ||
		gotCell(gbuf, 0, 1) != wantCell(expectedGrad[15]) {
		t.Fatalf("perimeter gradient colors mismatch")
	}

	hShift := matrixtest.Render(t, m.Box(m.Props{
		Style: m.NewStyle().W(6).H(4).WithBorder(m.BorderRounded).WithBorderGradient(3, c1, c2),
	}), matrixtest.WithSize(6, 4))
	if gotCell(hShift.Screen(), 0, 0) != wantCell(expectedGrad[3]) {
		t.Fatalf("WithBorderGradient(3) mismatch at (0,0): got %v want %v",
			gotCell(hShift.Screen(), 0, 0), wantCell(expectedGrad[3]))
	}
	hNegShift := matrixtest.Render(t, m.Box(m.Props{
		Style: m.NewStyle().W(6).H(4).WithBorder(m.BorderRounded).WithBorderGradient(-1, c1, c2),
	}), matrixtest.WithSize(6, 4))
	if gotCell(hNegShift.Screen(), 0, 0) != wantCell(expectedGrad[perim-1]) {
		t.Fatalf("WithBorderGradient(-1) mismatch at (0,0): got %v want %v",
			gotCell(hNegShift.Screen(), 0, 0), wantCell(expectedGrad[perim-1]))
	}

	// Style.Equal and Style.Merge cover unified border fields.
	s1 := m.NewStyle().WithBorder(m.Border{Top: '='}).WithBorderColor(topC, m.NoColor, m.NoColor, m.NoColor).WithBorderGradient(2, c1, c2)
	s2 := m.NewStyle().WithBorder(m.Border{Top: '='}).WithBorderColor(topC, m.NoColor, m.NoColor, m.NoColor).WithBorderGradient(2, c1, c2)
	if !s1.Equal(s2) {
		t.Fatal("identical border styles did not compare Equal")
	}
	if s1.Equal(s2.WithBorderGradient(4, c1, c2)) || s1.Equal(s2.WithBorderGradient(2, c2, c1)) || s1.Equal(s2.WithBorderColor(botC, m.NoColor, m.NoColor, m.NoColor)) {
		t.Fatal("differing border styles compared Equal")
	}
	merged := s1.Merge(m.NewStyle().WithBorderColor(m.NoColor, rightC, m.NoColor, m.NoColor).WithBorderGradient(5))
	if merged.BorderColors[0] != topC || merged.BorderColors[1] != rightC || merged.BorderGradientOffset != 5 || merged.Border.Top != '=' {
		t.Fatalf("Style.Merge failed on border fields: %+v", merged)
	}

	// Regression: partial custom Border{Top: '─'} never writes NUL (Rune == 0) cells.
	hPartial := matrixtest.Render(t, m.Box(m.Props{
		Style: m.NewStyle().W(6).H(4).WithBorder(m.Border{Top: '─'}),
	}, m.Text("ok")), matrixtest.WithSize(6, 4))
	pbuf := hPartial.Screen()
	for y := range pbuf.Height {
		for x := range pbuf.Width {
			cell := pbuf.At(x, y)
			if cell.Rune == 0 {
				t.Fatalf("partial custom border wrote NUL Rune at (%d,%d): %+v", x, y, cell)
			}
			if cell.Width != 1 {
				t.Fatalf("partial custom border wrote invalid width %d at (%d,%d): %+v", cell.Width, x, y, cell)
			}
		}
	}
	if pbuf.At(2, 0).Rune != '─' || pbuf.At(0, 0).Rune != ' ' || pbuf.At(0, 1).Rune != ' ' {
		t.Fatalf("partial custom border cells mismatch: top=%q tl=%q left=%q", pbuf.At(2, 0).Rune, pbuf.At(0, 0).Rune, pbuf.At(0, 1).Rune)
	}

	// Regression: wide custom border rune ('界') is sanitized so cell widths & grid invariants stay valid.
	hWide := matrixtest.Render(t, m.Box(m.Props{
		Style: m.NewStyle().W(6).H(4).WithBorder(m.Border{
			TopLeft: '界', Top: '界', TopRight: '界',
			Left: '界', Right: '界',
			BottomLeft: '界', Bottom: '界', BottomRight: '界',
		}),
	}, m.Text("hi")), matrixtest.WithSize(6, 4))
	wbuf := hWide.Screen()
	for y := range wbuf.Height {
		for x := range wbuf.Width {
			cell := wbuf.At(x, y)
			if cell.Rune == 0 || cell.Width != 1 {
				t.Fatalf("wide custom border corrupted cell at (%d,%d): %+v", x, y, cell)
			}
		}
	}
	hWide.ExpectText("hi")

	// Regression: 1-row BorderBottom-only (5x1) and 1-col BorderRight-only (1x5) boxes
	// must render their border runes rather than drawing empty cells.
	hBotOnly := matrixtest.Render(t, m.Box(m.Props{
		Style: m.NewStyle().W(5).H(1).WithBorder(m.BorderSingle, m.BorderBottom),
	}), matrixtest.WithSize(5, 1))
	if got := hBotOnly.PlainText(); got != "─────" {
		t.Fatalf("1-row BorderBottom-only (5x1) rendered %q, want %q", got, "─────")
	}

	// Regression: 5x1 BorderBottom-only BorderGradient interpolates smoothly across all 5 cells
	// without a perimeter-wrap seam jump at x=4.
	expectedBotGrad := m.Blend1D(5, c1, c2)
	hBotGrad := matrixtest.Render(t, m.Box(m.Props{
		Style: m.NewStyle().W(5).H(1).WithBorder(m.BorderSingle, m.BorderBottom).WithBorderGradient(0, c1, c2),
	}), matrixtest.WithSize(5, 1))
	botGradBuf := hBotGrad.Screen()
	for x := range 5 {
		if got, want := gotCell(botGradBuf, x, 0), wantCell(expectedBotGrad[x]); got != want {
			t.Fatalf("5x1 BorderBottom-only gradient mismatch at x=%d: got %v want %v", x, got, want)
		}
	}

	hRightOnly := matrixtest.Render(t, m.Box(m.Props{
		Style: m.NewStyle().W(1).H(5).WithBorder(m.BorderSingle, m.BorderRight),
	}), matrixtest.WithSize(1, 5))
	wantRight := "│\n│\n│\n│\n│"
	if got := hRightOnly.PlainText(); got != wantRight {
		t.Fatalf("1-col BorderRight-only (1x5) rendered %q, want %q", got, wantRight)
	}
}

func TestWrapTextUAX14(t *testing.T) {
	// CJK ideographs and kana break between graphemes.
	cjk := m.WrapText("こんにちは世界", 6, m.WrapWord)
	if !reflect.DeepEqual(cjk, []string{"こんに", "ちは世", "界"}) {
		t.Fatalf("CJK wrap mismatch: %#v", cjk)
	}

	// Never break before CJK closing punctuation '。' or after opening '「'.
	kinsoku := m.WrapText("你好。世界", 4, m.WrapWord)
	if !reflect.DeepEqual(kinsoku, []string{"你", "好。", "世界"}) {
		t.Fatalf("CJK closing punct wrap mismatch: %#v", kinsoku)
	}
	brackets := m.WrapText("「你好」", 4, m.WrapWord)
	if !reflect.DeepEqual(brackets, []string{"「你", "好」"}) {
		t.Fatalf("CJK opening/closing bracket wrap mismatch: %#v", brackets)
	}

	// Hyphenated words break after '-'.
	hyph := m.WrapText("hello world-wide web", 12, m.WrapWord)
	if !reflect.DeepEqual(hyph, []string{"hello world-", "wide web"}) {
		t.Fatalf("hyphen wrap mismatch: %#v", hyph)
	}

	// Leading flags like '--verbose' stay intact, breaking only after internal hyphens.
	flag := m.WrapText("run --verbose-mode", 12, m.WrapWord)
	if !reflect.DeepEqual(flag, []string{"run", "--verbose-", "mode"}) {
		t.Fatalf("flag wrap mismatch: %#v", flag)
	}

	// Long file paths and URLs break after '/'.
	path := m.WrapText("/usr/local/bin/matrix", 12, m.WrapWord)
	if !reflect.DeepEqual(path, []string{"/usr/local/", "bin/matrix"}) {
		t.Fatalf("path wrap mismatch: %#v", path)
	}

	// Closing ASCII punctuation never orphaned onto a new line after '-'.
	punct := m.WrapText("ab cd-.", 6, m.WrapWord)
	if !reflect.DeepEqual(punct, []string{"ab", "cd-."}) {
		t.Fatalf("closing punct wrap mismatch: %#v", punct)
	}
	punct2 := m.WrapText("hello, (world)!", 8, m.WrapWord)
	if !reflect.DeepEqual(punct2, []string{"hello,", "(world)!"}) {
		t.Fatalf("ASCII punct wrap mismatch: %#v", punct2)
	}

	// Regression: WrapText preserves leading indentation (spaces and tabs) on wrapped lines
	// across plain ASCII, Unicode, and ANSI-styled strings.
	spASCII := m.WrapText("    hello world", 10, m.WrapWord)
	if !reflect.DeepEqual(spASCII, []string{"    hello", "world"}) {
		t.Fatalf("ASCII leading space indent mismatch: %#v", spASCII)
	}
	spUnicode := m.WrapText("  héllo world", 9, m.WrapWord)
	if !reflect.DeepEqual(spUnicode, []string{"  héllo", "world"}) {
		t.Fatalf("Unicode leading space indent mismatch: %#v", spUnicode)
	}
	tabLine := m.WrapText("\talpha beta gamma", 10, m.WrapWord)
	if len(tabLine) < 2 || !strings.HasPrefix(tabLine[0], "\talpha") {
		t.Fatalf("leading tab indent lost: %#v", tabLine)
	}
	ansiIndent := m.WrapText("\x1b[32m  hello world\x1b[0m", 8, m.WrapWord)
	if len(ansiIndent) != 2 || m.StripANSI(ansiIndent[0]) != "  hello" || m.StripANSI(ansiIndent[1]) != "world" {
		t.Fatalf("ANSI leading space indent mismatch: %#v", ansiIndent)
	}
	ansiTab := m.WrapText("\x1b[32m\talpha beta\x1b[0m", 8, m.WrapWord)
	if len(ansiTab) < 2 || !strings.HasPrefix(m.StripANSI(ansiTab[0]), "\talpha") {
		t.Fatalf("ANSI leading tab indent lost: %#v", ansiTab)
	}
}

func TestParseSS3DoesNotConsumeControlOrUTF8Bytes(t *testing.T) {
	type keySpec struct {
		key m.Key
		r   rune
		mod m.ModMask
	}

	cases := []struct {
		name  string
		input string
		want  []keySpec
	}{
		{
			name:  "esc_csi_up",
			input: "\x1bO\x1b[A",
			want: []keySpec{
				{key: m.KeyRune, r: 'O', mod: m.ModAlt},
				{key: m.KeyUp},
			},
		},
		{
			name:  "ctrl_c",
			input: "\x1bO\x03",
			want: []keySpec{
				{key: m.KeyRune, r: 'O', mod: m.ModAlt},
				{key: m.KeyRune, r: 'c', mod: m.ModCtrl},
			},
		},
		{
			name:  "utf8_e_acute",
			input: "\x1bO\xc3\xa9",
			want: []keySpec{
				{key: m.KeyRune, r: 'O', mod: m.ModAlt},
				{key: m.KeyRune, r: 'é'},
			},
		},
		{
			name:  "digit_then_csi_up",
			input: "\x1bO1\x1b[A",
			want: []keySpec{
				{key: m.KeyRune, r: 'O', mod: m.ModAlt},
				{key: m.KeyRune, r: '1'},
				{key: m.KeyUp},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var (
				mu   sync.Mutex
				got  []keySpec
				done atomic.Bool
			)
			app := m.View(func(c *m.Ctx) m.Node {
				m.UseKey(c, func(ev *m.KeyEvent) {
					ev.PreventDefault()
					if ev.Key == m.KeyRune && ev.Rune == '!' && ev.Mod == m.ModNone {
						done.Store(true)
						return
					}
					mu.Lock()
					got = append(got, keySpec{key: ev.Key, r: ev.Rune, mod: ev.Mod})
					mu.Unlock()
				})
				return m.Text("ready")
			})

			term := matrixtest.NewTerminal(80, 24)
			live := matrixtest.Run(t, app(), matrixtest.WithTerminal(term), matrixtest.WithRootOptions(m.WithoutSignals()))
			live.WaitText("ready")

			live.Input(tc.input)
			live.Input("!")
			live.WaitFor(done.Load, 2*time.Second)

			mu.Lock()
			gotCopy := append([]keySpec(nil), got...)
			mu.Unlock()

			if !reflect.DeepEqual(gotCopy, tc.want) {
				t.Fatalf("input %q: got %+v, want %+v", tc.input, gotCopy, tc.want)
			}
		})
	}
}

func TestTruncateNormalizesC1TerminatedOSC8(t *testing.T) {
	cases := []struct {
		name string
		raw  string
	}{
		{"raw_c1_st", "\x1b]8;;https://example.com\x9chello world"},
		{"utf8_c1_st", "\x1b]8;;https://example.com\xc2\x9chello world"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := m.Truncate(tc.raw, 6, "…")
			if !utf8.ValidString(got) {
				t.Fatalf("Truncate(%q) produced invalid UTF-8: %q", tc.raw, got)
			}
			const wantOpen = "\x1b]8;;https://example.com\x1b\\"
			if !strings.Contains(got, wantOpen) {
				t.Fatalf("Truncate(%q) missing normalized OSC 8 open %q: got %q", tc.raw, wantOpen, got)
			}
			if strings.Contains(got, "\x9c") || strings.Contains(got, "\xc2\x9c") {
				t.Fatalf("Truncate(%q) leaked C1 ST terminator: %q", tc.raw, got)
			}
			if m.StripANSI(got) != "hello…" {
				t.Fatalf("Truncate(%q) visible text mismatch: got %q", tc.raw, m.StripANSI(got))
			}
		})
	}
}
