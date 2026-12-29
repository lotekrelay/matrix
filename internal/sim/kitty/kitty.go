// Package kitty simulates the terminal side of the Kitty graphics protocol.
package kitty

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"errors"
	"fmt"
	"hash/fnv"
	"image"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/sim"
	"github.com/lotekrelay/matrix/internal/uni"
	"github.com/lotekrelay/matrix/style"
)

// Dialect selects the terminal behavior that a [Sim] emulates for the Kitty graphics protocol.
type Dialect uint8

// Kitty graphics dialects.
const (
	Kitty   Dialect = iota // Standard Kitty behavior.
	Konsole                // Konsole behavior, sharing one image store across screens.
)

// String returns "kitty" or "konsole".
func (d Dialect) String() string {
	if d == Konsole {
		return "konsole"
	}
	return "kitty"
}

// Settings holds the configuration and statistics pointers shared with a [Sim].
// All fields must be non-nil; callers may read or update their values between calls.
type Settings struct {
	Dialect *Dialect     // Target terminal dialect.
	Cell    *image.Point // Cell dimensions in pixels.
	Stats   *Stats       // Protocol statistics counters.
}

// Sim simulates the terminal side of the Kitty graphics protocol and records protocol violations.
type Sim struct {
	Settings

	cursor    style.Point
	saved     style.Point // Cursor position saved by DECSC.
	savedMain style.Point // Main screen cursor saved while on the alternate screen.
	margins   *margins
	screens   [2]screen // Index 0 is the main screen; index 1 is the alternate screen.
	alt       bool
	shared    map[uint32]*picture // Shared image store used by Konsole.
	upload    *upload             // In-progress multi-chunk image upload.
	partial   string              // Incomplete escape sequence carried over to the next Feed call.
	replies   strings.Builder
	broken    []string // Recorded protocol violations.

	inSync  bool           // Inside a synchronized update (DEC mode 2026).
	synced  bool           // Current Feed call saw a DEC mode 2026 toggle.
	atStart map[int64]bool // Placement IDs present when the current frame started.
	gapped  map[int64]bool // Placement IDs from atStart deleted during the current frame.
	vacated []*placed      // Frame-start placements whose rect became unoccupied during the frame.
}

// Placement describes an image currently placed on a [Sim] screen.
type Placement struct {
	ImageID     uint32          // Uploaded image ID.
	PlacementID int64           // Placement ID, or 0 (Kitty) / -1 (Konsole) when unset.
	Rect        style.Rect      // Cell rectangle covered by the placement.
	ZIndex      int32           // Stacking order relative to text and other placements.
	Source      image.Rectangle // Cropped source region of the image in pixels.
	ImageSize   image.Point     // Full image dimensions in pixels.
	Pix         []byte          // Full image pixels in non-premultiplied RGBA order (4 bytes per pixel).
}

// Pixels returns the cropped pixel region shown by p.
func (p Placement) Pixels() *graphics.Framebuffer {
	return Crop(p.Pix, p.ImageSize, p.Source)
}

// Crop extracts the source sub-rectangle from an RGBA pixel buffer of the given image size.
func Crop(pix []byte, size image.Point, source image.Rectangle) *graphics.Framebuffer {
	out := graphics.NewFramebuffer(source.Dx(), source.Dy())
	whole := image.NRGBA{Pix: pix, Stride: size.X * 4, Rect: image.Rectangle{Max: size}}
	for y := range source.Dy() {
		from := whole.PixOffset(source.Min.X, source.Min.Y+y)
		copy(out.Pix[y*out.Stride:], whole.Pix[from:from+source.Dx()*4])
	}
	return out
}

// Stats records protocol operation counts and peak resource usage observed by a [Sim].
type Stats struct {
	Uploads           int
	CompressedUploads int
	UploadRawBytes    int
	UploadWireBytes   int
	Puts              int
	Deletes           int
	DeleteAlls        int
	SixelImages       int
	Frames            int
	FailedPuts        int
	RejectedUploads   int
	ErrorReplies      int
	MaxImageID        uint32
	PeakStoredImages  int
	PeakStoredBytes   int
	PeakPlacements    int
}

