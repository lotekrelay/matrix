package matrix

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
)

// Node is any virtual DOM node returned by a component: an [*Element], a [Stack], or nil.
type Node interface {
	isVNode()
}

// Span is an inline styled text segment inside [RichText].
type Span struct {
	Text  string // Text content of the segment.
	Style Style  // Inline style overriding the parent [RichText] style.
}

// S constructs an inline [Span] with optional [Style].
func S(text string, st ...Style) Span {
	var s Style
	if len(st) > 0 {
		s = st[0]
	}
	return Span{Text: text, Style: s}
}

// CursorShape selects the hardware terminal cursor glyph shape.
type CursorShape uint8

// CursorShape constants select the hardware terminal cursor glyph shape.
const (
	CursorBlock CursorShape = iota
	CursorBar
	CursorUnderline
)

// Cursor configures the hardware terminal cursor relative to a host element's content box,
// supporting shape, blink state (DECSCUSR 1..6), and custom cursor color (OSC 12).
type Cursor struct {
	Active bool        // Whether the hardware cursor is shown inside this element.
	X, Y   int         // 0-based cell coordinates relative to the element's content origin.
	Shape  CursorShape // Cursor glyph shape (DECSCUSR).
	Blink  bool        // Whether the hardware cursor blinks.
	Color  Color       // Optional custom cursor color (OSC 12).
}

// ScrollOffset is a scroll position in cells relative to the content origin.
type ScrollOffset struct {
	X, Y int // Horizontal and vertical scroll offsets in cells.
}

// Props configures a host virtual DOM element ([Box], [Row], [Col], [Grid], [RichText], [Pixels]).
type Props struct {
	// Key identifies the element among siblings across renders.
	Key string
	// ID identifies the element for focus targeting and queries.
	ID string
	// Style configures layout, borders, colors, and typography.
	Style Style

	// Ref receives the read-only [*HostNode] geometry handle on commit as a
	// [Ref] pointer, func(*HostNode), or func(*HostNode) [Cleanup].
	Ref any

	Focusable bool // Whether the element can receive keyboard focus.
	AutoFocus bool // Whether the element claims focus automatically on mount.
	TabIndex  int  // Keyboard Tab traversal order offset.
	FocusTrap bool // Whether Tab focus traversal wraps inside this subtree.

	Scroll        *ScrollOffset // Parent-controlled scroll offset; nil uses internal scroll state.
	DefaultScroll ScrollOffset  // Initial scroll offset applied once on mount when Scroll is nil.

	// Cursor positions and styles the hardware terminal cursor inside this element.
	Cursor Cursor

	OnLayout func(Rect)         // Invoked when the element's committed border-box [Rect] changes.
	OnScroll func(ScrollOffset) // Invoked when user input requests a scroll offset change.

	OnClick            func(*MouseEvent) // Handles primary clicks in the bubble phase.
	OnClickCapture     func(*MouseEvent) // Handles primary clicks in the capture phase.
	OnMouseDown        func(*MouseEvent) // Handles pointer presses in the bubble phase.
	OnMouseDownCapture func(*MouseEvent) // Handles pointer presses in the capture phase.
	OnMouseUp          func(*MouseEvent) // Handles pointer releases in the bubble phase.
	OnMouseUpCapture   func(*MouseEvent) // Handles pointer releases in the capture phase.
	OnMouseMove        func(*MouseEvent) // Handles pointer motion in the bubble phase.
	OnMouseMoveCapture func(*MouseEvent) // Handles pointer motion in the capture phase.
	OnMouseEnter       func(*MouseEvent) // Handles pointer entry onto this node without bubbling.
	OnMouseLeave       func(*MouseEvent) // Handles pointer exit from this node without bubbling.
	OnWheel            func(*MouseEvent) // Handles mouse wheel gestures in the bubble phase.
	OnWheelCapture     func(*MouseEvent) // Handles mouse wheel gestures in the capture phase.
	OnKeyDown          func(*KeyEvent)   // Handles key presses and repeats in the bubble phase.
	OnKeyDownCapture   func(*KeyEvent)   // Handles key presses and repeats in the capture phase.
	OnKeyUp            func(*KeyEvent)   // Handles key releases in the bubble phase.
	OnKeyUpCapture     func(*KeyEvent)   // Handles key releases in the capture phase.
	OnFocus            func(*FocusEvent) // Handles focus arrival in the bubble phase.
	OnFocusCapture     func(*FocusEvent) // Handles focus arrival in the capture phase.
	OnBlur             func(*FocusEvent) // Handles focus departure in the bubble phase.
	OnBlurCapture      func(*FocusEvent) // Handles focus departure in the capture phase.
	OnPaste            func(*PasteEvent) // Handles bracketed paste events in the bubble phase.
	OnPasteCapture     func(*PasteEvent) // Handles bracketed paste events in the capture phase.
}

