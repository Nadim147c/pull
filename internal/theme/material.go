package theme

import (
	"image/color"

	"github.com/Nadim147c/material/v3"
	mc "github.com/Nadim147c/material/v3/color"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var fallback = color.NRGBA{G: 255, A: 255} //nolint

type schemes struct{ light, dark *material.Colors }

var current = ui.NewSignal(schemes{})

func Use() {
	c := ui.Current()
	ui.Watch(c.Preferences, func(p, _ ui.Preferences) {
		seed := fallback
		if a := p.Accent; a.IsSet() {
			seed = color.NRGBA{R: a.R, G: a.G, B: a.B, A: 255}
		}
		next := schemes{generate(seed, false), generate(seed, true)}
		current.Set(next)

		p.Accent = s.Color{}
		c.SetThemes(
			uiTheme(ui.LightTheme(), next.light).WithPreferences(p),
			uiTheme(ui.DarkTheme(), next.dark).WithPreferences(p),
		)
	})
}

func Role(pick func(*material.Colors) mc.ARGB) func() s.Color {
	return func() s.Color {
		sch := current.Get()
		m := sch.light
		if ui.Current().Theme().Dark {
			m = sch.dark
		}
		if m == nil {
			return s.Palette.Text
		}
		return rgba(pick(m))
	}
}

func Color(s s.Color) color.Color {
	return mc.NewARGB(s.A, s.R, s.G, s.B)
}

var (
	Background            = Role(func(m *material.Colors) mc.ARGB { return m.Background })
	Error                 = Role(func(m *material.Colors) mc.ARGB { return m.Error })
	ErrorContainer        = Role(func(m *material.Colors) mc.ARGB { return m.ErrorContainer })
	ErrorDim              = Role(func(m *material.Colors) mc.ARGB { return m.ErrorDim })
	InverseOnSurface      = Role(func(m *material.Colors) mc.ARGB { return m.InverseOnSurface })
	InversePrimary        = Role(func(m *material.Colors) mc.ARGB { return m.InversePrimary })
	InverseSurface        = Role(func(m *material.Colors) mc.ARGB { return m.InverseSurface })
	OnBackground          = Role(func(m *material.Colors) mc.ARGB { return m.OnBackground })
	OnError               = Role(func(m *material.Colors) mc.ARGB { return m.OnError })
	OnErrorContainer      = Role(func(m *material.Colors) mc.ARGB { return m.OnErrorContainer })
	OnPrimary             = Role(func(m *material.Colors) mc.ARGB { return m.OnPrimary })
	OnPrimaryContainer    = Role(func(m *material.Colors) mc.ARGB { return m.OnPrimaryContainer })
	OnPrimaryFixed        = Role(func(m *material.Colors) mc.ARGB { return m.OnPrimaryFixed })
	OnPrimaryFixedVariant = Role(
		func(m *material.Colors) mc.ARGB { return m.OnPrimaryFixedVariant },
	)
	OnSecondary          = Role(func(m *material.Colors) mc.ARGB { return m.OnSecondary })
	OnSecondaryContainer = Role(
		func(m *material.Colors) mc.ARGB { return m.OnSecondaryContainer },
	)
	OnSecondaryFixed        = Role(func(m *material.Colors) mc.ARGB { return m.OnSecondaryFixed })
	OnSecondaryFixedVariant = Role(
		func(m *material.Colors) mc.ARGB { return m.OnSecondaryFixedVariant },
	)
	OnSurface           = Role(func(m *material.Colors) mc.ARGB { return m.OnSurface })
	OnSurfaceVariant    = Role(func(m *material.Colors) mc.ARGB { return m.OnSurfaceVariant })
	OnTertiary          = Role(func(m *material.Colors) mc.ARGB { return m.OnTertiary })
	OnTertiaryContainer = Role(
		func(m *material.Colors) mc.ARGB { return m.OnTertiaryContainer },
	)
	OnTertiaryFixed        = Role(func(m *material.Colors) mc.ARGB { return m.OnTertiaryFixed })
	OnTertiaryFixedVariant = Role(
		func(m *material.Colors) mc.ARGB { return m.OnTertiaryFixedVariant },
	)
	Outline              = Role(func(m *material.Colors) mc.ARGB { return m.Outline })
	OutlineVariant       = Role(func(m *material.Colors) mc.ARGB { return m.OutlineVariant })
	Primary              = Role(func(m *material.Colors) mc.ARGB { return m.Primary })
	PrimaryContainer     = Role(func(m *material.Colors) mc.ARGB { return m.PrimaryContainer })
	PrimaryDim           = Role(func(m *material.Colors) mc.ARGB { return m.PrimaryDim })
	PrimaryFixed         = Role(func(m *material.Colors) mc.ARGB { return m.PrimaryFixed })
	PrimaryFixedDim      = Role(func(m *material.Colors) mc.ARGB { return m.PrimaryFixedDim })
	Scrim                = Role(func(m *material.Colors) mc.ARGB { return m.Scrim })
	Secondary            = Role(func(m *material.Colors) mc.ARGB { return m.Secondary })
	SecondaryContainer   = Role(func(m *material.Colors) mc.ARGB { return m.SecondaryContainer })
	SecondaryDim         = Role(func(m *material.Colors) mc.ARGB { return m.SecondaryDim })
	SecondaryFixed       = Role(func(m *material.Colors) mc.ARGB { return m.SecondaryFixed })
	SecondaryFixedDim    = Role(func(m *material.Colors) mc.ARGB { return m.SecondaryFixedDim })
	Shadow               = Role(func(m *material.Colors) mc.ARGB { return m.Shadow })
	Surface              = Role(func(m *material.Colors) mc.ARGB { return m.Surface })
	SurfaceBright        = Role(func(m *material.Colors) mc.ARGB { return m.SurfaceBright })
	SurfaceContainer     = Role(func(m *material.Colors) mc.ARGB { return m.SurfaceContainer })
	SurfaceContainerHigh = Role(
		func(m *material.Colors) mc.ARGB { return m.SurfaceContainerHigh },
	)
	SurfaceContainerHighest = Role(
		func(m *material.Colors) mc.ARGB { return m.SurfaceContainerHighest },
	)
	SurfaceContainerLow = Role(
		func(m *material.Colors) mc.ARGB { return m.SurfaceContainerLow },
	)
	SurfaceContainerLowest = Role(
		func(m *material.Colors) mc.ARGB { return m.SurfaceContainerLowest },
	)
	SurfaceDim        = Role(func(m *material.Colors) mc.ARGB { return m.SurfaceDim })
	SurfaceTint       = Role(func(m *material.Colors) mc.ARGB { return m.SurfaceTint })
	SurfaceVariant    = Role(func(m *material.Colors) mc.ARGB { return m.SurfaceVariant })
	Tertiary          = Role(func(m *material.Colors) mc.ARGB { return m.Tertiary })
	TertiaryContainer = Role(func(m *material.Colors) mc.ARGB { return m.TertiaryContainer })
	TertiaryDim       = Role(func(m *material.Colors) mc.ARGB { return m.TertiaryDim })
	TertiaryFixed     = Role(func(m *material.Colors) mc.ARGB { return m.TertiaryFixed })
	TertiaryFixedDim  = Role(func(m *material.Colors) mc.ARGB { return m.TertiaryFixedDim })
)

func generate(seed color.Color, dark bool) *material.Colors {
	m, err := material.Generate(
		material.FromColor(seed),
		material.WithVariant(material.VariantTonalSpot),
		material.WithVersion(material.Version2025),
		material.WithDark(dark),
	)
	if err != nil {
		panic("theme: " + err.Error())
	}
	return m
}

func rgb(c mc.ARGB) s.Color { return s.RGB(c.Red(), c.Green(), c.Blue()) }

func rgba(
	c mc.ARGB,
) s.Color {
	return s.RGBA(c.Red(), c.Green(), c.Blue(), float32(c.Alpha())/0xff)
}

func uiTheme(base *ui.Theme, m *material.Colors) *ui.Theme {
	t := *base

	t.Background = rgb(m.Background)
	t.Surface = rgb(m.SurfaceContainer)
	t.SurfaceHover = rgb(m.SurfaceContainerHigh)
	t.SurfacePressed = rgb(m.SurfaceContainerHighest)
	t.Border = rgb(m.OutlineVariant)
	t.BorderStrong = rgb(m.Outline)
	t.Text = rgb(m.OnSurface)
	t.TextMuted = rgb(m.OnSurfaceVariant)

	t.Accent = rgb(m.Primary)
	t.AccentText = rgb(m.OnPrimary)
	t.AccentHover = t.Accent.Mix(t.AccentText, 0.08)
	t.AccentPressed = t.Accent.Mix(t.AccentText, 0.12)

	t.Danger = rgb(m.Error)
	t.Warning = rgb(m.Error).Mix(rgb(m.Tertiary), 0.5)
	t.Success = rgb(m.Secondary)

	t.Selection = rgb(m.Primary).Alpha(0.3)
	t.Focus = rgb(m.Primary).Alpha(0.6)
	t.Scrollbar = rgb(m.Outline).Alpha(0.6)
	t.Inverse = rgb(m.InverseSurface)
	t.InverseText = rgb(m.InverseOnSurface)

	return &t
}
