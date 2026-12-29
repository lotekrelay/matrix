package controls

import (
	"cmp"
	"path/filepath"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
)

// Source picks a .go or .mod file and displays its filename.
var Source = component.View(func(c *state.Ctx) element.Node {
	path, setPath := state.UseState(c, "")
	name := ""
	if path != "" {
		name = filepath.Base(path)
	}

	return component.Col(component.Props{Gap: 1},
		component.Text("Chosen: "+cmp.Or(name, "nothing")),
		component.FilePicker(component.FilePickerProps{
			Label: "Source file", Height: 14, ShowSize: true,
			Extensions: []string{".go", ".mod"},
			Value:      state.Bind(path, setPath),
		}),
	)
})

// Folder configures a FilePicker to select directories, including hidden ones.
func Folder() element.Node {
	return component.FilePicker(component.FilePickerProps{
		Label: "Save to", Height: 14,
		Pick:       component.PickDirs,
		ShowHidden: true,
		Hint:       "Enter chooses, Right opens",
	})
}
