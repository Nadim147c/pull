package theme

import (
	"image/color"
	"sync"

	"github.com/Nadim147c/material/v3"
	mc "github.com/Nadim147c/material/v3/color"
	"github.com/Nadim147c/material/v3/num"
	"github.com/egoist/mygo/style"
)

type Color struct {
	style.Color
}

var _ color.Color = (*Color)(nil)

func (c Color) ARGB() mc.ARGB {
	return mc.ARGBFromInterface(c)
}

func (c Color) RGBA() (uint32, uint32, uint32, uint32) {
	r, g, b, a := c.R, c.G, c.B, c.A
	// Convert from 8-bit to 16-bit by scaling: v * 0x101 == v * 257
	const m = 0x101
	return uint32(r) * m, uint32(g) * m, uint32(b) * m, uint32(a) * m
}

func blend(a, b mc.OkLab, t float64) mc.OkLab {
	return mc.OkLab{
		L: num.Lerp(a.L, b.L, t),
		A: num.Lerp(a.A, b.A, t),
		B: num.Lerp(a.B, b.B, t),
	}
}

func Mix(a, b Color, t float64) Color {
	from := mc.ARGBFromInterface(a).ToOkLab()
	to := mc.ARGBFromInterface(b).ToOkLab()
	return convert(blend(from, to, t).ToARGB())
}

type Colors struct {
	Background              Color
	Error                   Color
	ErrorContainer          Color
	ErrorDim                Color
	InverseOnSurface        Color
	InversePrimary          Color
	InverseSurface          Color
	OnBackground            Color
	OnError                 Color
	OnErrorContainer        Color
	OnPrimary               Color
	OnPrimaryContainer      Color
	OnPrimaryFixed          Color
	OnPrimaryFixedVariant   Color
	OnSecondary             Color
	OnSecondaryContainer    Color
	OnSecondaryFixed        Color
	OnSecondaryFixedVariant Color
	OnSurface               Color
	OnSurfaceVariant        Color
	OnTertiary              Color
	OnTertiaryContainer     Color
	OnTertiaryFixed         Color
	OnTertiaryFixedVariant  Color
	Outline                 Color
	OutlineVariant          Color
	Primary                 Color
	PrimaryContainer        Color
	PrimaryDim              Color
	PrimaryFixed            Color
	PrimaryFixedDim         Color
	Scrim                   Color
	Secondary               Color
	SecondaryContainer      Color
	SecondaryDim            Color
	SecondaryFixed          Color
	SecondaryFixedDim       Color
	Shadow                  Color
	Surface                 Color
	SurfaceBright           Color
	SurfaceContainer        Color
	SurfaceContainerHigh    Color
	SurfaceContainerHighest Color
	SurfaceContainerLow     Color
	SurfaceContainerLowest  Color
	SurfaceDim              Color
	SurfaceTint             Color
	SurfaceVariant          Color
	Tertiary                Color
	TertiaryContainer       Color
	TertiaryDim             Color
	TertiaryFixed           Color
	TertiaryFixedDim        Color
}

var (
	mu     sync.RWMutex
	colors Colors
)

func init() {
	Generate(mc.ARGBFromHexMust("#00ff00"), true)
}

func Load() Colors {
	mu.RLock()
	defer mu.RUnlock()
	return colors
}

func convert(c mc.ARGB) Color {
	return Color{
		Color: style.RGB(c.Red(), c.Green(), c.Blue()),
	}
}

