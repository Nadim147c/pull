package widget

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ButtonIcon renders a button using the Material Symbols Rounded icon font.
func ButtonIcon[T ui.StringValue](i T) ui.Element {
	return ui.Button(i).Style(s.Font("Material Symbols Rounded"))
}

// TextIcon renders text using the Material Symbols Rounded icon font.
func TextIcon[T ui.StringValue](i T) ui.Element {
	return ui.Text(i).Style(s.Font("Material Symbols Rounded"))
}
