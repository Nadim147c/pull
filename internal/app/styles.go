package app

import s "github.com/egoist/mygo/style"

var (
	pageStyle = s.Of(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Gap(16),
		s.Padding(24),
	)
	titleStyle = s.Of(
		s.FontSize(22),
		s.FontWeight(s.Bold),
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
