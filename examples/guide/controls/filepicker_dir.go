package controls

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
)

// Folder chooses a directory, and shows hidden ones too.
func Folder() element.Node {
	return component.FilePicker(component.FilePickerProps{
		Label: "Save to", Height: 14,
		Pick:       component.PickDirs,
		ShowHidden: true,
		Hint:       "Enter chooses, Right opens",
	})
}
