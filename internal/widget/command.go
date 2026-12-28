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

// Command is component.Command.
type Command struct {
	Item
	Keys   []string
	Global bool
	Run    func()
}

// Runs reports whether there is anything to run.
func (k *Command) Runs() bool { return !k.Disabled && k.Run != nil }

// Matches reports whether ev is one of the keys of k.
func (k *Command) Matches(ev *event.KeyEvent) bool { return slices.ContainsFunc(k.Keys, ev.Matches) }

// CommandOf returns the component.Command at k, which is a C, by the function of. It is nil if k is.
func CommandOf[C any](k *C, of func(k C) Command) *Command {
	if k == nil {
		return nil
	}
	command := of(*k)
	return &command
}

// registry is the commands of a root.
type registry struct {
	all  *state.Store[[]registered] // By place.
	last int
}

// registered is the commands of one component.
type registered struct {
	place    int // Components that render first come first, which is their order in the tree when they mount together.
	commands []Command
}

// registries has the registry of every root for as long as that is in use.
var registries sync.Map // Has a *registry for a weak.Pointer[runtime.Root].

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

// UseCommands is component.UseCommands.
func UseCommands(c *state.Ctx, commands []Command) {
	r := registryOf(runtime.Of(c))
	place := state.UseMemo(c, func() int { r.last++; return r.last }, state.OnMount)
	latest := state.UseMemo(c, func() *[]Command { return new([]Command) }, state.OnMount)

	// A function is another one in every render. Those who list the commands get one that stays the same, or every
	// render of this component would render them as well.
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

// Commands is all commands of the components that are mounted, in the order of the tree.
var Commands = usable.Func(func(r *fiber.Render) (all []Command) {
	c := r.Ctx().(*state.Ctx)
	for _, o := range state.Use(c, registryOf(r.Root().Owner().(*runtime.Root)).all) {
		all = append(all, o.commands...)
	}
	return all
})

// CommandsAs returns [Commands] as the source for component.Commands. The function of makes a component.Command.
func CommandsAs[C any](of func(k Command) C) state.Usable[[]C] {
	return state.Select(Commands, func(all []Command) []C { return All(all, of) })
}
