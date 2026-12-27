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

// Node is any virtual DOM node returned by a component: an [*Element] or nil.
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
	FocusTrap bool // Whether focus stays inside this subtree: Tab wraps in it, and nothing behind it can take the focus.

	Scroll        *ScrollOffset // Parent-controlled scroll offset; nil uses internal scroll state.
	DefaultScroll ScrollOffset  // Initial scroll offset applied once on mount when Scroll is nil.

	// Cursor positions and styles the hardware terminal cursor inside this element.
	Cursor Cursor

	// OnLayout receives the element's committed border-box [Rect] after every layout pass that lays
	// the element out again and after every commit that re-renders it, whether or not the Rect
	// changed. Compare it with the last one before setting state that is not comparable.
	OnLayout func(Rect)
	// OnScroll is invoked when user input requests a scroll offset change.
	OnScroll func(ScrollOffset)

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

	columnStep int // Cells that the wheel scrolls the element sideways, 0 for the default.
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

// PasteMode controls whether the terminal brackets pasted text (DEC mode 2004), which delivers a
// paste as one [PasteEvent] instead of as typed keys.
type PasteMode uint8

// PasteMode constants configure bracketed paste via [WindowProps.Paste].
const (
	PasteModeInherit PasteMode = iota
	PasteModeBracketed
	PasteModePlain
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
	Value int              // Completion percentage; values outside [0, 100] are clamped.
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
	Percent OptInt           // Optional completion in 0..100, such as [Int](40); unset reports none.
}

// KeyboardEnhancements specifies Kitty keyboard protocol flags requested via [WindowProps.Keyboard].
type KeyboardEnhancements struct {
	Set                        bool // Whether these flags override inherited keyboard settings.
	ReportEventTypes           bool // Report key repeat and release events.
	ReportAlternateKeys        bool // Report shifted and base-layout alternate keys.
	ReportAllKeysAsEscapeCodes bool // Encode all keys using Kitty escape sequences, along with their alternates and text.
	ReportAssociatedText       bool // Include UTF-8 text associated with key events.
}

// WindowProps declaratively configures host terminal state from anywhere in the tree via [Window].
// When a [Window] unmounts, the terminal automatically reverts to enclosing Window settings or root defaults.
type WindowProps struct {
	Title      string               // Terminal window or tab title.
	HasTitle   bool                 // Apply Title even when empty to clear an inherited title.
	Screen     ScreenMode           // Alternate screen or inline buffer selection.
	Mouse      MouseMode            // Terminal pointer tracking mode.
	Paste      PasteMode            // Bracketed paste (DEC mode 2004).
	TerminalFG Color                // Foreground color override (OSC 10).
	TerminalBG Color                // Background color override (OSC 11).
	Progress   *ProgressBar         // Native terminal progress bar state (OSC 9;4).
	Status     *ProgramStatus       // Terminal program status report (OSC 7501).
	Resume     *ProgramResume       // Terminal session resume metadata (OSC 7577).
	Keyboard   KeyboardEnhancements // Kitty keyboard protocol flags.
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
// without threading props through intermediate components. Create one with [NewContext].
type Context[T any] struct {
	*contextKey[T] // A lone pointer, so passing a Context to [Use] allocates nothing.
}

type contextKey[T any] struct {
	id           uint64
	defaultValue T
	complete     func(T) T // Fills in what a provided value leaves out, if set.
}

// NewContext creates a [Context] with defaultValue returned when no Provider is mounted above a consumer.
func NewContext[T any](defaultValue T) Context[T] {
	return Context[T]{&contextKey[T]{id: nextID.Add(1), defaultValue: defaultValue}}
}

// DefaultValue returns the fallback value when no Provider is mounted above a consumer.
func (k Context[T]) DefaultValue() T { return k.defaultValue }

// Provider renders a Context provider supplying value to all descendant consumers.
func (k Context[T]) Provider(value T, children ...Node) *Element {
	if k.complete != nil {
		value = k.complete(value)
	}
	return &Element{
		tag:      tagContextProvider,
		typeID:   k.id,
		name:     "Context.Provider",
		props:    contextProviderProps{ContextID: k.id, Value: value},
		children: normalizeChildren(children),
	}
}

// PortalProps configures a [Portal] overlay layer.
type PortalProps struct {
	ZIndex    int  // Stacking order above the root layer; defaults to 100 when zero.
	FocusTrap bool // Whether focus stays inside the portal: Tab wraps in it, and nothing behind it can take the focus.

	inert bool // Neither the pointer nor the focus finds anything in the portal.
}

// ErrorBoundaryProps configures an [ErrorBoundary].
type ErrorBoundaryProps struct {
	Fallback func(err error, stack string, reset func()) Node // Renders recovery UI for a caught panic; reset mounts the children afresh.
	OnError  func(err error, stack string)                    // Observes each caught panic once, for logging; never called for a render that was discarded.
}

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
	mu        sync.Mutex
	done      bool
	data      T
	err       error
	listeners map[any]func() // One wake per waiting boundary, keyed by the waiter.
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
	mk := makeComponent(tagFunction, nextComponentID.Add(1), funcNameFromPC(funcPointer(fn)), fn, nil)
	return func(props P, children ...Node) *Element { return mk(props, children) }
}