// ScreenMode controls whether the application renders inline below the shell prompt or on the
// full-screen alternate buffer.
type ScreenMode uint8

// ScreenMode constants configure declarative screen buffer switching via [WindowProps.Screen].
const (
	ScreenInherit ScreenMode = iota
	ScreenAlt
	ScreenInline
)

// MouseMode controls which pointer events the terminal reports.
type MouseMode uint8

// MouseMode constants configure declarative mouse tracking via [WithMouse] or [WindowProps.Mouse].
const (
	MouseModeInherit MouseMode = iota
	MouseModeNone
	MouseModeCell
	MouseModeAll
)

// ProgressBarState describes the visual state of the native terminal progress bar (OSC 9;4).
type ProgressBarState uint8

// ProgressBarState constants configure [ProgressBar].
const (
	ProgressNone ProgressBarState = iota
	ProgressDefault
	ProgressError
	ProgressIndeterminate
	ProgressWarning
)

// ProgressBar configures the terminal emulator's native tab/window progress indicator (OSC 9;4).
type ProgressBar struct {
	State ProgressBarState // Visual progress indicator state.
	Value int              // Completion percentage clamped to [0, 100].
}

// NewProgressBar constructs a [ProgressBar] with value clamped to [0, 100].
func NewProgressBar(state ProgressBarState, value int) *ProgressBar {
	return &ProgressBar{State: state, Value: min(100, max(0, value))}
}

// ProgramState identifies the operational status reported via the Program Status Protocol (OSC 7501).
type ProgramState string

// ProgramState constants enumerate standard OSC 7501 terminal program states.
const (
	StatusIdle    ProgramState = "idle"
	StatusWorking ProgramState = "working"
	StatusBlocked ProgramState = "blocked"
	StatusDone    ProgramState = "done"
	StatusError   ProgramState = "error"
	StatusClear   ProgramState = "clear"
)

// ProgramBlockKind classifies why a [StatusBlocked] program is waiting on the user (OSC 7501).
type ProgramBlockKind string

// ProgramBlockKind constants describe user-attention reasons for [ProgramStatus.Kind].
const (
	BlockNone       ProgramBlockKind = ""
	BlockPermission ProgramBlockKind = "permission"
	BlockQuestion   ProgramBlockKind = "question"
	BlockAuth       ProgramBlockKind = "auth"
)

// ProgramStatus reports live CLI/agent activity to supporting terminals and multiplexers via OSC 7501.
type ProgramStatus struct {
	ID      string           // Optional identifier distinguishing concurrent status reports.
	State   ProgramState     // Operational state reported to the terminal.
	Kind    ProgramBlockKind // Wait reason when State is [StatusBlocked].
	Message string           // Short human-readable status message.
	Percent int              // Optional 0..100 when >= 0; -1 omits percentage.
}

// NewProgramStatus creates a [ProgramStatus] report (Percent defaults to -1).
func NewProgramStatus(state ProgramState, message string) *ProgramStatus {
	return &ProgramStatus{State: state, Message: message, Percent: -1}
}

// KeyboardEnhancements specifies Kitty keyboard protocol flags requested via [WindowProps.Keyboard].
type KeyboardEnhancements struct {
	Set                        bool // Whether these flags override inherited keyboard settings.
	ReportEventTypes           bool // Report key repeat and release events.
	ReportAlternateKeys        bool // Report shifted and base-layout alternate keys.
	ReportAllKeysAsEscapeCodes bool // Encode all keys using Kitty escape sequences.
	ReportAssociatedText       bool // Include UTF-8 text associated with key events.
}

