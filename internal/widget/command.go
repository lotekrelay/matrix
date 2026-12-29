package widget

import (
	goruntime "runtime"
	"slices"
	"sync"
	"weak"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/fiber"
	"github.com/lotekrelay/matrix/internal/runtime"
	"github.com/lotekrelay/matrix/internal/usable"
	"github.com/lotekrelay/matrix/state"
)

// Command mirrors component.Command.
type Command struct {
	Item
	Keys   []string
	Global bool
	Run    func()
}

// Runs reports whether k is enabled and has a Run callback.
func (k *Command) Runs() bool { return !k.Disabled && k.Run != nil }

// Matches reports whether ev matches any shortcut in k.Keys.
func (k *Command) Matches(ev *event.KeyEvent) bool { return slices.ContainsFunc(k.Keys, ev.Matches) }

// CommandOf converts a non-nil pointer k to a *[Command] using of, returning nil if k is nil.
func CommandOf[C any](k *C, of func(k C) Command) *Command {
	if k == nil {
		return nil
	}
	command := of(*k)
	return &command
}

// registry tracks all commands registered under a single [runtime.Root].
type registry struct {
	all  *state.Store[[]registered] // Sorted by place.
	last int
}

// registered holds the commands registered by a single component instance.
type registered struct {
	place    int // Registration order; matches tree order for components mounted together.
	commands []Command
}

// registries maps weak.Pointer[runtime.Root] to *registry until the root is collected.
var registries sync.Map

func registryOf(root *runtime.Root) *registry {
	key := weak.Make(root)
	if known, ok := registries.Load(key); ok {
		return known.(*registry)
	}
	known, loaded := registries.LoadOrStore(key, &registry{all: state.NewStore[[]registered](nil)})
	if !loaded {
		goruntime.AddCleanup(root, func(key weak.Pointer[runtime.Root]) { registries.Delete(key) }, key)
	}
	return known.(*registry)
}

func (r *registry) remove(place int) {
	r.all.Update(func(all []registered) []registered {
		return slices.DeleteFunc(slices.Clone(all), func(o registered) bool { return o.place == place })
	})
}

func (r *registry) set(place int, commands []Command) {
	r.all.Update(func(all []registered) []registered {
		at, found := slices.BinarySearchFunc(all, place, func(o registered, place int) int { return o.place - place })
		all = slices.Clone(all)
		if found {
			all[at].commands = commands
			return all
		}
		return slices.Insert(all, at, registered{place, commands})
	})
}

// UseCommands implements component.UseCommands.
func UseCommands(c *state.Ctx, commands []Command) {
	r := registryOf(runtime.Of(c))
	place := state.UseMemo(c, func() int { r.last++; return r.last }, state.OnMount)
	latest := state.UseMemo(c, func() *[]Command { return new([]Command) }, state.OnMount)

	// Wrap each Run callback in a stable closure forwarding to latest so subscribers
	// listing commands do not re-render when the caller passes fresh closures.
	shown := make([]Command, len(commands))
	runs := make([]bool, len(commands))
	for i, k := range commands {
		runs[i], k.Run = k.Run != nil, nil
		shown[i] = k
	}
	published := state.UseMemo(c, func() []Command {
		for i := range shown {
			if runs[i] {
				shown[i].Run = func() {
					if now := *latest; i < len(now) && now[i].Runs() {
						now[i].Run()
					}
				}
			}
		}
		return shown
	}, state.On(slices.Clone(shown), runs))

	state.UseLayoutEffect(c, func() state.Cleanup {
		*latest = commands
		return nil
	}, state.OnCommit)
	state.UseLayoutEffect(c, func() state.Cleanup {
		r.set(place, published)
		return func() { r.remove(place) }
	}, state.On(published))

	run := func(global bool) func(ev *event.KeyEvent) {
		return func(ev *event.KeyEvent) {
			if ev.DefaultPrevented() {
				return
			}
			for i := range commands {
				if k := &commands[i]; k.Global == global && k.Runs() && k.Matches(ev) {
					Take(ev)
					k.Run()
					return
				}
			}
		}
	}
	app.UseEvents(c, event.Listeners{
		Handlers: event.Handlers{OnKeyDown: run(false)}, Capture: event.Handlers{OnKeyDown: run(true)},
	})
}

// Commands provides all commands registered by mounted components in tree order.
var Commands = usable.Func(func(r *fiber.Render) (all []Command) {
	c := r.Ctx().(*state.Ctx)
	for _, o := range state.Use(c, registryOf(r.Root().Owner().(*runtime.Root)).all) {
		all = append(all, o.commands...)
	}
	return all
})

// CommandsAs adapts [Commands] to a [state.Usable] slice of component.Command using of.
func CommandsAs[C any](of func(k Command) C) state.Usable[[]C] {
	return state.Select(Commands, func(all []Command) []C { return All(all, of) })
}
