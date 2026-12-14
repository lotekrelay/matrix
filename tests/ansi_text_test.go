package matrix_test

import (
	"reflect"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/rivo/uniseg"

	m "github.com/nickheyer/matrix"
	"github.com/nickheyer/matrix/matrixtest"
)

func splitClusters(s string) []string {
	var out []string
	gr := uniseg.NewGraphemes(s)
	for gr.Next() {
		out = append(out, gr.Str())
	}
	return out
}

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
	if w := m.ANSIStringWidth(raw); w != m.StringWidth("Hello 世界! ok") {
		t.Fatalf("ANSIStringWidth got %d, want %d", w, m.StringWidth("Hello 世界! ok"))
	}
	// Combining mark split across SGR still measures as 1 cell.
	if w := m.ANSIStringWidth("e\x1b[31m\u0301\x1b[0m"); w != 1 {
		t.Fatalf("expected combined width 1, got %d", w)
	}
}

func TestANSITruncate(t *testing.T) {
	if got := m.ANSITruncate("\x1b[31mhello\x1b[0m", 0, "…"); got != "" {
		t.Fatalf("maxW=0 got %q", got)
	}
	// No truncation when already fitting.
	orig := "\x1b[31mhi\x1b[0m"
	if got := m.ANSITruncate(orig, 5, "…"); got != orig {
		t.Fatalf("expected unchanged %q, got %q", orig, got)
	}

	// Truncates styled text cleanly, drops unused color right at boundary, closes SGR.
	got := m.ANSITruncate("\x1b[31mabc\x1b[32mdef\x1b[0m", 4, "…")
	if got != "\x1b[31mabc…\x1b[0m" {
		t.Fatalf("unexpected truncation: %q", got)
	}
	if m.ANSIStringWidth(got) != 4 {
		t.Fatalf("width = %d, want 4", m.ANSIStringWidth(got))
	}

	// Truncates OSC 8 hyperlink and closes both OSC 8 and SGR.
	linked := "\x1b]8;;https://go.dev\x07\x1b[34mhello world\x1b[0m\x1b]8;;\x07"
	tlink := m.ANSITruncate(linked, 6, "…")
	if m.StripANSI(tlink) != "hello…" || !strings.HasSuffix(tlink, "\x1b]8;;\x1b\\\x1b[0m") {
		t.Fatalf("unexpected truncated link: %q", tlink)
	}

	// Wide CJK chars never split mid-glyph.
	cjk := m.ANSITruncate("\x1b[33m你好世界\x1b[0m", 5, "…")
	if m.StripANSI(cjk) != "你好…" || m.ANSIStringWidth(cjk) != 5 {
		t.Fatalf("unexpected CJK truncate(5): %q (w=%d)", cjk, m.ANSIStringWidth(cjk))
	}
	cjk4 := m.ANSITruncate("\x1b[33m你好世界\x1b[0m", 4, "…")
	if m.StripANSI(cjk4) != "你…" || m.ANSIStringWidth(cjk4) != 3 {
		t.Fatalf("unexpected CJK truncate(4): %q (w=%d)", cjk4, m.ANSIStringWidth(cjk4))
	}
}