// WindowProps declaratively configures host terminal state from anywhere in the tree via [Window].
// When a [Window] unmounts, the terminal automatically reverts to enclosing Window settings or root defaults.
type WindowProps struct {
	Title                 string               // Terminal window or tab title.
	HasTitle              bool                 // Apply Title even when empty to clear an inherited title.
	Screen                ScreenMode           // Alternate screen or inline buffer selection.
	Mouse                 MouseMode            // Terminal pointer tracking mode.
	DisableBracketedPaste bool                 // Disable DEC mode 2004 bracketed paste while mounted.
	TerminalFG            Color                // Foreground color override (OSC 10).
	TerminalBG            Color                // Background color override (OSC 11).
	Progress              *ProgressBar         // Native terminal progress bar state (OSC 9;4).
	Status                *ProgramStatus       // Terminal program status report (OSC 7501).
	Resume                *ProgramResume       // Terminal session resume metadata (OSC 7577).
	Keyboard              KeyboardEnhancements // Kitty keyboard protocol flags.
}

// Element is an immutable virtual DOM descriptor of a component, boundary, or host node.
type Element struct {
	tag      workTag
	key      string
	typeID   any
	name     string
	props    any
	render   func(ctx any, props any) Node
	compare  func(prev, next any) bool
	children []Node
}

// Key returns a shallow copy of e with its reconciliation key set to key, preserving VNode immutability.
func (e *Element) Key(key string) *Element {
	if e == nil {
		return nil
	}
	if e.key == key {
		return e
	}
	cp := *e
	cp.key = key
	return &cp
}

// Context propagates typed values down the component tree (including across [Portal] boundaries)
// without threading props through intermediate components.
type Context[T any] struct {
	id           uint64
	defaultValue T
}

// NewContext creates a [Context] with defaultValue returned when no Provider is mounted above a consumer.
func NewContext[T any](defaultValue T) Context[T] {
	return Context[T]{id: nextID.Add(1), defaultValue: defaultValue}
}

// DefaultValue returns the fallback value when no Provider is mounted above a consumer.
func (k Context[T]) DefaultValue() T { return k.defaultValue }

// Provider renders a Context provider supplying value to all descendant consumers.
func (k Context[T]) Provider(value T, children ...Node) *Element {
	return &Element{
		tag:      tagContextProvider,
		typeID:   k.id,
		name:     "Context.Provider",
		props:    contextProviderProps{ContextID: k.id, Value: value},
		children: normalizeChildren(children),
	}
}

// PortalProps configures a [PortalWith] overlay layer.
type PortalProps struct {
	ZIndex    int  // Stacking order above the root layer; defaults to 100 when zero.
	FocusTrap bool // Confine keyboard Tab focus traversal inside the portal.
}

// ErrorBoundaryFallback renders recovery UI when an [ErrorBoundary] catches a panic in render or effects.
type ErrorBoundaryFallback func(err error, stack string, reset func()) Node

// RevealOrder specifies how a [SuspenseList] coordinates revealing direct [Suspense] boundaries.
type RevealOrder uint8

// RevealOrder constants configure [SuspenseList].
const (
	RevealTogether RevealOrder = iota
	RevealForwards
	RevealBackwards
)

// Resource is an asynchronous value read with [Use] inside [Suspense].
type Resource[T any] struct {
	mu          sync.Mutex
	done        bool
	data        T
	err         error
	listeners   []resourceListener
	listenerIdx map[any]int
}

// NewResource runs load in a background goroutine and returns a Suspense-ready [*Resource].
func NewResource[T any](ctx context.Context, load func(context.Context) (T, error)) *Resource[T] {
	r := &Resource[T]{}
	if ctx == nil {
		ctx = context.Background()
	}
	if load == nil {
		var zero T
		r.resolve(zero, errNilResourceLoader)
		return r
	}
	go func() {
		r.resolve(runResourceLoader(ctx, load))
	}()
	return r
}

// Read polls the resource without suspending, returning (data, ready, err).
func (r *Resource[T]) Read() (T, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.data, r.done, r.err
}

// Readable is any value that [Use] can read during render: a [Context] or a [*Resource].
type Readable[T any] interface {
	readIn(c *Ctx) T
}

// Component defines a typed functional component taking props P and optional children:
//
//	var Greeting = matrix.Component(func(c *matrix.Ctx, name string) matrix.Node {
//		return matrix.Text("Hello, " + name)
//	})
func Component[P any](fn func(c *Ctx, props P) Node) func(props P, children ...Node) *Element {
	mk := makeComponent(tagFunction, funcNameFromPC(funcPointer(fn)), fn, nil)
	return func(props P, children ...Node) *Element { return mk(props, children) }
}

