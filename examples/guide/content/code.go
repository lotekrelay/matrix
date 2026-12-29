package content

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
)

// Code shows a function in the colors of its language.
func Code() element.Node {
	return component.CodeBlock(component.CodeBlockProps{
		Code: fizz, Language: "go", LineNumbers: true,
	})
}

const fizz = `// Fizz names a number.
func Fizz(n int) string {
	if n%3 == 0 {
		return "fizz"
	}
	return strconv.Itoa(n)
}
`