// View defines a props-free functional component taking optional children:
//
//	var App = matrix.View(func(c *matrix.Ctx) matrix.Node {
//		count, _ := matrix.UseState(c, 0)
//		return matrix.Text(fmt.Sprintf("Count: %d", count))
//	})
func View(fn func(c *Ctx) Node) func(children ...Node) *Element {
	mk := makeComponent(tagFunction, nextComponentID.Add(1), funcNameFromPC(funcPointer(fn)), func(c *Ctx, _ struct{}) Node { return fn(c) }, nil)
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
	mk := makeComponent(tagMemo, nextComponentID.Add(1), "Memo("+funcNameFromPC(funcPointer(fn))+")", fn, cmp)
	return func(props P, children ...Node) *Element { return mk(props, children) }
}

// Box lays out children with CSS Flexbox (vertical column by default) and optional Neo morphonic relief.
func Box(props Props, children ...Node) *Element {
	return hostBox("Box", &props, children)
}

// Row is a horizontal Flexbox [Box] ([FlexRow]).
func Row(props Props, children ...Node) *Element {
	props.Style.FlexDirection = FlexRow
	return hostBox("Row", &props, children)
}

// Col is a vertical Flexbox [Box] ([FlexColumn]).
func Col(props Props, children ...Node) *Element {
	props.Style.FlexDirection = FlexColumn
	return hostBox("Col", &props, children)
}

// Grid is a 2D CSS Grid container [Box] ([DisplayGrid]).
func Grid(props Props, children ...Node) *Element {
	props.Style.Display = DisplayGrid
	return hostBox("Grid", &props, children)
}

// Spacer expands ([Style.FlexGrow] = 1) to fill remaining main-axis space inside a [Row] or [Col].
func Spacer() *Element {
	return Box(Props{Style: Style{FlexGrow: 1}})
}

// Text renders styled plain text. It never interprets escape sequences: they are removed, as when measuring
// with [StringWidth]. To show ANSI-styled text, pass the spans of [ParseANSI] to [RichText].
func Text(content string, st ...Style) *Element {
	p := &hostTextPayload{text: content}
	if len(st) > 0 {
		p.props.Style = st[0]
	}
	return &Element{
		tag:    tagHostText,
		typeID: "text",
		name:   "Text",
		props:  p,
	}
}

// RichText renders inline multi-style [Span] segments with unified word wrapping, alignment,
// truncation, hyperlinks, and full host [Props] (events, refs, IDs). Like [Text] it removes escape
// sequences.
func RichText(props Props, spans ...Span) *Element {
	cp := make([]Span, len(spans))
	copy(cp, spans)
	for i := range cp {
		cp[i].Text = StripANSI(cp[i].Text)
	}
	return &Element{
		tag:    tagHostText,
		key:    props.Key,
		typeID: "text",
		name:   "RichText",
		props:  &hostTextPayload{props: props, text: joinSpanText(cp), spans: cp},
	}
}

// Pixels renders a declarative RGBA [Framebuffer] whose contents are a pure function of data D.
// During VDOM reconciliation, Matrix diffs prev vs next data automatically (re-rasterizing only
// when data or layout dimensions change). mode picks the output: [GraphicsAuto] negotiates
// Kitty -> Sixel -> Unicode HalfBlock, and [GraphicsKitty], [GraphicsSixel], [GraphicsHalfBlock],
// [GraphicsQuadrant], [GraphicsSextant], [GraphicsBraille] and [GraphicsASCII] force one.
func Pixels[D any](mode GraphicsMode, data D, props Props, draw func(fb *Framebuffer, data D)) *Element {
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
		props: &hostPixelsPayload{
			props: props,
			mode:  mode,
			data:  data,
			draw:  wrapped,
		},
	}
}