// View defines a props-free functional component taking optional children:
//
//	var App = matrix.View(func(c *matrix.Ctx) matrix.Node {
//		count, _ := matrix.UseState(c, 0)
//		return matrix.Textf("Count: %d", count)
//	})
func View(fn func(c *Ctx) Node) func(children ...Node) *Element {
	mk := makeComponent(tagFunction, funcNameFromPC(funcPointer(fn)), func(c *Ctx, _ struct{}) Node { return fn(c) }, nil)
	return func(children ...Node) *Element { return mk(struct{}{}, children) }
}

// Memo wraps a typed functional component in React.memo, skipping re-renders while props and children remain equal.
func Memo[P any](fn func(c *Ctx, props P) Node, compare ...func(prev, next P) bool) func(props P, children ...Node) *Element {
	var cmp func(prev, next any) bool
	if len(compare) > 0 && compare[0] != nil {
		eq := compare[0]
		cmp = func(prev, next any) bool {
			return eq(stateAs[P](prev), stateAs[P](next))
		}
	} else if plainKindOf(reflect.TypeFor[P]()) == plainExact {
		cmp = exactEqualProps
	}
	mk := makeComponent(tagMemo, "Memo("+funcNameFromPC(funcPointer(fn))+")", fn, cmp)
	return func(props P, children ...Node) *Element { return mk(props, children) }
}

// Box lays out children with CSS Flexbox (vertical column by default) and optional Neo morphonic relief.
func Box(props Props, children ...Node) *Element {
	return hostBox("Box", props, normalizeChildren(children))
}

// Row is a horizontal Flexbox [Box] ([FlexRow]).
func Row(props Props, children ...Node) *Element {
	props.Style.FlexDirection = FlexRow
	return hostBox("Row", props, normalizeChildren(children))
}

// Col is a vertical Flexbox [Box] ([FlexColumn]).
func Col(props Props, children ...Node) *Element {
	props.Style.FlexDirection = FlexColumn
	return hostBox("Col", props, normalizeChildren(children))
}

// Grid is a 2D CSS Grid container [Box] ([DisplayGrid]).
func Grid(props Props, children ...Node) *Element {
	props.Style.Display = DisplayGrid
	return hostBox("Grid", props, normalizeChildren(children))
}

// Spacer expands ([Style.FlexGrow] = 1) to fill remaining main-axis space inside a [Row] or [Col].
func Spacer() *Element {
	return Box(Props{Style: Style{FlexGrow: 1}})
}

// Text renders styled plain text.
func Text(content string, st ...Style) *Element {
	var p Props
	if len(st) > 0 {
		p.Style = st[0]
	}
	return &Element{
		tag:    tagHostText,
		typeID: "text",
		name:   "Text",
		props:  hostTextPayload{props: p, text: content},
	}
}

// Textf renders [fmt.Sprintf]-formatted plain text.
func Textf(format string, args ...any) *Element {
	return Text(fmt.Sprintf(format, args...))
}

// RichText renders inline multi-style [Span] segments with unified word wrapping, alignment,
// truncation, hyperlinks, and full host [Props] (events, refs, IDs).
func RichText(props Props, spans ...Span) *Element {
	cp := make([]Span, len(spans))
	copy(cp, spans)
	var sb strings.Builder
	for _, sp := range cp {
		sb.WriteString(sp.Text)
	}
	return &Element{
		tag:    tagHostText,
		key:    props.Key,
		typeID: "text",
		name:   "RichText",
		props:  hostTextPayload{props: props, text: sb.String(), spans: cp},
	}
}

// Pixels renders a declarative RGBA [Framebuffer] whose contents are a pure function of data D.
// During VDOM reconciliation, Matrix diffs prev vs next data automatically (re-rasterizing only
// when data or layout dimensions change) and negotiates Kitty -> Sixel -> Unicode HalfBlock under [GraphicsAuto].
func Pixels[D any](data D, props Props, draw func(fb *Framebuffer, data D)) *Element {
	return PixelsMode(GraphicsAuto, data, props, draw)
}

