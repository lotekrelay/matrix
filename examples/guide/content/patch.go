package content

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
)

// Patch shows what git diff has printed.
func Patch() element.Node {
	return component.DiffView(component.DiffViewProps{
		Patch: patch, Collapsible: true,
	})
}

const patch = `--- a/greet.go
+++ b/greet.go
@@ -3,3 +3,3 @@
 func Greet(name string) string {
-	return "Hi " + name
+	return "Hello, " + name
 }
@@ -20,2 +20,3 @@
 func Leave() {
+	save()
 	os.Exit(0)
`
