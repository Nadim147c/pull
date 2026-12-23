package icons

import (
	"bytes"
	"embed"
	"fmt"
	"image/color"

	"pull/internal/theme"

	mc "github.com/Nadim147c/material/v3/color"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

//go:embed *.svg
var FS embed.FS

func selectColor(colors []color.Color) color.Color {
	if len(colors) == 0 {
		return theme.Color(theme.OnBackground())
	}
	return colors[0]
}

func SVG(name string, c ...color.Color) *ui.SVG {
	data, err := FS.ReadFile(name + ".svg")
	if err != nil {
		panic(fmt.Sprintf("failed to load icon: %v", err))
	}
	if !bytes.Contains(data, []byte("fill=")) {
		rep := fmt.Appendf(nil, "<path fill=\"%s\" ", mc.ARGBFromInterface(selectColor(c)))
		data = bytes.Replace(data, []byte("<path "), rep, 1)
	}
	return ui.MustParseSVG(data)
}

func MenuIcon(name string, c ...color.Color) *mygo.MenuIcon {
	data, err := FS.ReadFile(name + ".svg")
	if err != nil {
		panic(fmt.Sprintf("failed to load icon: %v", err))
	}
	rep := fmt.Appendf(nil, "<path fill=\"%s\" ", mc.ARGBFromInterface(selectColor(c)))
	data = bytes.ReplaceAll(data, []byte("<path "), rep)
	svg := ui.MustParseSVG(data)
	icon, err := mygo.NewMenuIconSVG(svg, false)
	if err != nil {
		panic(fmt.Sprintf("failed to load icon: %v", err))
	}
	return icon
}
