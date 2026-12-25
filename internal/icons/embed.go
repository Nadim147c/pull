package icons

import (
	"bytes"
	"embed"
	"fmt"

	"pull/internal/theme"

	mc "github.com/Nadim147c/material/v3/color"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

//go:embed *.svg
var FS embed.FS

type ColorValue interface {
	mc.ARGB | style.Color | func() style.Color
}

func selectColor[T ColorValue](col T) string {
	switch col := any(col).(type) {
	case mc.ARGB:
		return col.String()
	case style.Color:
		return mc.ARGBFromInterface(theme.Color(col)).String()
	case func() style.Color:
		return mc.ARGBFromInterface(theme.Color(col())).String()
	}
	panic("Unreachable")
}

func SVG(name string) *ui.SVG {
	return SVGColor(name, theme.OnBackground)
}

func SVGColor[T ColorValue](name string, c T) *ui.SVG {
	data, err := FS.ReadFile(name + ".svg")
	if err != nil {
		panic(fmt.Sprintf("failed to load icon: %v", err))
	}
	if !bytes.Contains(data, []byte("fill=")) {
		rep := fmt.Appendf(nil, "<path fill=\"%s\" ", selectColor(c))
		data = bytes.Replace(data, []byte("<path "), rep, 1)
	}
	return ui.MustParseSVG(data)
}

func MenuIcon(name string) *mygo.MenuIcon {
	return MenuIconColor(name, theme.OnBackground)
}

func MenuIconColor[T ColorValue](name string, c T) *mygo.MenuIcon {
	data, err := FS.ReadFile(name + ".svg")
	if err != nil {
		panic(fmt.Sprintf("failed to load icon: %v", err))
	}
	rep := fmt.Appendf(nil, "<path fill=\"%s\" ", selectColor(c))
	data = bytes.ReplaceAll(data, []byte("<path "), rep)
	svg := ui.MustParseSVG(data)
	icon, err := mygo.NewMenuIconSVG(svg, false)
	if err != nil {
		panic(fmt.Sprintf("failed to load icon: %v", err))
	}
	return icon
}