func Generate(c color.Color, dark bool) Colors {
	p, _ := material.Generate(
		material.FromColor(c),
		material.WithVariant(material.VariantTonalSpot),
		material.WithVersion(material.Version2025),
		material.WithDark(dark),
	)
	mu.Lock()
	defer mu.Unlock()
	colors = Colors{
		Background:              convert(p.Background),
		Error:                   convert(p.Error),
		ErrorContainer:          convert(p.ErrorContainer),
		ErrorDim:                convert(p.ErrorDim),
		InverseOnSurface:        convert(p.InverseOnSurface),
		InversePrimary:          convert(p.InversePrimary),
		InverseSurface:          convert(p.InverseSurface),
		OnBackground:            convert(p.OnBackground),
		OnError:                 convert(p.OnError),
		OnErrorContainer:        convert(p.OnErrorContainer),
		OnPrimary:               convert(p.OnPrimary),
		OnPrimaryContainer:      convert(p.OnPrimaryContainer),
		OnPrimaryFixed:          convert(p.OnPrimaryFixed),
		OnPrimaryFixedVariant:   convert(p.OnPrimaryFixedVariant),
		OnSecondary:             convert(p.OnSecondary),
		OnSecondaryContainer:    convert(p.OnSecondaryContainer),
		OnSecondaryFixed:        convert(p.OnSecondaryFixed),
		OnSecondaryFixedVariant: convert(p.OnSecondaryFixedVariant),
		OnSurface:               convert(p.OnSurface),
		OnSurfaceVariant:        convert(p.OnSurfaceVariant),
		OnTertiary:              convert(p.OnTertiary),
		OnTertiaryContainer:     convert(p.OnTertiaryContainer),
		OnTertiaryFixed:         convert(p.OnTertiaryFixed),
		OnTertiaryFixedVariant:  convert(p.OnTertiaryFixedVariant),
		Outline:                 convert(p.Outline),
		OutlineVariant:          convert(p.OutlineVariant),
		Primary:                 convert(p.Primary),
		PrimaryContainer:        convert(p.PrimaryContainer),
		PrimaryDim:              convert(p.PrimaryDim),
		PrimaryFixed:            convert(p.PrimaryFixed),
		PrimaryFixedDim:         convert(p.PrimaryFixedDim),
		Scrim:                   convert(p.Scrim),
		Secondary:               convert(p.Secondary),
		SecondaryContainer:      convert(p.SecondaryContainer),
		SecondaryDim:            convert(p.SecondaryDim),
		SecondaryFixed:          convert(p.SecondaryFixed),
		SecondaryFixedDim:       convert(p.SecondaryFixedDim),
		Shadow:                  convert(p.Shadow),
		Surface:                 convert(p.Surface),
		SurfaceBright:           convert(p.SurfaceBright),
		SurfaceContainer:        convert(p.SurfaceContainer),
		SurfaceContainerHigh:    convert(p.SurfaceContainerHigh),
		SurfaceContainerHighest: convert(p.SurfaceContainerHighest),
		SurfaceContainerLow:     convert(p.SurfaceContainerLow),
		SurfaceContainerLowest:  convert(p.SurfaceContainerLowest),
		SurfaceDim:              convert(p.SurfaceDim),
		SurfaceTint:             convert(p.SurfaceTint),
		SurfaceVariant:          convert(p.SurfaceVariant),
		Tertiary:                convert(p.Tertiary),
		TertiaryContainer:       convert(p.TertiaryContainer),
		TertiaryDim:             convert(p.TertiaryDim),
		TertiaryFixed:           convert(p.TertiaryFixed),
		TertiaryFixedDim:        convert(p.TertiaryFixedDim),
	}

	style.Palette = style.Colors{
		Background:     colors.Background.Color,
		Surface:        colors.SurfaceContainer.Color,
		SurfaceHover:   colors.SurfaceContainerHigh.Color,
		SurfacePressed: colors.SurfaceContainerHighest.Color,
		Border:         colors.OutlineVariant.Color,
		Text:           colors.OnSurface.Color,
		TextMuted:      colors.OnSurfaceVariant.Color,
		Accent:         colors.Primary.Color,
		AccentHover:    colors.PrimaryDim.Color,
		AccentPressed:  colors.PrimaryContainer.Color,
		AccentText:     colors.OnPrimary.Color,
		Danger:         colors.Error.Color,
		Warning:        colors.Tertiary.Color,
		Success:        colors.Secondary.Color,
		Selection:      colors.PrimaryContainer.Color,
		Focus:          colors.Primary.Color,
		Scrollbar:      colors.OutlineVariant.Color,
		BorderStrong:   colors.Outline.Color,
		Inverse:        colors.InverseSurface.Color,
		InverseText:    colors.InverseOnSurface.Color,
	}

	return colors
}