// PixelsMode is [Pixels] with an explicit [GraphicsMode] ([GraphicsAuto], [GraphicsKitty],
// [GraphicsSixel], [GraphicsHalfBlock], [GraphicsQuadrant], [GraphicsSextant], [GraphicsBraille], [GraphicsASCII]).
func PixelsMode[D any](mode GraphicsMode, data D, props Props, draw func(fb *Framebuffer, data D)) *Element {
	var wrapped func(fb *Framebuffer, d any)
	if draw != nil {
		wrapped = func(fb *Framebuffer, d any) {
			typed, _ := d.(D)
			draw(fb, typed)
		}
	}
	return &Element{
		tag:    tagHostPixels,
		key:    props.Key,
		typeID: "pixels",
		name:   "Pixels",
		props: hostPixelsPayload{
			props: props,
			mode:  mode,
			data:  data,
			draw:  wrapped,
		},
	}
}

// Image renders a pre-populated [*Framebuffer] declaratively using mode (defaulting to [GraphicsAuto]).
func Image(fb *Framebuffer, mode GraphicsMode, props ...Props) *Element {
	var p Props
	if len(props) > 0 {
		p = props[0]
	}
	var hash uint64
	var w, h int
	if fb != nil {
		hash = fb.ContentHash()
		w, h = fb.Width, fb.Height
	}
	type imgKey struct {
		ptr  *Framebuffer
		hash uint64
		w, h int
	}
	el := PixelsMode(mode, imgKey{ptr: fb, hash: hash, w: w, h: h}, p, func(dst *Framebuffer, _ imgKey) {
		if fb != nil && dst != nil {
			dst.BlitScaled(fb)
		}
	})
	if pay, ok := el.props.(hostPixelsPayload); ok {
		pay.static = true
		el.props = pay
	}
	return el
}

// Fragment groups children without adding a host layout box.
func Fragment(children ...Node) *Element {
	return &Element{
		tag:      tagFragment,
		typeID:   "fragment",
		name:     "Fragment",
		children: normalizeChildren(children),
	}
}

// Portal renders children into a top-level viewport overlay layer ordered by zIndex.
func Portal(zIndex int, children ...Node) *Element {
	return PortalWith(PortalProps{ZIndex: zIndex}, children...)
}

// PortalWith renders a [Portal] configured with [PortalProps] (including modal [PortalProps.FocusTrap]).
func PortalWith(props PortalProps, children ...Node) *Element {
	if props.ZIndex == 0 {
		props.ZIndex = 100
	}
	return &Element{
		tag:      tagPortal,
		typeID:   "portal",
		name:     "Portal",
		props:    props,
		children: normalizeChildren(children),
	}
}

// Window hoists declarative host terminal settings ([WindowProps]: window title, alt-screen/inline
// mode, mouse mode, OSC 9;4 progress bar, OSC 7501 program status, OSC 10/11 colors, Kitty keyboard)
// while mounted, automatically restoring previous settings on unmount.
func Window(props WindowProps, children ...Node) *Element {
	return &Element{
		tag:      tagWindow,
		typeID:   "window",
		name:     "Window",
		props:    props,
		children: normalizeChildren(children),
	}
}

// ErrorBoundary catches panics during render or effects in its subtree and renders fallback.
func ErrorBoundary(fallback ErrorBoundaryFallback, children ...Node) *Element {
	return ErrorBoundaryWith(fallback, nil, children...)
}

// ErrorBoundaryWith is [ErrorBoundary] with an optional onError observer callback.
func ErrorBoundaryWith(fallback ErrorBoundaryFallback, onError func(err error, stack string), children ...Node) *Element {
	return &Element{
		tag:      tagErrorBoundary,
		typeID:   "error-boundary",
		name:     "ErrorBoundary",
		props:    errorBoundaryProps{Fallback: fallback, OnError: onError},
		children: normalizeChildren(children),
	}
}

// Suspense renders fallback while any descendant suspends reading a pending [Resource].
func Suspense(fallback Node, children ...Node) *Element {
	return &Element{
		tag:      tagSuspense,
		typeID:   "suspense",
		name:     "Suspense",
		props:    suspenseProps{Fallback: fallback},
		children: normalizeChildren(children),
	}
}

// SuspenseList coordinates the reveal order of direct [Suspense] boundaries below it.
func SuspenseList(order RevealOrder, children ...Node) *Element {
	return &Element{
		tag:      tagSuspenseList,
		typeID:   "suspense-list",
		name:     "SuspenseList",
		props:    order,
		children: normalizeChildren(children),
	}
}