func TestANSIWrap(t *testing.T) {
	if got := m.ANSIWrap("\x1b[31mhi\x1b[0m", 0, m.WrapWord); got != nil {
		t.Fatalf("expected nil for maxW=0, got %#v", got)
	}

	// Styling & OSC 8 hyperlink preserved across wrapped lines and closed on every line.
	s := "\x1b[1;38;2;255;100;0;4:3;58:2::0:200:255m\x1b]8;;https://go.dev\x07hello world again\x1b]8;;\x07\x1b[0m"
	lines := m.ANSIWrap(s, 11, m.WrapWord)
	if len(lines) != 2 {
		t.Fatalf("expected 2 wrapped lines, got %d: %#v", len(lines), lines)
	}
	if m.StripANSI(lines[0]) != "hello world" || m.StripANSI(lines[1]) != "again" {
		t.Fatalf("unexpected wrapped text: %#v", lines)
	}
	for i, ln := range lines {
		if m.ANSIStringWidth(ln) > 11 {
			t.Fatalf("line %d exceeds maxW: %d (%q)", i, m.ANSIStringWidth(ln), ln)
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
	ml := m.ANSIWrap("\x1b[32mline1\nline2-very-long\x1b[0m", 8, m.WrapTruncate)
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
	mixed := m.ANSIWrap("\x1b[31mred\x1b[0m\nplain", 20, m.WrapWord)
	if len(mixed) != 2 || mixed[1] != "plain" {
		t.Fatalf("unexpected mixed lines: %#v", mixed)
	}

	// ANSIWrap with CJK and hyphenated words preserves colors across UAX #14 breaks.
	cjkWrap := m.ANSIWrap("\x1b[36mこんにちは世界\x1b[0m", 6, m.WrapWord)
	if len(cjkWrap) != 3 || m.StripANSI(cjkWrap[0]) != "こんに" || m.StripANSI(cjkWrap[1]) != "ちは世" || m.StripANSI(cjkWrap[2]) != "界" {
		t.Fatalf("unexpected ANSIWrap CJK: %#v", cjkWrap)
	}
	for i, ln := range cjkWrap {
		if sp := m.ParseANSI(ln); len(sp) != 1 || sp[0].Style.FG != m.ANSI16(6) {
			t.Fatalf("CJK line %d lost cyan FG: %#v", i, sp)
		}
	}
	charWrap := m.ANSIWrap("\x1b[31mabcdef\x1b[0m", 2, m.WrapChar)
	if len(charWrap) != 3 || m.StripANSI(charWrap[0]) != "ab" || m.StripANSI(charWrap[2]) != "ef" {
		t.Fatalf("unexpected ANSIWrap WrapChar: %#v", charWrap)
	}
}

func TestSanitizeANSI(t *testing.T) {
	// Zero-alloc fast path on clean ASCII + tab.
	clean := "hello\tworld 123!"
	allocs := testing.AllocsPerRun(50, func() {
		if got := m.SanitizeANSI(clean); got != clean {
			t.Fatalf("SanitizeANSI(%q) = %q", clean, got)
		}
	})
	if allocs != 0 {
		t.Fatalf("SanitizeANSI fast path allocated %.1f times, want 0", allocs)
	}

	// Keeps safe SGR & OSC 8, strips dangerous CSI/OSC/DCS/APC/controls/invalid UTF-8, closes unclosed OSC 8.
	dirty := "\x1b[31;1merr\x1b[2J\x1b[H\x1b[?1049h\x1b[?31m\x1b]0;evil\x07\x1bPqbad\x1b\\\x1b_Gbad\x1b\\\x1b7\x00\r\n\x07\x7f\u0085\x9b32m\xff\t👨‍👩‍👧‍👦\x1b]8;;https://go.dev\x07go\x1b"
	got := m.SanitizeANSI(dirty)
	want := "\x1b[31;1merr\t👨‍👩‍👧‍👦\x1b]8;;https://go.dev\x07go\x1b]8;;\x1b\\"
	if got != want {
		t.Fatalf("SanitizeANSI:\n got: %q\nwant: %q", got, want)
	}
	if !utf8.ValidString(got) {
		t.Fatalf("SanitizeANSI produced invalid UTF-8: %q", got)
	}

	// Already-closed OSC 8 is not closed twice.
	closed := "\x1b]8;;https://go.dev\x07go\x1b]8;;\x07"
	if got := m.SanitizeANSI(closed); got != closed {
		t.Fatalf("already-closed OSC 8 changed: got %q want %q", got, closed)
	}

	// Unsafe OSC 8 containing control chars in URI is stripped.
	unsafeLink := "\x1b]8;;https://ex\x00.com\x07hi\x1b]8;;\x07"
	if got := m.SanitizeANSI(unsafeLink); strings.Contains(got, "https://") {
		t.Fatalf("unsafe OSC 8 was not stripped: %q", got)
	}
}

func TestFuzzyMatchAndTextOps(t *testing.T) {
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

	// StyleIndices with Unicode & messy indices.
	matched := m.NewStyle().FGColor(m.RGB(255, 0, 0)).Bold()
	unmatched := m.NewStyle().FGColor(m.RGB(200, 200, 200))
	ispans := m.StyleIndices("Café日本語", []int{5, 0, 5, -1, 1, 99}, matched, unmatched)
	if len(ispans) != 4 ||
		ispans[0].Text != "Ca" || !ispans[0].Style.Equal(matched) ||
		ispans[1].Text != "fé日" || !ispans[1].Style.Equal(unmatched) ||
		ispans[2].Text != "本" || !ispans[2].Style.Equal(matched) ||
		ispans[3].Text != "語" || !ispans[3].Style.Equal(unmatched) {
		t.Fatalf("unexpected StyleIndices: %#v", ispans)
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
}

func TestWordBoundaries(t *testing.T) {
	if m.PrevWordBoundary(nil, 5) != 0 || m.NextWordBoundary(nil, -1) != 0 {
		t.Fatal("empty clusters boundary failed")
	}

	cl := splitClusters("  foo_bar123-baz/qux  🎉1️⃣ + café  ")
	// Walk forward with NextWordBoundary and collect slice strings.
	var fwd []string
	pos := 0
	for pos < len(cl) {
		next := m.NextWordBoundary(cl, pos)
		if next <= pos {
			t.Fatalf("NextWordBoundary stalled at %d", pos)
		}
		fwd = append(fwd, strings.Join(cl[pos:next], ""))
		pos = next
	}
	wantFwd := []string{"  foo_bar123", "-", "baz", "/", "qux", "  🎉1️⃣", " +", " café", "  "}
	if !reflect.DeepEqual(fwd, wantFwd) {
		t.Fatalf("NextWordBoundary steps:\n got: %q\nwant: %q", fwd, wantFwd)
	}

	// Walk backward with PrevWordBoundary.
	var bwd []string
	pos = len(cl)
	for pos > 0 {
		prev := m.PrevWordBoundary(cl, pos)
		if prev >= pos {
			t.Fatalf("PrevWordBoundary stalled at %d", pos)
		}
		bwd = append(bwd, strings.Join(cl[prev:pos], ""))
		pos = prev
	}
	wantBwd := []string{"café  ", "+ ", "🎉1️⃣ ", "qux  ", "/", "baz", "-", "foo_bar123", "  "}
	if !reflect.DeepEqual(bwd, wantBwd) {
		t.Fatalf("PrevWordBoundary steps:\n got: %q\nwant: %q", bwd, wantBwd)
	}

	// Mid-word jumps to start/end of that word.
	simple := splitClusters("hello world")
	if got := m.PrevWordBoundary(simple, 3); got != 0 {
		t.Fatalf("PrevWordBoundary mid-word got %d, want 0", got)
	}
	if got := m.NextWordBoundary(simple, 3); got != 5 {
		t.Fatalf("NextWordBoundary mid-word got %d, want 5", got)
	}
}

func TestBlend1DAnd2D(t *testing.T) {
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

	if m.Blend2D(0, 4, 0, a, b) != nil || m.Blend2D(4, 0, 0, a, b) != nil || m.Blend2D(4, 4, 0) != nil {
		t.Fatal("expected nil on invalid Blend2D args")
	}

	// 0 deg: each row equals Blend1D(width).
	g0 := m.Blend2D(5, 3, 0, a, b, c)
	if len(g0) != 15 {
		t.Fatalf("expected 15 colors, got %d", len(g0))
	}
	for y := range 3 {
		for x := range 5 {
			if g0[y*5+x] != g1[x] {
				t.Fatalf("0deg mismatch at (%d,%d): got %v want %v", x, y, g0[y*5+x], g1[x])
			}
		}
	}

	// 90 deg: each column equals Blend1D(height).
	colGrad := m.Blend1D(4, a, b)
	g90 := m.Blend2D(3, 4, 90, a, b)
	for y := range 4 {
		for x := range 3 {
			if g90[y*3+x] != colGrad[y] {
				t.Fatalf("90deg mismatch at (%d,%d): got %v want %v", x, y, g90[y*3+x], colGrad[y])
			}
		}
	}

	// 45 deg diagonal: (0,0)=a, (w-1,h-1)=b, opposite corners equal midpoint.
	g45 := m.Blend2D(4, 4, 45, a, b)
	if g45[0] != a || g45[15] != b || g45[3].HexString() != g45[12].HexString() {
		t.Fatalf("45deg corners mismatch: tl=%v tr=%v bl=%v br=%v", g45[0], g45[3], g45[12], g45[15])
	}
	mid := m.LerpOKLCH(a, b, 0.5)
	if g45[3].HexString() != mid.HexString() {
		t.Fatalf("45deg anti-diagonal mismatch: got %v want %v", g45[3], mid)
	}
}

func TestBorderKindsSideColorsAndGradient(t *testing.T) {
	cases := []struct {
		name    string
		style   m.Style
		wantTop string
		wantMid string
		wantBot string
	}{
		{"ASCII", m.NewStyle().W(5).H(3).WithBorder(m.BorderASCII), "+---+", "|   |", "+---+"},
		{"Markdown", m.NewStyle().W(5).H(3).WithBorder(m.BorderMarkdown), "|---|", "|   |", "|---|"},
		{"OuterHalfBlock", m.NewStyle().W(5).H(3).WithBorder(m.BorderOuterHalfBlock), "▛▀▀▀▜", "▌   ▐", "▙▄▄▄▟"},
		{"InnerHalfBlock", m.NewStyle().W(5).H(3).WithBorder(m.BorderInnerHalfBlock), "▗▄▄▄▖", "▐   ▌", "▝▀▀▀▘"},
		{"Custom", m.NewStyle().W(5).H(3).WithCustomBorder(m.BorderGlyphs{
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

	// Per-side BorderColors.
	topC := m.RGB(255, 0, 0)
	rightC := m.RGB(0, 255, 0)
	botC := m.RGB(0, 0, 255)
	leftC := m.RGB(255, 255, 0)
	hSides := matrixtest.Render(t, m.Box(m.Props{
		Style: m.NewStyle().W(5).H(3).WithBorder(m.BorderSingle).BorderSideColors(topC, rightC, botC, leftC),
	}), matrixtest.WithSize(5, 3))
	buf := hSides.Screen()
	if buf.At(2, 0).FG != topC || buf.At(4, 1).FG != rightC || buf.At(2, 2).FG != botC || buf.At(0, 1).FG != leftC {
		t.Fatalf("side colors mismatch: top=%v right=%v bot=%v left=%v",
			buf.At(2, 0).FG, buf.At(4, 1).FG, buf.At(2, 2).FG, buf.At(0, 1).FG)
	}

	// Perimeter BorderGradient + BorderBlendOffset (positive and negative).
	c1 := m.RGB(255, 0, 0)
	c2 := m.RGB(0, 0, 255)
	perim := 2*(6+4) - 4
	expectedGrad := m.Blend1D(perim, c1, c2)
	hGrad := matrixtest.Render(t, m.Box(m.Props{
		Style: m.NewStyle().W(6).H(4).WithBorder(m.BorderRounded).BorderBlend(c1, c2),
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
		Style: m.NewStyle().W(6).H(4).WithBorder(m.BorderRounded).BorderBlend(c1, c2).BorderBlendOffset(3),
	}), matrixtest.WithSize(6, 4))
	if gotCell(hShift.Screen(), 0, 0) != wantCell(expectedGrad[3]) {
		t.Fatalf("BorderBlendOffset(3) mismatch at (0,0): got %v want %v",
			gotCell(hShift.Screen(), 0, 0), wantCell(expectedGrad[3]))
	}
	hNegShift := matrixtest.Render(t, m.Box(m.Props{
		Style: m.NewStyle().W(6).H(4).WithBorder(m.BorderRounded).BorderBlend(c1, c2).BorderBlendOffset(-1),
	}), matrixtest.WithSize(6, 4))
	if gotCell(hNegShift.Screen(), 0, 0) != wantCell(expectedGrad[perim-1]) {
		t.Fatalf("BorderBlendOffset(-1) mismatch at (0,0): got %v want %v",
			gotCell(hNegShift.Screen(), 0, 0), wantCell(expectedGrad[perim-1]))
	}

	// Style.Equal and Style.Merge cover new border fields.
	s1 := m.NewStyle().WithCustomBorder(m.BorderGlyphs{Top: '='}).BorderSideColors(topC, m.NoColor, m.NoColor, m.NoColor).BorderBlend(c1, c2).BorderBlendOffset(2)
	s2 := m.NewStyle().WithCustomBorder(m.BorderGlyphs{Top: '='}).BorderSideColors(topC, m.NoColor, m.NoColor, m.NoColor).BorderBlend(c1, c2).BorderBlendOffset(2)
	if !s1.Equal(s2) {
		t.Fatal("identical border styles did not compare Equal")
	}
	if s1.Equal(s2.BorderBlendOffset(4)) || s1.Equal(s2.BorderBlend(c2, c1)) || s1.Equal(s2.BorderSideColors(botC, m.NoColor, m.NoColor, m.NoColor)) {
		t.Fatal("differing border styles compared Equal")
	}
	merged := s1.Merge(m.NewStyle().BorderSideColors(m.NoColor, rightC, m.NoColor, m.NoColor).BorderBlendOffset(5))
	if merged.BorderColors[0] != topC || merged.BorderColors[1] != rightC || merged.BorderGradientOffset != 5 || merged.CustomBorder.Top != '=' {
		t.Fatalf("Style.Merge failed on border fields: %+v", merged)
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
}
