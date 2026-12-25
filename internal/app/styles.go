package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui/shader"
)

var (
	pageStyle = s.Of(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Gap(16),
		s.Padding(24),
	)
	modalStyle = s.Of(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Align(s.Center),
		s.Justify(s.Center),
	)
	titleStyle = s.Of(
		s.FontSize(22),
		s.FontWeight(s.Bold),
	)
	rawButton = s.Of(
		s.BorderWidth(0),
		s.Background(s.Transparent),
	)
	inputRowStyle = s.Of(
		s.Width(s.Fill),
		s.Gap(8),
		s.Align(s.End),
	)
	urlInputStyle = s.Of(
		s.Grow(1),
	)
	addButtonStyle = s.Of(
		s.Width(44),
	)
	errorStyle = s.Of(
		s.TextColor(s.Palette.Danger),
	)
	listStyle = s.Of(
		s.Grow(1),
		s.Width(s.Fill),
		s.Gap(8),
	)
	emptyStyle = s.Of(
		s.TextColor(s.Palette.TextMuted),
	)
)

var frost = shader.MustCompile(`package main

var Tint vec4

func Fragment(dst vec4, pos vec2) vec4 {
	b := backdropSample(pos)
	return mix(b, Tint, Tint.a)
}
`)
