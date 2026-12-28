package state

import "github.com/lotekrelay/matrix/internal/fiber"

// Ctx is one render of one component. Hooks take it first. It must not be used once the component has returned.
type Ctx struct {
	r *fiber.Render
}

func init() { fiber.NewCtx = func(r *fiber.Render) any { return &Ctx{r} } }

// Cleanup undoes what an effect, a subscription or a ref has set up. It may be nil.
type Cleanup = func()

// CaptureOwnerStack returns the components that created the one that is rendering, or the one that the effect or event
// handler belongs to, from the innermost out. It is empty anywhere else.
func CaptureOwnerStack() string {
	return fiber.CaptureOwnerStack()
}

// Deps decides when an effect runs again, and when something that is remembered is computed again.
type Deps struct {
	mounted bool // They have an end: values, or none at all.
	values  []any
}

// Deps without values.
var (
	OnCommit Deps                  // After every commit. It is the zero Deps.
	OnMount  = Deps{mounted: true} // Once, when the component mounts.
)

// On returns Deps for whenever one of values has changed. Values are compared by their content, except for pointers,
// channels and functions, which are compared by identity.
func On(values ...any) Deps {
	return Deps{mounted: true, values: values}
}
