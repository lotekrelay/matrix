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

// Owner is a component as the maker of elements. It stays valid when the component is gone.
type Owner struct {
	name   string
	pc     uintptr
	parent *Owner // Component that made this one.
}

// ErrorInfo tells where in the tree an error comes from.
type ErrorInfo struct {
	ComponentStack string // The component that failed and those around it, from the innermost out.
	OwnerStack     string // Components that created it.
	Stack          string // Stack of the goroutine that has panicked, or "" for an error that was returned.
}

// rendering tells what component is rendering, without having to ask which goroutine that is on. Only when several
// roots render at the same time does that have to be found out.
var rendering struct {
	roots atomic.Int32
	owner atomic.Pointer[Owner]
}

// CurrentOwner returns the component that is rendering, or nil. Every element is made with it.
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

// CaptureOwnerStack returns the components that made the one that is rendering, or whose effect or event handler runs,
// on this goroutine.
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

// FuncPC returns the code pointer of fn, which must be a function. All closures of a function literal share it.
func FuncPC(fn any) uintptr {
	return reflect.ValueOf(fn).Pointer()
}

type function struct {
	name     string
	position string // The file and line that define it.
}

var functions sync.Map // Has a function for every PC that was asked for.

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

// shortName returns the name of a function as its author knows it: without the package, type arguments, and the numbers
// of function literals in it.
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
		// A function literal in a package variable. Its position has to tell.
		return "Component"
	}
	return name
}