// Activity shows children when visible is true or parks them offscreen when false while
// preserving component state and hook values (suspending layout and passive effects while hidden).
func Activity(visible bool, children ...Node) *Element {
	return &Element{
		tag:      tagOffscreen,
		typeID:   "activity",
		name:     "Activity",
		props:    activityProps{Visible: visible},
		children: normalizeChildren(children),
	}
}

// StrictMode double-invokes pure render functions and double-mounts effects in its subtree
// to surface impure side effects during development.
func StrictMode(children ...Node) *Element {
	return &Element{
		tag:      tagStrictMode,
		typeID:   "strict-mode",
		name:     "StrictMode",
		children: normalizeChildren(children),
	}
}

// Use reads a [Context] (returning the nearest Provider's value) or a [*Resource] (suspending
// while pending and throwing any load error to the nearest [ErrorBoundary]).
// Unlike standard hooks, Use consumes no hook slot and may be called conditionally.
func Use[T any](c *Ctx, r Readable[T]) T {
	if r == nil {
		panic("matrix: Use called with nil Readable")
	}
	return r.readIn(c)
}

func (p *Props) eventHandlers() eventHandlers {
	return eventHandlers{
		OnClick:            p.OnClick,
		OnClickCapture:     p.OnClickCapture,
		OnMouseDown:        p.OnMouseDown,
		OnMouseDownCapture: p.OnMouseDownCapture,
		OnMouseUp:          p.OnMouseUp,
		OnMouseUpCapture:   p.OnMouseUpCapture,
		OnMouseMove:        p.OnMouseMove,
		OnMouseMoveCapture: p.OnMouseMoveCapture,
		OnMouseEnter:       p.OnMouseEnter,
		OnMouseLeave:       p.OnMouseLeave,
		OnWheel:            p.OnWheel,
		OnWheelCapture:     p.OnWheelCapture,
		OnKeyDown:          p.OnKeyDown,
		OnKeyDownCapture:   p.OnKeyDownCapture,
		OnKeyUp:            p.OnKeyUp,
		OnKeyUpCapture:     p.OnKeyUpCapture,
		OnFocus:            p.OnFocus,
		OnFocusCapture:     p.OnFocusCapture,
		OnBlur:             p.OnBlur,
		OnBlurCapture:      p.OnBlurCapture,
		OnPaste:            p.OnPaste,
		OnPasteCapture:     p.OnPasteCapture,
		OnScroll:           p.OnScroll,
	}
}

func (p *Props) hasHandlers() bool {
	return p.OnClick != nil || p.OnClickCapture != nil ||
		p.OnMouseDown != nil || p.OnMouseDownCapture != nil ||
		p.OnMouseUp != nil || p.OnMouseUpCapture != nil ||
		p.OnMouseMove != nil || p.OnMouseMoveCapture != nil ||
		p.OnMouseEnter != nil || p.OnMouseLeave != nil ||
		p.OnWheel != nil || p.OnWheelCapture != nil ||
		p.OnKeyDown != nil || p.OnKeyDownCapture != nil ||
		p.OnKeyUp != nil || p.OnKeyUpCapture != nil ||
		p.OnFocus != nil || p.OnFocusCapture != nil ||
		p.OnBlur != nil || p.OnBlurCapture != nil ||
		p.OnPaste != nil || p.OnPasteCapture != nil ||
		p.OnScroll != nil
}

type hostTextPayload struct {
	props Props
	text  string
	spans []Span
}

type hostPixelsPayload struct {
	props  Props
	mode   GraphicsMode
	data   any
	draw   func(fb *Framebuffer, data any)
	static bool
}

func (e *Element) isVNode() {}

var nextID atomic.Uint64

type contextProviderProps struct {
	ContextID uint64
	Value     any
}

func (k Context[T]) readIn(c *Ctx) T { return UseContext(c, k) }

type errorBoundaryProps struct {
	Fallback ErrorBoundaryFallback
	OnError  func(err error, stack string)
}

type suspenseProps struct {
	Fallback Node
}

type activityProps struct {
	Visible bool
}

var nextComponentID atomic.Uint64

func makeComponent[P any](tag workTag, name string, fn func(c *Ctx, props P) Node, compare func(prev, next any) bool) func(P, []Node) *Element {
	id := nextComponentID.Add(1)
	render := func(ctx any, p any) Node {
		pp, _ := p.(P)
		return fn(ctx.(*Ctx), pp)
	}
	return func(props P, children []Node) *Element {
		return &Element{
			tag:      tag,
			typeID:   id,
			name:     name,
			props:    props,
			render:   render,
			compare:  compare,
			children: normalizeChildren(children),
		}
	}
}