// New returns a new [Sim] configured with settings and initializes settings.Cell to 8x16 pixels.
func New(settings Settings) *Sim {
	*settings.Cell = image.Pt(8, 16)
	s := &Sim{
		Settings: settings,
		shared:   make(map[uint32]*picture),
		atStart:  make(map[int64]bool),
		gapped:   make(map[int64]bool),
	}
	for i := range s.screens {
		s.screens[i].images = make(map[uint32]*picture)
	}
	return s
}

// Feed parses terminal output raw and updates s.
func (s *Sim) Feed(raw string) {
	s.synced = false
	if !s.inSync {
		s.beginFrame()
	}
	rest := s.partial + raw
	for rest != "" {
		seq, n := sim.Next(rest)
		if n == 0 {
			break
		}
		rest = rest[n:]
		switch seq.Kind {
		case sim.Text:
			s.cursor.X += uni.Width(seq.Body)
		case sim.Control:
			s.control(seq.Body)
		case sim.Escape:
			if seq.Body == "" {
				s.escape(seq.Final)
			}
		case sim.CSI:
			s.csi(seq.Body, seq.Final)
		case sim.String:
			switch {
			case seq.Final == '_' && strings.HasPrefix(seq.Body, "G"):
				s.command(seq.Body[1:])
			case seq.Final == 'P' && isSixel(seq.Body):
				s.Stats.SixelImages++
			}
		}
	}
	if strings.HasPrefix(rest, "\x1b_") {
		s.violate("unterminated APC sequence")
		rest = ""
	}
	s.partial = rest
	if !s.inSync {
		s.endFrame(!s.synced)
	}
}

// Err returns all protocol violations recorded so far, or nil if none occurred.
func (s *Sim) Err() error {
	if len(s.broken) == 0 {
		return nil
	}
	return errors.New(strings.Join(s.broken, "\n"))
}

// Require fails tb if s has recorded any protocol violations, labeling the failure with phase.
func (s *Sim) Require(tb sim.TB, phase string) {
	tb.Helper()
	if err := s.Err(); err != nil {
		tb.Fatalf("utility: %s: the output breaks the graphics protocol of %s:\n%v", phase, *s.Dialect, err)
	}
}

// TakeReplies returns and clears all terminal replies generated since the last call.
func (s *Sim) TakeReplies() string {
	replies := s.replies.String()
	s.replies.Reset()
	return replies
}

// AltScreen reports whether the alternate screen buffer is active.
func (s *Sim) AltScreen() bool {
	return s.alt
}

// PlacementsAs returns the active screen's placements from back to front, transformed by as.
func PlacementsAs[P any](s *Sim, as func(Placement) P) []P {
	shown := s.screen().placements
	out := make([]P, len(shown))
	for i, p := range shown {
		out[i] = as(p.Placement)
	}
	return out
}

// Shown returns a sorted, dialect-independent summary of the active screen's placements for comparing simulators.
func (s *Sim) Shown() []string {
	shown := s.screen().placements
	out := make([]string, len(shown))
	for i, p := range shown {
		sum := fnv.New64a()
		_, _ = sum.Write(p.Pixels().Pix)
		out[i] = fmt.Sprintf("%dx%d cells at (%d,%d), z %d: %dx%d pixels %016x",
			p.Rect.W, p.Rect.H, p.Rect.X, p.Rect.Y, p.ZIndex, p.Source.Dx(), p.Source.Dy(), sum.Sum64())
	}
	slices.Sort(out)
	return out
}

// StoredImages returns the number of images currently in the active store.
func (s *Sim) StoredImages() int {
	return len(s.store())
}

// StoredBytes returns the total RGBA pixel byte size of all images in the active store.
func (s *Sim) StoredBytes() int {
	n := 0
	for _, img := range s.store() {
		n += len(img.pix)
	}
	return n
}

// maxSide is the maximum image width or height in pixels allowed by Kitty.
const maxSide = 10000

type picture struct {
	size image.Point
	pix  []byte // Non-premultiplied RGBA, 4 bytes per pixel.
}

// upload accumulates chunks of an in-progress image transfer.
type upload struct {
	keys keySet
	data []byte
	wire int // Base64 payload bytes received on the wire.
}

type screen struct {
	placements []*placed // Ordered from back to front by ZIndex.
	images     map[uint32]*picture
}

type placed struct {
	Placement
	atStart bool // Present when the current frame began.
}

// margins defines the inclusive top and bottom rows of the scroll region.
// Because Sim does not track screen height, implicit scrolling only occurs when margins are set.
type margins struct{ top, bottom int }

