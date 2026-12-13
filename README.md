# Matrix

Build terminal UIs in Go with composable components, state hooks, and responsive layouts.

![Matrix Workbench Example](docs/workbench.png)

[Examples](examples) · [Components](docs/components.md) · [API](https://pkg.go.dev/github.com/nickheyer/matrix) · [Benchmarks](docs/performance.md)

## Quick start

Requires Go 1.26+

```sh
go get github.com/nickheyer/matrix
```


```go
// main.go
package main

import (
	"log"

	m "github.com/nickheyer/matrix"
)

func main() {
	counter := m.View(func(c *m.Ctx) m.Node {
		count, setCount := m.UseState(c, 0)
		add := m.Command("add", "Add one", func() { setCount(count + 1) }, "+")
		quit := m.Command("quit", "Quit", m.UseApp(c).Quit, "q")
		keys := m.UseCommands(c, add, quit)

		return m.VStack(
			m.Textf("Count  %d", count),
			add.Button(),
			m.HelpBar(keys),
		).Gap(1)
	})

	if err := m.Run(counter()); err != nil {
		log.Fatal(err)
	}
}
```

[MIT License](LICENSE)