// stretchedImage draws fb scaled to the whole box of the element. [Image] sizes that box.
func stretchedImage(fb *Framebuffer, mode GraphicsMode, p Props) *Element {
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
	el := Pixels(mode, imgKey{ptr: fb, hash: hash, w: w, h: h}, p, func(dst *Framebuffer, _ imgKey) {
		if fb != nil && dst != nil {
			dst.BlitScaled(fb)
		}
	})
	el.props.(*hostPixelsPayload).static = true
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

// Portal renders children into a top-level viewport overlay layer ordered by
// [PortalProps.ZIndex], optionally trapping focus inside it ([PortalProps.FocusTrap]).
func Portal(props PortalProps, children ...Node) *Element {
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

// ErrorBoundary catches panics in its subtree during render, effects and their cleanups, refs, timer
// hooks and async actions, and renders [ErrorBoundaryProps.Fallback] in its place. Further panics from
// the failed subtree stay with the boundary; a panic in the fallback goes to the next boundary up.
func ErrorBoundary(props ErrorBoundaryProps, children ...Node) *Element {
	return &Element{
		tag:      tagErrorBoundary,
		typeID:   "error-boundary",
		name:     "ErrorBoundary",
		props:    props,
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

// Use reads a [Context] or a [*Resource]. A context gives the nearest [Context.Provider] value, or
// [Context.DefaultValue], and renders the component again when the provider changes, even through a
// [Memo] bailout. A resource suspends while pending and throws any load error to the nearest
// [ErrorBoundary].
// Unlike standard hooks, Use consumes no hook slot and may be called conditionally.
func Use[T any](c *Ctx, r Readable[T]) T {
	if r == nil {
		panic("matrix: Use called with nil Readable")
	}
	return r.readIn(c)
}

type hostTextPayload struct {
	props Props
	text  string // With the escape sequences given to [Text]; the [HostNode] has it without.
	spans []Span
	// levels are the embedding levels of the clusters of a text that is one line of a bidirectional
	// paragraph; see [textLine.element].
	levels []uint8
	// goesOn has the text go on with the paragraph of the text above it, after lead.
	goesOn bool
	lead   string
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

func (k Context[T]) readIn(c *Ctx) T {
	subscribeContext(c, k.id)
	// A provided value is always a T, or nil when T is an interface and nil was provided.
	if val, ok := c.reconciler.readContext(k.id); ok {
		return stateAs[T](val)
	}
	return k.defaultValue
}

type suspenseProps struct {
	Fallback Node
}

type activityProps struct {
	Visible bool
}

var nextComponentID atomic.Uint64

func makeComponent[P any](tag workTag, typeID any, name string, fn func(c *Ctx, props P) Node, compare func(prev, next any) bool) func(P, []Node) *Element {
	render := func(ctx any, p any) Node {
		pp, _ := p.(P)
		return fn(ctx.(*Ctx), pp)
	}
	return func(props P, children []Node) *Element {
		return &Element{
			tag:      tag,
			typeID:   typeID,
			name:     name,
			props:    props,
			render:   render,
			compare:  compare,
			children: normalizeChildren(children),
		}
	}
}

// Generic renders a functional component whose identity is its props type P. Use it for a
// component with type parameters, which cannot be declared once as a package variable the way
// [Component] is: a generic constructor calls Generic on every render, and the component keeps
// its hooks and state because P stays the same.
//
//	func Picker[T comparable](props PickerProps[T]) *matrix.Element {
//		return matrix.Generic(props, func(c *matrix.Ctx, p PickerProps[T]) matrix.Node {
//			chosen, setChosen := matrix.UseState(c, p.Default)
//			...
//		})
//	}
//
// Two components that share one props type are the same component to the reconciler, so give
// each generic component a props type of its own.
func Generic[P any](props P, fn func(c *Ctx, props P) Node, children ...Node) *Element {
	return genericComponent(reflect.TypeFor[P]().String(), props, fn, children...)
}

func genericComponent[P any](name string, props P, fn func(c *Ctx, props P) Node, children ...Node) *Element {
	return makeComponent(tagFunction, reflect.TypeFor[P](), name, fn, nil)(props, children)
}

func exactEqualProps(prev, next any) bool { return prev == next }

// All layout containers share typeID "box" so switching between Box, Row, Col and Grid
// preserves descendant component state instead of remounting.
func hostBox(name string, props *Props, children []Node) *Element {
	return &Element{tag: tagHostBox, key: props.Key, typeID: "box", name: name, props: props, children: normalizeChildren(children)}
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
	r.mu.Unlock()
	for _, wake := range ls {
		wake()
	}
}

func (r *Resource[T]) subscribe(key any, wake func()) {
	r.mu.Lock()
	if r.done {
		r.mu.Unlock()
		wake()
		return
	}
	if r.listeners == nil {
		r.listeners = make(map[any]func())
	}
	r.listeners[key] = wake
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
	fiber uint64 // The boundary or component to retry; 0 when whole lanes wait.
	lanes laneMask
}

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