// keySet maps single-byte Kitty graphics control keys to their raw values.
type keySet map[byte]string

func (s *Sim) screen() *screen {
	if s.alt {
		return &s.screens[1]
	}
	return &s.screens[0]
}

func (s *Sim) store() map[uint32]*picture {
	if *s.Dialect == Konsole {
		return s.shared
	}
	return s.screen().images
}

func (s *Sim) violate(format string, args ...any) {
	s.broken = append(s.broken, fmt.Sprintf(format, args...))
}

// reply appends a Kitty protocol response unless suppressed by the q control key.
func (s *Sim) reply(keys keySet, id uint32, placement int64, message string) {
	failed := message != "OK"
	if keys['q'] == "2" || keys['q'] == "1" && !failed {
		return
	}
	if failed {
		s.Stats.ErrorReplies++
	}
	fmt.Fprintf(&s.replies, "\x1b_Gi=%d", id)
	if placement > 0 && (*s.Dialect == Kitty || !failed) {
		fmt.Fprintf(&s.replies, ",p=%d", placement)
	}
	fmt.Fprintf(&s.replies, ";%s\x1b\\", message)
}

func (s *Sim) control(c string) {
	switch c {
	case "\b":
		s.cursor.X = max(s.cursor.X-1, 0)
	case "\t":
		s.cursor.X = (s.cursor.X/sim.TabWidth + 1) * sim.TabWidth
	case "\n":
		s.lineFeed()
	case "\r":
		s.cursor.X = 0
	}
}

func (s *Sim) lineFeed() {
	if s.margins != nil && s.cursor.Y == s.margins.bottom {
		s.scroll(1)
		return
	}
	s.cursor.Y++
}

func (s *Sim) escape(final byte) {
	switch final {
	case '7':
		s.saved = s.cursor
	case '8':
		s.cursor = s.saved
	case 'D':
		s.lineFeed()
	case 'E':
		s.cursor.X = 0
		s.lineFeed()
	case 'M':
		if s.margins != nil && s.cursor.Y == s.margins.top {
			s.scroll(-1)
		} else {
			s.cursor.Y = max(s.cursor.Y-1, 0)
		}
	case 'c':
		s.switchScreen(false)
		s.eraseDisplay(false)
		s.margins, s.cursor, s.saved = nil, style.Point{}, style.Point{}
	}
}

func (s *Sim) csi(params string, final byte) {
	if modes, ok := strings.CutPrefix(params, "?"); ok {
		if final == 'h' || final == 'l' {
			for mode := range strings.SplitSeq(modes, ";") {
				s.setMode(mode, final == 'h')
			}
		}
		return
	}
	if strings.Trim(params, "0123456789;") != "" {
		return
	}
	args := sim.ParamsOf(params)
	n := max(args.At(0, 1), 1)
	switch final {
	case 'A':
		s.cursor.Y = max(s.cursor.Y-n, 0)
	case 'B', 'e':
		s.cursor.Y += n
	case 'C', 'a':
		s.cursor.X += n
	case 'D':
		s.cursor.X = max(s.cursor.X-n, 0)
	case 'E':
		s.cursor = style.Point{Y: s.cursor.Y + n}
	case 'F':
		s.cursor = style.Point{Y: max(s.cursor.Y-n, 0)}
	case 'G', '`':
		s.cursor.X = n - 1
	case 'H', 'f':
		s.cursor = style.Point{X: max(args.At(1, 1)-1, 0), Y: n - 1}
	case 'd':
		s.cursor.Y = n - 1
	case 'J':
		if part := args.At(0, 0); part == 2 || part == 3 {
			s.eraseDisplay(part == 3)
		}
	case 'L', 'M':
		s.cursor.X = 0
	case 'S':
		s.scroll(n)
	case 'T':
		s.scroll(-n)
	case 'r':
		s.margins, s.cursor = nil, style.Point{}
		if bottom := args.At(1, 0); bottom > n {
			s.margins = &margins{top: n - 1, bottom: bottom - 1}
		}
	case 's':
		s.saved = s.cursor
	case 'u':
		s.cursor = s.saved
	}
}

