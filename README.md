# matrix

Reactive terminal UI framework for Go.

## Install

```sh
go get github.com/lotekrelay/matrix
```

## Public API - Interactive Guide & Example

```sh
go run github.com/lotekrelay/matrix/cmd/guide@latest
```

```go
package main

import (
	"context"
	"log"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/component"
)

func main() {
	if err := app.Run(context.Background(), component.Text("Hello, terminal"), nil); err != nil {
		log.Fatal(err)
	}
}
```

## Docs

- Reference: https://pkg.go.dev/github.com/lotekrelay/matrix
- License: [MIT](LICENSE)
