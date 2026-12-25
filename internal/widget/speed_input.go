package widget

import (
	"pull/internal/unit"

	"github.com/egoist/mygo/ui"
)

type SpeedInputElement struct {
	*ui.TextInputElement
	text *ui.Signal[string]
	err  *ui.Signal[string]
}

func SpeedInput(v *ui.Signal[unit.DataSpeed]) SpeedInputElement {
	e := SpeedInputElement{
		TextInputElement: nil,
		text:             ui.NewSignal(v.Peek().Size().String()),
		err:              ui.NewSignal(""),
	}
	e.TextInputElement = ui.TextInput(e.text).OnChange(func() {
		size, err := unit.ParseSize(e.text.Peek())
		if err != nil {
			e.err.Set(err.Error())
		} else {
			e.err.Set("")
			v.Set(unit.DataSpeed(size)) //nolint
		}
	})
	e.Error(e.err)
	return e
}