func (s *Sim) setMode(mode string, on bool) {
	switch mode {
	case "2026":
		s.synced = true
		s.endFrame(!on)
		s.inSync = on
		s.beginFrame()
	case "47", "1047":
		s.switchScreen(on)
	case "1049":
		if on && !s.alt {
			s.savedMain = s.cursor
		} else if !on && s.alt {
			s.cursor = s.savedMain
		}
		s.switchScreen(on)
	}
}

// scroll shifts placements up by n rows (or down if n is negative).
// When scroll margins are active, only placements within the margins move and any clipped portion is cropped.
func (s *Sim) scroll(n int) {
	screen := s.screen()
	screen.placements = slices.DeleteFunc(screen.placements, func(p *placed) bool {
		if s.margins == nil {
			p.Rect.Y -= n
			return p.Rect.Bottom() <= 0
		}
		top, end := s.margins.top, s.margins.bottom+1
		if p.Rect.Y < top || p.Rect.Bottom() > end {
			return false
		}
		moved := p.Rect.Add(style.Point{Y: -n})
		p.Rect = moved.Intersect(style.Rect{
			Point: style.Point{X: moved.X, Y: top},
			Size:  style.Size{W: moved.W, H: end - top},
		})
		if p.Rect.Empty() {
			return true
		}
		above, below := p.Rect.Y-moved.Y, moved.Bottom()-p.Rect.Bottom()
		height := p.Source.Dy()
		p.Source.Min.Y += height * above / moved.H
		p.Source.Max.Y -= height * below / moved.H
		return false
	})
}

func (s *Sim) eraseDisplay(scrollback bool) {
	if *s.Dialect == Kitty {
		s.removeWhere(anyPlacement)
		clear(s.screen().images)
		return
	}
	if !scrollback {
		s.removeWhere(anyPlacement)
		return
	}
	clear(s.shared)
	if s.alt {
		s.screens[0].placements = nil
	} else {
		s.removeWhere(anyPlacement)
	}
}

func (s *Sim) switchScreen(alt bool) {
	if alt == s.alt {
		if alt && *s.Dialect == Konsole {
			s.removeWhere(anyPlacement)
		}
		return
	}
	if alt {
		s.screens[1].placements = nil
		clear(s.screens[1].images)
	}
	s.alt = alt
	s.beginFrame()
}

func (s *Sim) beginFrame() {
	clear(s.atStart)
	clear(s.gapped)
	s.vacated = nil
	for _, p := range s.screen().placements {
		p.atStart = true
		if p.PlacementID > 0 {
			s.atStart[p.PlacementID] = true
		}
	}
}

func (s *Sim) endFrame(count bool) {
	if s.upload != nil {
		s.violate("frame ended with an unfinished multi-chunk image upload")
		s.upload = nil
	}
	if count {
		s.Stats.Frames++
	}
}

func (s *Sim) command(cmd string) {
	header, payload, _ := strings.Cut(cmd, ";")
	keys := make(keySet)
	for key := range strings.SplitSeq(header, ",") {
		if key == "" {
			continue
		}
		if len(key) < 3 || key[1] != '=' {
			s.violate("malformed control key %q in %q", key, header)
			return
		}
		keys[key[0]] = key[2:]
	}

	if s.upload != nil {
		if len(keys) != 1 || keys['m'] != "0" && keys['m'] != "1" {
			s.violate("continuation chunk carried extra keys: %q", header)
			s.upload = nil
			return
		}
		s.addChunk(payload, keys['m'] == "1")
		return
	}

	switch action := keys['a']; action {
	case "q":
		s.reply(keys, s.id(keys, 'i'), 0, "OK")
	case "", "t", "T":
		s.upload = &upload{keys: keys}
		s.addChunk(payload, keys['m'] == "1")
	case "p":
		if payload != "" {
			s.violate("a=p carried a payload")
		}
		s.place(keys, s.id(keys, 'i'))
	case "d":
		s.delete(keys)
	default:
		s.violate("unexpected action a=%q in %q", action, header)
	}
}

// addChunk appends a base64 payload chunk to the active upload and finalizes it when more is false.
func (s *Sim) addChunk(payload string, more bool) {
	if len(payload) > 4096 {
		s.violate("base64 chunk of %d bytes exceeds the 4096 byte limit", len(payload))
	}
	if more && len(payload)%4 != 0 {
		s.violate("non-final base64 chunk length %d is not a multiple of 4", len(payload))
	}
	if data, err := base64.StdEncoding.DecodeString(payload); err != nil {
		s.violate("invalid base64 chunk: %v", err)
	} else {
		s.upload.data = append(s.upload.data, data...)
		s.upload.wire += len(payload)
	}
	if !more {
		upload := s.upload
		s.upload = nil
		s.finish(upload)
	}
}

