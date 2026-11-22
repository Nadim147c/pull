package widget

import (
	"pull/internal/aria2"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func DownloadInfo(gid aria2.GID, info aria2.DownloadInfo) StatelessWidget {
	row := s.Of(s.Gap(10))
	return StatelessWidgetFunc(func() {
		ui.Row().Style(row).Children(func() {
			ui.Text(gid.String())
			ui.Text(info.CompletedLength.String()).Style(s.TextColor(s.Hex("#00dd00")))
			ui.Text(info.TotalLength.String()).Style(s.TextColor(s.Hex("#7777ff")))
			ui.Text(info.UploadSpeed.String()).Style(s.TextColor(s.Hex("#dddd00")))
		})
	})
}
