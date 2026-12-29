package fiber

import (
	"path"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

// Owner identifies the component that created an element. It remains valid
// after the owning component unmounts.
type Owner struct {
	name   string
	pc     uintptr
	parent *Owner // Owner of the component that created this component.
}

// ErrorInfo records diagnostic stack traces for a component error.
type ErrorInfo struct {
	ComponentStack string // Failing component and its ancestors, from innermost to outermost.
	OwnerStack     string // Chain of owner components that created the failing component.
	Stack          string // Goroutine stack trace for a panic, or empty for a returned error.
}

// rendering tracks the active owner in a fast path that avoids reading the
// goroutine ID when only one root is rendering.
var rendering struct {
	roots atomic.Int32
	owner atomic.Pointer[Owner]
}

// CurrentOwner returns the [Owner] of the currently rendering component, or nil outside a render.
func CurrentOwner() *Owner {
	switch rendering.roots.Load() {
	case 0:
		return nil
	case 1:
		return rendering.owner.Load()
	}
	if s := currentScope(); s != nil && s.kind == scopeRender && s.owner != nil {
		return s.owner.self
	}
	return nil
}

// CaptureOwnerStack returns the owner stack for the component currently rendering
// or running an effect or event handler on this goroutine.
func CaptureOwnerStack() string {
	for s := currentScope(); s != nil; s = s.outer {
		if s.owner != nil {
			return s.owner.OwnerStack()
		}
	}
	return ""
}

func (o *Owner) stack() string {
	var b strings.Builder
	for ; o != nil; o = o.parent {
		writeFrame(&b, o.name, o.pc)
	}
	return b.String()
}

func writeFrame(b *strings.Builder, name string, pc uintptr) {
	if b.Len() > 0 {
		b.WriteByte('\n')
	}
	b.WriteString("in ")
	b.WriteString(name)
	if pc != 0 {
		b.WriteString(" (")
		b.WriteString(funcInfo(pc).position)
		b.WriteByte(')')
	}
}

// FuncPC returns the entry PC of fn, which must be a function value. All
// closures created from the same function literal share the same PC.
func FuncPC(fn any) uintptr {
	return reflect.ValueOf(fn).Pointer()
}

type function struct {
	name     string
	position string // Source file and line number.
}

var functions sync.Map // map[uintptr]function

func funcInfo(pc uintptr) function {
	if known, ok := functions.Load(pc); ok {
		return known.(function)
	}
	info := function{name: "Component", position: "unknown"}
	if f := runtime.FuncForPC(pc); f != nil {
		info.name = shortName(f.Name())
		file, line := f.FileLine(pc)
		info.position = file + ":" + strconv.Itoa(line)
	}
	functions.Store(pc, info)
	return info
}

// shortName strips package paths, generic type arguments, method-value suffixes,
// and anonymous closure suffixes from a runtime function name.
func shortName(full string) string {
	name := path.Base(strings.ReplaceAll(full, "[...]", ""))
	if _, after, ok := strings.Cut(name, "."); ok {
		name = after
	}
	name = strings.TrimSuffix(name, "-fm")
	for {
		i := strings.LastIndexByte(name, '.')
		last := name[i+1:]
		if strings.Trim(strings.TrimPrefix(last, "func"), "0123456789") != "" {
			break
		}
		if i < 0 {
			name = ""
			break
		}
		name = name[:i]
	}
	if name == "" || name == "init" || name == "glob." {
		// Anonymous function literal in a package-level var; rely on file:line for identification.
		return "Component"
	}
	return name
}