// id parses a positive 31-bit integer ID for key, returning 0 if unset or invalid.
// IDs are limited to 31 bits because Konsole parses them as signed int32.
func (s *Sim) id(keys keySet, key byte) uint32 {
	v := keys[key]
	if v == "" {
		return 0
	}
	n, err := strconv.ParseUint(v, 10, 31)
	if err != nil {
		s.violate("key %c=%q is not a positive 31-bit integer", key, v)
		return 0
	}
	return uint32(n)
}

func (s *Sim) number(keys keySet, key byte) int {
	v := keys[key]
	if v == "" {
		return 0
	}
	n, err := strconv.ParseInt(v, 10, 32)
	if err != nil {
		s.violate("key %c=%q is not a 32-bit integer", key, v)
		return 0
	}
	return int(n)
}

func (s *Sim) finish(upload *upload) {
	keys := upload.keys
	id := s.id(keys, 'i')
	if id == 0 {
		s.violate("image transmitted without an id (i=) cannot be placed or freed later")
		return
	}
	img, ok := s.decode(id, upload)
	if !ok {
		return
	}
	if *s.Dialect == Kitty && max(img.size.X, img.size.Y) > maxSide {
		s.Stats.RejectedUploads++
		if keys['q'] == "2" {
			s.violate("image %d: %dx%d exceeds the terminal's %d px limit and q=2 hides the rejection",
				id, img.size.X, img.size.Y, maxSide)
		}
		s.reply(keys, id, 0, fmt.Sprintf("EINVAL:Image too large, width or height greater than %d", maxSide))
		return
	}

	store := s.store()
	if store[id] != nil && *s.Dialect == Kitty {
		s.removeWhere(func(p *placed) bool { return p.ImageID == id })
	}
	store[id] = img

	s.Stats.Uploads++
	s.Stats.UploadRawBytes += len(img.pix)
	s.Stats.UploadWireBytes += upload.wire
	s.Stats.MaxImageID = max(s.Stats.MaxImageID, id)
	s.Stats.PeakStoredImages = max(s.Stats.PeakStoredImages, len(store))
	s.Stats.PeakStoredBytes = max(s.Stats.PeakStoredBytes, s.StoredBytes())

	if keys['a'] == "T" {
		s.place(keys, id)
		return
	}
	s.reply(keys, id, 0, "OK")
}

func (s *Sim) decode(id uint32, upload *upload) (*picture, bool) {
	keys, data := upload.keys, upload.data
	depth := 4
	switch keys['f'] {
	case "", "32":
	case "24":
		depth = 3
	default:
		s.violate("image %d: unsupported pixel format f=%q", id, keys['f'])
		return nil, false
	}
	if medium := keys['t']; medium != "" && medium != "d" {
		s.violate("image %d: unsupported transmission medium t=%q", id, medium)
		return nil, false
	}
	switch keys['o'] {
	case "":
	case "z":
		inflated, err := inflate(data)
		if err != nil {
			s.violate("image %d: o=z payload is not a zlib stream: %v", id, err)
			return nil, false
		}
		data = inflated
		s.Stats.CompressedUploads++
	default:
		s.violate("image %d: unsupported compression o=%q", id, keys['o'])
		return nil, false
	}
	w, h := s.number(keys, 's'), s.number(keys, 'v')
	if w <= 0 || h <= 0 || len(data) != w*h*depth {
		s.violate("image %d: payload is %d bytes, want %d (%dx%dx%d)", id, len(data), w*h*depth, w, h, depth)
		return nil, false
	}
	if depth == 3 {
		pix := make([]byte, 0, w*h*4)
		for rgb := range slices.Chunk(data, 3) {
			pix = append(append(pix, rgb...), 255)
		}
		data = pix
	}
	return &picture{size: image.Pt(w, h), pix: data}, true
}

func inflate(data []byte) ([]byte, error) {
	r, err := zlib.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	return io.ReadAll(r)
}