func genericComponent[P any](name string, props P, fn func(c *Ctx, props P) Node) *Element {
	return &Element{
		tag:    tagFunction,
		typeID: reflect.TypeFor[P](),
		name:   name,
		props:  props,
		render: func(ctx any, p any) Node {
			pp, _ := p.(P)
			return fn(ctx.(*Ctx), pp)
		},
	}
}

func exactEqualProps(prev, next any) bool { return prev == next }

// children is already normalized by the constructor.
// All layout containers share typeID "box" so switching between Box, Row, Col, Grid,
// VStack, and HStack preserves descendant component state instead of remounting.
func hostBox(name string, props Props, children []Node) *Element {
	return &Element{tag: tagHostBox, key: props.Key, typeID: "box", name: name, props: props, children: children}
}

type resourceListener struct {
	key  any
	wake func()
}

var errNilResourceLoader = errors.New("matrix: NewResource called with a nil loader")

func runResourceLoader[T any](ctx context.Context, load func(context.Context) (T, error)) (data T, err error) {
	defer func() {
		if rec := recover(); rec != nil {
			var zero T
			data = zero
			err = fmt.Errorf("matrix: Resource loader panicked: %w", recoveredError(rec))
		}
	}()
	return load(ctx)
}

func (r *Resource[T]) resolve(data T, err error) {
	r.mu.Lock()
	if r.done {
		r.mu.Unlock()
		return
	}
	r.data = data
	r.err = err
	r.done = true
	ls := r.listeners
	r.listeners = nil
	r.listenerIdx = nil
	r.mu.Unlock()
	for _, l := range ls {
		l.wake()
	}
}

func (r *Resource[T]) subscribe(key any, wake func()) {
	r.mu.Lock()
	if r.done {
		r.mu.Unlock()
		wake()
		return
	}
	if i, ok := r.listenerIdx[key]; ok {
		r.listeners[i].wake = wake
		r.mu.Unlock()
		return
	}
	if r.listenerIdx == nil {
		r.listenerIdx = make(map[any]int)
	}
	r.listenerIdx[key] = len(r.listeners)
	r.listeners = append(r.listeners, resourceListener{key: key, wake: wake})
	r.mu.Unlock()
}

func (r *Resource[T]) readIn(_ *Ctx) T {
	data, ready, err := r.Read()
	if !ready {
		panic(suspenseSignal{subscribe: r.subscribe})
	}
	if err != nil {
		panic(err)
	}
	return data
}

type suspenseSignal struct {
	subscribe func(key any, wake func())
}

type suspenseWaiter struct {
	rec   *reconciler
	kind  uint8
	fiber uint64
	lanes laneMask
}

const (
	waitTransition uint8 = iota
	waitBoundary
	waitComponent
)

var funcNameCache sync.Map

func funcNameFromPC(pc uintptr) string {
	if pc == 0 {
		return "Component"
	}
	if cached, ok := funcNameCache.Load(pc); ok {
		return cached.(string)
	}
	name := "Component"
	if f := runtime.FuncForPC(pc); f != nil {
		full := f.Name()
		if idx := strings.LastIndex(full, "/"); idx >= 0 {
			full = full[idx+1:]
		}
		name = full
	}
	funcNameCache.Store(pc, name)
	return name
}

func funcPointer(fn any) uintptr {
	v := reflect.ValueOf(fn)
	if !v.IsValid() || v.Kind() != reflect.Func {
		return 0
	}
	return v.Pointer()
}

// normalizeChildren copies non-nil children into an owned immutable slice.
func normalizeChildren(children []Node) []Node {
	if len(children) == 0 {
		return nil
	}
	count := 0
	for _, ch := range children {
		if !isNilNode(ch) {
			count++
		}
	}
	if count == 0 {
		return nil
	}
	out := make([]Node, 0, count)
	for _, ch := range children {
		if isNilNode(ch) {
			continue
		}
		out = append(out, ch)
	}
	return out
}

func isNilNode(n Node) bool {
	if n == nil {
		return true
	}
	el, ok := n.(*Element)
	return ok && el == nil
}
