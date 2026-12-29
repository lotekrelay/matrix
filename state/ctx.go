package state

import "github.com/lotekrelay/matrix/internal/fiber"

// Ctx represents a single render pass of a component. Hooks take Ctx as their first argument. Do not retain or use Ctx
// after the component function returns.
type Ctx struct {
	r *fiber.Render
}

func init() { fiber.NewCtx = func(r *fiber.Render) any { return &Ctx{r} } }

// Cleanup tears down resources registered by an effect, subscription, or ref. A nil Cleanup is a no-op.
type Cleanup = func()

// CaptureOwnerStack returns the chain of owner components from innermost to outermost for the currently rendering
// component, effect, or event handler. Outside those contexts it returns an empty string.
func CaptureOwnerStack() string {
	return fiber.CaptureOwnerStack()
}

// Deps controls when an effect re-runs or a memoized value recomputes.
type Deps struct {
	mounted bool // true when restricted to mount or explicit dependency values
	values  []any
}

// Standard dependency schedules without tracked values.
var (
	OnCommit Deps                  // Run after every commit (the zero value of Deps).
	OnMount  = Deps{mounted: true} // Run once when the component mounts.
)

// On returns [Deps] that triggers whenever any element of values changes. Values are compared structurally, except
// pointers, channels, and functions, which are compared by identity.
func On(values ...any) Deps {
	return Deps{mounted: true, values: values}
}