func (s *Sim) place(keys keySet, id uint32) {
	s.Stats.Puts++
	placement := int64(0)
	if *s.Dialect == Konsole {
		placement = -1
	}
	if _, ok := keys['p']; ok {
		if placement, ok = s.placementID(keys); !ok {
			return
		}
	}

	img := s.store()[id]
	if id == 0 || img == nil {
		s.Stats.FailedPuts++
		if keys['q'] == "2" {
			s.violate("placement references image %d which the terminal does not store, and q=2 hides the error", id)
		}
		message := "ENOENT:No such image"
		if *s.Dialect == Kitty {
			message = fmt.Sprintf("ENOENT:Put command refers to non-existent image with id: %d and number: 0", id)
		}
		s.reply(keys, id, placement, message)
		return
	}
	source, ok := s.crop(keys, id, img)
	if !ok {
		return
	}
	p := &placed{Placement: Placement{
		ImageID:     id,
		PlacementID: placement,
		Rect:        style.Rect{Point: s.cursor, Size: s.cells(keys, source.Size())},
		ZIndex:      int32(s.number(keys, 'z')),
		Source:      source,
		ImageSize:   img.size,
		Pix:         img.pix,
	}}
	s.findGap(p)

	screen := s.screen()
	var replaced []*placed
	if placement > 0 || placement == 0 && *s.Dialect == Konsole {
		screen.placements = slices.DeleteFunc(screen.placements, func(old *placed) bool {
			same := old.ImageID == id && old.PlacementID == placement
			if same {
				replaced = append(replaced, old)
			}
			return same
		})
	}
	at := slices.IndexFunc(screen.placements, func(old *placed) bool { return old.ZIndex > p.ZIndex })
	if at < 0 {
		at = len(screen.placements)
	}
	screen.placements = slices.Insert(screen.placements, at, p)
	for _, old := range replaced {
		s.noteRemoved(old)
	}
	if *s.Dialect == Konsole {
		s.dropCovered()
	}
	s.Stats.PeakPlacements = max(s.Stats.PeakPlacements, len(screen.placements))

	if keys['C'] != "1" {
		s.cursor.X += p.Rect.W
	}
	s.reply(keys, id, placement, "OK")
}

func (s *Sim) placementID(keys keySet) (id int64, ok bool) {
	n, err := strconv.ParseUint(keys['p'], 10, 31)
	if err != nil {
		s.violate("placement id p=%q is not a non-negative 31-bit integer", keys['p'])
		return 0, false
	}
	return int64(n), true
}

func (s *Sim) crop(keys keySet, id uint32, img *picture) (source image.Rectangle, ok bool) {
	x, y, w, h := s.number(keys, 'x'), s.number(keys, 'y'), s.number(keys, 'w'), s.number(keys, 'h')
	if w == 0 {
		w = img.size.X - x
	}
	if h == 0 {
		h = img.size.Y - y
	}
	if x < 0 || y < 0 || w <= 0 || h <= 0 || x+w > img.size.X || y+h > img.size.Y {
		s.violate("placement of image %d crops x=%d y=%d w=%d h=%d outside its %dx%d pixels",
			id, x, y, w, h, img.size.X, img.size.Y)
		return image.Rectangle{}, false
	}
	return image.Rect(x, y, x+w, y+h), true
}

// cells computes the cell dimensions for a placement from explicit c/r keys or pixel size.
func (s *Sim) cells(keys keySet, size image.Point) style.Size {
	cell := image.Pt(max(s.Cell.X, 1), max(s.Cell.Y, 1))
	cols, rows := s.number(keys, 'c'), s.number(keys, 'r')
	switch {
	case cols > 0 && rows > 0:
		return style.Size{W: cols, H: rows}
	case cols > 0 && *s.Dialect == Kitty:
		return style.Size{W: cols, H: divideUp(size.Y*cols*cell.X/size.X, cell.Y)}
	case rows > 0 && *s.Dialect == Kitty:
		return style.Size{W: divideUp(size.X*rows*cell.Y/size.Y, cell.X), H: rows}
	}
	return style.Size{W: divideUp(size.X, cell.X), H: divideUp(size.Y, cell.Y)}
}

// divideUp returns a divided by b, rounded up and at least 1.
func divideUp(a, b int) int {
	return max((a+b-1)/b, 1)
}

// findGap checks whether p recreates a placement deleted earlier in the same frame, which can cause visible flicker.
func (s *Sim) findGap(p *placed) {
	id := p.PlacementID
	if id > 0 && s.atStart[id] {
		if s.gapped[id] {
			s.violate("placement p=%d was deleted and re-created inside one frame: the terminal can paint the gap", id)
			delete(s.gapped, id)
		}
		return
	}
	i := slices.IndexFunc(s.vacated, func(old *placed) bool {
		return old.Rect == p.Rect && old.Source.Size() == p.Source.Size() && bytes.Equal(old.Pixels().Pix, p.Pixels().Pix)
	})
	if i >= 0 {
		s.violate("image at %+v was moved away or deleted and then re-created there as p=%d inside one frame: "+
			"the terminal can paint the gap", p.Rect, id)
		s.vacated = slices.Delete(s.vacated, i, i+1)
	}
}

// dropCovered removes unnumbered placements completely covered by higher unnumbered placements, matching Konsole.
func (s *Sim) dropCovered() {
	screen := s.screen()
	var cover []style.Rect
	for i := len(screen.placements) - 1; i >= 0; i-- {
		p := screen.placements[i]
		if p.PlacementID >= 0 {
			continue
		}
		if isCovered(p.Rect, cover) {
			screen.placements = slices.Delete(screen.placements, i, i+1)
			s.noteRemoved(p)
			continue
		}
		cover = append(cover, p.Rect)
	}
}

// isCovered reports whether every cell in r falls within at least one rectangle in cover.
func isCovered(r style.Rect, cover []style.Rect) bool {
	for y := r.Y; y < r.Bottom(); y++ {
		for x := r.X; x < r.Right(); x++ {
			at := style.Point{X: x, Y: y}
			if !slices.ContainsFunc(cover, func(c style.Rect) bool { return c.Contains(at) }) {
				return false
			}
		}
	}
	return true
}

// noteRemoved records removed frame-start placements so [Sim.findGap] can detect flicker-prone recreations.
func (s *Sim) noteRemoved(p *placed) {
	if !p.atStart {
		return
	}
	left := s.screen().placements
	if s.atStart[p.PlacementID] &&
		!slices.ContainsFunc(left, func(q *placed) bool { return q.PlacementID == p.PlacementID }) {
		s.gapped[p.PlacementID] = true
	}
	if !slices.ContainsFunc(left, func(q *placed) bool { return q.Rect == p.Rect }) {
		s.vacated = append(s.vacated, p)
	}
}

func anyPlacement(*placed) bool { return true }

func (s *Sim) removeWhere(match func(*placed) bool) {
	screen := s.screen()
	var removed []*placed
	screen.placements = slices.DeleteFunc(screen.placements, func(p *placed) bool {
		if !match(p) {
			return false
		}
		removed = append(removed, p)
		return true
	})
	for _, p := range removed {
		s.noteRemoved(p)
	}
}

// delete removes matching placements. Under Kitty, uppercase selectors also free stored images with no remaining placements.
func (s *Sim) delete(keys keySet) {
	s.Stats.Deletes++
	selector := keys['d']
	free := (selector == "A" || selector == "I") && *s.Dialect == Kitty
	switch selector {
	case "", "a", "A":
		s.Stats.DeleteAlls++
		shown := make(map[uint32]bool)
		for _, p := range s.screen().placements {
			shown[p.ImageID] = true
		}
		s.removeWhere(anyPlacement)
		if free {
			maps.DeleteFunc(s.store(), func(id uint32, _ *picture) bool { return shown[id] })
		}
	case "i", "I":
		id := s.id(keys, 'i')
		if id == 0 {
			s.violate("delete by id without a valid i= key")
			return
		}
		placement, only := int64(0), false
		if _, ok := keys['p']; ok {
			if placement, ok = s.placementID(keys); !ok {
				return
			}
			only = placement > 0 || *s.Dialect == Konsole
		}
		s.removeWhere(func(p *placed) bool {
			return p.ImageID == id && (!only || p.PlacementID == placement)
		})
		isShown := slices.ContainsFunc(s.screen().placements, func(p *placed) bool { return p.ImageID == id })
		if free && !isShown {
			delete(s.store(), id)
		}
	default:
		s.violate("unsupported delete selector d=%q", selector)
	}
}

// isSixel reports whether a DCS body introduces a Sixel image (optional numeric parameters followed by 'q').
func isSixel(body string) bool {
	return strings.HasPrefix(strings.TrimLeft(body, "0123456789;"), "q")
}
