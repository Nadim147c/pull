package settings_page

import (
	"pull/internal/config"
	"pull/internal/icons"
	"pull/internal/theme"
	"pull/internal/unit"
	"pull/internal/widget"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	// keep-sorted start block=yes by_regex=.
	closeButton = s.Of(
		s.Background(theme.Error),
		s.Dynamic(func() s.Attr {
			return s.Hover(s.Background(theme.ErrorDim()))
		}),
	)
	controlInputStyle = s.Of(s.Width(180))
	descriptionStyle  = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	fillHeight        = s.Height(s.Fill)
	fillWidth         = s.Width(s.Fill)
	footerStyle       = s.Of(fillWidth, s.GapX(10), s.PaddingTop(6))
	headerStyle       = s.Of(fillWidth, s.PaddingBottom(4))
	itemColumnStyle   = s.Of(fillWidth, s.GapY(2))
	itemRowStyle      = s.Of(fillWidth, s.GapX(12), s.PaddingY(2))
	mutedStyle        = s.TextColor(s.Palette.TextMuted)
	narrowInputStyle  = s.Of(s.Width(110))
	pageStyle         = s.Of(
		s.Height(s.Percent(90)),
		s.Width(s.Percent(90)),
		s.Background(theme.SurfaceContainer),
		s.Padding(18),
		s.Radius(15),
		s.BorderColor(theme.Outline),
		s.GapY(14),
		s.BorderWidth(1),
	)
	scrollAreaStyle     = s.Of(fillWidth, fillHeight)
	scrollViewStyle     = s.Of(fillWidth, s.GapY(16), s.PaddingRight(4))
	sectionColumnStyle  = s.Of(fillWidth, s.GapY(12))
	sectionDividerStyle = s.Of(
		fillWidth,
		s.Height(1),
		s.Background(theme.OutlineVariant),
		s.MarginY(2),
	)
	sectionStyle = s.Of(
		s.Background(theme.SurfaceContainerHigh),
		s.Width(s.Fill),
		s.GapY(12),
		s.Radius(12),
		s.Padding(14),
		s.BorderWidth(1),
		s.BorderColor(theme.OutlineVariant),
	)
	sectionTitleStyle = s.Of(s.FontSize(17), s.FontWeight(s.Bold))
	speedValueStyle   = s.Of(s.TextColor(s.Palette.TextMuted), s.FontSize(13))
	titleStyle        = s.Of(s.FontSize(22), s.FontWeight(s.Bold))

	// keep-sorted end.
)

type settingsPage struct {
	opened *ui.Signal[bool]
	win    *mygo.Window

	// general
	downloadLocaion     *ui.Signal[string]
	tempDownloadDir     *ui.Signal[string]
	autoStartOnLaunch   *ui.Signal[bool]
	notifyOnComplete    *ui.Signal[bool]
	notifyOnError       *ui.Signal[bool]
	autoLaunchOnStartup *ui.Signal[bool]
	minimizeToTray      *ui.Signal[bool]
	closeToTray         *ui.Signal[bool]
	confirmOnDelete     *ui.Signal[bool]
	keepAwake           *ui.Signal[bool]

	// connections & speed
	maxConcurrentDownload    *ui.Signal[float64]
	maxConnectionPerDownload *ui.Signal[float64]
	maxConnectionPerServer   *ui.Signal[float64]
	minSplitSizeMB           *ui.Signal[float64]
	globalMaxDownloadSpeed   *ui.Signal[unit.DataSpeed]
	globalMaxUploadSpeed     *ui.Signal[unit.DataSpeed]
	perDownloadSpeedLimit    *ui.Signal[unit.DataSpeed]

	// files & naming
	overwriteExisting       *ui.Signal[bool]
	autoRenameDuplicates    *ui.Signal[bool]
	appendPartExtension     *ui.Signal[bool]
	organizeByCategory      *ui.Signal[bool]
	verifyChecksum          *ui.Signal[bool]
	autoExtractArchives     *ui.Signal[bool]
	deleteArchiveAfterExtra *ui.Signal[bool]
	filenameTemplate        *ui.Signal[string]
	blockedExtensions       *ui.Signal[string]

	// network & proxy
	proxyMode         *ui.Signal[string]
	proxyHost         *ui.Signal[string]
	proxyPort         *ui.Signal[float64]
	proxyUsername     *ui.Signal[string]
	proxyPassword     *ui.Signal[string]
	userAgent         *ui.Signal[string]
	connectTimeoutSec *ui.Signal[float64]
	readTimeoutSec    *ui.Signal[float64]
	retryCount        *ui.Signal[float64]
	retryDelaySec     *ui.Signal[float64]
	allowInsecureTLS  *ui.Signal[bool]
	followRedirects   *ui.Signal[bool]
	sendRefererHeader *ui.Signal[bool]
	customHeaders     *ui.Signal[string]

	// bittorrent
	enableDHT             *ui.Signal[bool]
	enablePEX             *ui.Signal[bool]
	enableLSD             *ui.Signal[bool]
	btListenPort          *ui.Signal[float64]
	btEncryptionMode      *ui.Signal[string]
	seedRatioLimit        *ui.Signal[float64]
	seedTimeLimitMins     *ui.Signal[float64]
	stopSeedingOnComplete *ui.Signal[bool]
	sequentialDownload    *ui.Signal[bool]
	btTrackerList         *ui.Signal[string]

	// queue & schedule
	queueOrder         *ui.Signal[string]
	enableSchedule     *ui.Signal[bool]
	scheduleStartTime  *ui.Signal[string]
	scheduleEndTime    *ui.Signal[string]
	pauseOnMetered     *ui.Signal[bool]
	pauseOnBattery     *ui.Signal[bool]
	shutdownWhenDone   *ui.Signal[bool]
	sleepWhenDone      *ui.Signal[bool]
	clearCompletedDays *ui.Signal[float64]

	// browser & clipboard
	watchClipboard       *ui.Signal[bool]
	clipboardExtensions  *ui.Signal[string]
	browserExtensionPort *ui.Signal[float64]
	interceptDownloads   *ui.Signal[bool]
	autoImportTorrents   *ui.Signal[bool]
	autoImportMetalinks  *ui.Signal[bool]

	// appearance & advanced
	themeMode          *ui.Signal[string]
	compactRows        *ui.Signal[bool]
	showSpeedGraph     *ui.Signal[bool]
	showFileIcons      *ui.Signal[bool]
	aria2RPCURL        *ui.Signal[string]
	aria2RPCSecret     *ui.Signal[string]
	diskCacheSizeMB    *ui.Signal[float64]
	enableDebugLogging *ui.Signal[bool]
	logRetentionDays   *ui.Signal[float64]
}

func NewSettingsPage(win *mygo.Window, opened *ui.Signal[bool]) widget.StatefulWidget {
	return &settingsPage{
		opened:              opened,
		win:                 win,
		downloadLocaion:     ui.NewSignal(""),
		tempDownloadDir:     ui.NewSignal("/tmp/pull-incomplete"),
		autoStartOnLaunch:   ui.NewSignal(true),
		notifyOnComplete:    ui.NewSignal(true),
		notifyOnError:       ui.NewSignal(true),
		autoLaunchOnStartup: ui.NewSignal(false),
		minimizeToTray:      ui.NewSignal(true),
		closeToTray:         ui.NewSignal(true),
		confirmOnDelete:     ui.NewSignal(true),
		keepAwake:           ui.NewSignal(false),

		maxConcurrentDownload:    ui.NewSignal(4.0),
		maxConnectionPerDownload: ui.NewSignal(8.0),
		maxConnectionPerServer:   ui.NewSignal(4.0),
		minSplitSizeMB:           ui.NewSignal(20.0),
		globalMaxDownloadSpeed:   ui.NewSignal(unit.DataSpeed(0)),
		globalMaxUploadSpeed:     ui.NewSignal(unit.DataSpeed(0)),
		perDownloadSpeedLimit:    ui.NewSignal(unit.DataSpeed(0)),

		overwriteExisting:       ui.NewSignal(false),
		autoRenameDuplicates:    ui.NewSignal(true),
		appendPartExtension:     ui.NewSignal(true),
		organizeByCategory:      ui.NewSignal(false),
		verifyChecksum:          ui.NewSignal(true),
		autoExtractArchives:     ui.NewSignal(false),
		deleteArchiveAfterExtra: ui.NewSignal(false),
		filenameTemplate:        ui.NewSignal("{name}{ext}"),
		blockedExtensions:       ui.NewSignal(".exe, .scr, .bat, .cmd"),

		proxyMode:         ui.NewSignal("System"),
		proxyHost:         ui.NewSignal(""),
		proxyPort:         ui.NewSignal(8080.0),
		proxyUsername:     ui.NewSignal(""),
		proxyPassword:     ui.NewSignal(""),
		userAgent:         ui.NewSignal("PullDownloadManager/1.0"),
		connectTimeoutSec: ui.NewSignal(30.0),
		readTimeoutSec:    ui.NewSignal(60.0),
		retryCount:        ui.NewSignal(5.0),
		retryDelaySec:     ui.NewSignal(5.0),
		allowInsecureTLS:  ui.NewSignal(false),
		followRedirects:   ui.NewSignal(true),
		sendRefererHeader: ui.NewSignal(true),
		customHeaders:     ui.NewSignal(""),

		enableDHT:             ui.NewSignal(true),
		enablePEX:             ui.NewSignal(true),
		enableLSD:             ui.NewSignal(true),
		btListenPort:          ui.NewSignal(6881.0),
		btEncryptionMode:      ui.NewSignal("Prefer"),
		seedRatioLimit:        ui.NewSignal(1.0),
		seedTimeLimitMins:     ui.NewSignal(0.0),
		stopSeedingOnComplete: ui.NewSignal(false),
		sequentialDownload:    ui.NewSignal(false),
		btTrackerList:         ui.NewSignal(""),

		queueOrder:         ui.NewSignal("FIFO"),
		enableSchedule:     ui.NewSignal(false),
		scheduleStartTime:  ui.NewSignal("00:00"),
		scheduleEndTime:    ui.NewSignal("08:00"),
		pauseOnMetered:     ui.NewSignal(true),
		pauseOnBattery:     ui.NewSignal(false),
		shutdownWhenDone:   ui.NewSignal(false),
		sleepWhenDone:      ui.NewSignal(false),
		clearCompletedDays: ui.NewSignal(0.0),

		watchClipboard:       ui.NewSignal(true),
		clipboardExtensions:  ui.NewSignal(".zip, .7z, .rar, .tar.gz, .mkv, .mp4, .iso, .torrent"),
		browserExtensionPort: ui.NewSignal(16800.0),
		interceptDownloads:   ui.NewSignal(false),
		autoImportTorrents:   ui.NewSignal(true),
		autoImportMetalinks:  ui.NewSignal(true),

		themeMode:          ui.NewSignal("Warm Dark"),
		compactRows:        ui.NewSignal(false),
		showSpeedGraph:     ui.NewSignal(true),
		showFileIcons:      ui.NewSignal(true),
		aria2RPCURL:        ui.NewSignal("http://127.0.0.1:6800/jsonrpc"),
		aria2RPCSecret:     ui.NewSignal(""),
		diskCacheSizeMB:    ui.NewSignal(64.0),
		enableDebugLogging: ui.NewSignal(false),
		logRetentionDays:   ui.NewSignal(7.0),
	}
}

func (w settingsPage) View() {
	ui.Column().Style(pageStyle).Children(func() {
		ui.Row().Style(headerStyle).Children(func() {
			ui.Text("Settings").Style(titleStyle)
			ui.Spacer()
			ui.Dynamic(func() {
				ui.Button("").Style(closeButton).Children(func() {
					ui.Icon(icons.SVGColor("close-fill", theme.OnError))
				}).OnClick(func() { w.opened.Set(false) })
			})
		})

		ui.ScrollView().Style(scrollAreaStyle).Children(func() {
			ui.Column().Style(scrollViewStyle).Children(func() {
				w.generalSection()
				w.connectionSection()
				w.filesSection()
				w.networkSection()
				w.bittorrentSection()
				w.queueSection()
				w.browserSection()
				w.appearanceAndAdvancedSection()
			})
		})

		ui.Row().Style(footerStyle).Children(func() {
			ui.Spacer()
			ui.Button("Reset")       // for now we do nothing
			ui.PrimaryButton("Save") // for now we do nothing
		})
	})
}

func (w *settingsPage) generalSection() {
	w.section("General", func() {
		ui.Column().Style(sectionColumnStyle).Children(func() {
			w.directoryPickerRow(
				"Default download location",
				"Where completed files are saved by default.",
				w.downloadLocaion,
				config.Config.String(config.Aria2Dir),
				"Choose Default Download Location",
			)
			w.directoryPickerRow(
				"Temporary / incomplete folder",
				"Staging path used while chunks are actively transferring.",
				w.tempDownloadDir,
				"/tmp/pull-incomplete",
				"Choose Temporary Download Folder",
			)
			w.switchRow(
				"Start download automatically",
				"Begin queued items as soon as they are added.",
				w.autoStartOnLaunch,
			)
			w.switchRow(
				"Show completion notification",
				"Display a desktop alert when a download finishes.",
				w.notifyOnComplete,
			)
			w.switchRow(
				"Notify on errors",
				"Alert when retries are exhausted or a transfer fails.",
				w.notifyOnError,
			)
			w.switchRow(
				"Launch on startup",
				"Start Pull Download Manager when you sign in.",
				w.autoLaunchOnStartup,
			)
			w.switchRow(
				"Minimize to tray",
				"Hide the main window into the system tray when minimized.",
				w.minimizeToTray,
			)
			w.switchRow(
				"Close to tray",
				"Keep background transfers active when closing the window.",
				w.closeToTray,
			)
			w.switchRow(
				"Confirm before deleting",
				"Ask for confirmation before removing tasks or files.",
				w.confirmOnDelete,
			)
			w.switchRow(
				"Prevent system sleep during downloads",
				"Keep the machine awake while active transfers are running.",
				w.keepAwake,
			)
		})
	})
}

func (w *settingsPage) connectionSection() {
	w.section("Connections & Speed", func() {
		ui.Column().Style(sectionColumnStyle).Children(func() {
			w.numberRow(
				"Max concurrent downloads",
				"Number of active downloads running at the same time.",
				w.maxConcurrentDownload,
				1,
				64,
				1,
				narrowInputStyle,
			)
			w.numberRow(
				"Max connections per download",
				"Parallel segments opened for a single file.",
				w.maxConnectionPerDownload,
				1,
				64,
				1,
				narrowInputStyle,
			)
			w.numberRow(
				"Max connections per server",
				"Total simultaneous connections allowed per host.",
				w.maxConnectionPerServer,
				1,
				128,
				1,
				narrowInputStyle,
			)
			w.numberRow(
				"Minimum split size (MB)",
				"Avoid splitting files smaller than this threshold.",
				w.minSplitSizeMB,
				1,
				1024,
				1,
				narrowInputStyle,
			)

			w.divider()

			ui.Row().Style(itemRowStyle).Children(func() {
				w.labelColumn("Max total download speed", "0 disables the global download cap.")
				ui.Spacer()
				ui.Text(speedFormat(w.globalMaxDownloadSpeed)).
					Style(speedValueStyle)
					// actual parsed value
				widget.SpeedInput(w.globalMaxDownloadSpeed)
			})

			ui.Row().Style(itemRowStyle).Children(func() {
				ui.Row().Style(s.GapX(6)).Children(func() {
					ui.Text("Max total upload speed") // for BitTorrent
					ui.Text("(For BitTorrent)").Style(mutedStyle)
				})
				ui.Spacer()
				ui.Text(speedFormat(w.globalMaxUploadSpeed)).
					Style(speedValueStyle)
					// actual parsed value
				widget.SpeedInput(w.globalMaxUploadSpeed)
			})

			ui.Row().Style(itemRowStyle).Children(func() {
				w.labelColumn(
					"Per-download speed limit",
					"Optional ceiling applied to each individual transfer.",
				)
				ui.Spacer()
				ui.Text(speedFormat(w.perDownloadSpeedLimit)).Style(speedValueStyle)
				widget.SpeedInput(w.perDownloadSpeedLimit)
			})
		})
	})
}

func (w *settingsPage) filesSection() {
	w.section("Files & Naming", func() {
		ui.Column().Style(sectionColumnStyle).Children(func() {
			w.textRow(
				"Filename template",
				"Tokens such as {name}, {ext}, {date}, {host}.",
				w.filenameTemplate,
				"{name}{ext}",
				controlInputStyle,
			)
			w.textRow(
				"Blocked extensions",
				"Comma-separated extensions to reject automatically.",
				w.blockedExtensions,
				".exe, .scr, .bat",
				controlInputStyle,
			)
			w.switchRow(
				"Append partial extension",
				"Mark incomplete files with .part or .aria2 while downloading.",
				w.appendPartExtension,
			)
			w.switchRow(
				"Auto-rename duplicates",
				"Add a numeric suffix instead of clobbering existing files.",
				w.autoRenameDuplicates,
			)
			w.switchRow(
				"Overwrite existing files",
				"Replace files at the destination without prompting.",
				w.overwriteExisting,
			)
			w.switchRow(
				"Organize by category",
				"Sort into Archives, Videos, Audio, Documents, and Programs.",
				w.organizeByCategory,
			)
			w.switchRow(
				"Verify checksums",
				"Validate SHA/MD5 hashes when metadata provides them.",
				w.verifyChecksum,
			)
			w.switchRow(
				"Auto-extract archives",
				"Unpack supported zip/tar/7z files on completion.",
				w.autoExtractArchives,
			)
			w.switchRow(
				"Delete archive after extraction",
				"Remove the compressed source file after successful extraction.",
				w.deleteArchiveAfterExtra,
			)
		})
	})
}

func (w *settingsPage) networkSection() {
	w.section("Network & Proxy", func() {
		ui.Column().Style(sectionColumnStyle).Children(func() {
			w.selectRow(
				"Proxy mode",
				"Choose system, manual, or direct connections.",
				w.proxyMode,
				[]string{"Off", "System", "HTTP", "HTTPS", "SOCKS5"},
			)
			w.textRow(
				"Proxy host",
				"Hostname or IP address for manual proxy.",
				w.proxyHost,
				"127.0.0.1",
				controlInputStyle,
			)
			w.numberRow(
				"Proxy port",
				"TCP port for the proxy server.",
				w.proxyPort,
				1,
				65535,
				1,
				narrowInputStyle,
			)
			w.textRow(
				"Proxy username",
				"Optional authentication username.",
				w.proxyUsername,
				"username",
				controlInputStyle,
			)
			w.textRow(
				"Proxy password",
				"Optional authentication password.",
				w.proxyPassword,
				"password",
				controlInputStyle,
			)
			w.textRow(
				"User-Agent",
				"HTTP User-Agent sent with requests.",
				w.userAgent,
				"PullDownloadManager/1.0",
				controlInputStyle,
			)
			w.textRow(
				"Custom headers",
				"Extra headers (one per line, e.g. Authorization: ...).",
				w.customHeaders,
				"Cookie: ...",
				controlInputStyle,
			)

			w.divider()

			w.numberRow(
				"Connection timeout (sec)",
				"Maximum time to wait for initial socket connect.",
				w.connectTimeoutSec,
				1,
				600,
				1,
				narrowInputStyle,
			)
			w.numberRow(
				"Read timeout (sec)",
				"Abort stalled transfers after inactivity.",
				w.readTimeoutSec,
				5,
				3600,
				5,
				narrowInputStyle,
			)
			w.numberRow(
				"Retry attempts",
				"Automatic retries before marking a download failed.",
				w.retryCount,
				0,
				50,
				1,
				narrowInputStyle,
			)
			w.numberRow(
				"Retry delay (sec)",
				"Base backoff delay between retry attempts.",
				w.retryDelaySec,
				0,
				600,
				1,
				narrowInputStyle,
			)
			w.switchRow(
				"Follow redirects",
				"Automatically follow HTTP 301/302/307/308 redirects.",
				w.followRedirects,
			)
			w.switchRow(
				"Send Referer header",
				"Include the source page URL when requesting files.",
				w.sendRefererHeader,
			)
			w.switchRow(
				"Allow insecure TLS certificates",
				"Skip certificate verification (not recommended).",
				w.allowInsecureTLS,
			)
		})
	})
}

func (w *settingsPage) bittorrentSection() {
	w.section("BitTorrent", func() {
		ui.Column().Style(sectionColumnStyle).Children(func() {
			w.switchRow("Enable DHT", "Discover peers via Distributed Hash Tables.", w.enableDHT)
			w.switchRow(
				"Enable PEX",
				"Exchange peer lists directly with connected peers.",
				w.enablePEX,
			)
			w.switchRow(
				"Enable LSD",
				"Find peers on your local network via Local Service Discovery.",
				w.enableLSD,
			)
			w.selectRow(
				"Protocol encryption",
				"Control encrypted BitTorrent handshakes.",
				w.btEncryptionMode,
				[]string{"Disable", "Prefer", "Require"},
			)
			w.numberRow(
				"Listen port",
				"Inbound TCP/UDP port for peers.",
				w.btListenPort,
				1024,
				65535,
				1,
				narrowInputStyle,
			)
			w.switchRow(
				"Sequential download",
				"Download pieces in order for streaming previews.",
				w.sequentialDownload,
			)
			w.numberRow(
				"Seed ratio limit",
				"0 seeds indefinitely; 1.0 uploads equal to download size.",
				w.seedRatioLimit,
				0,
				100,
				0.1,
				narrowInputStyle,
			)
			w.numberRow(
				"Seed time limit (min)",
				"0 disables time-based seeding limits.",
				w.seedTimeLimitMins,
				0,
				10080,
				15,
				narrowInputStyle,
			)
			w.switchRow(
				"Stop seeding on completion",
				"Halt uploaders immediately once a torrent finishes.",
				w.stopSeedingOnComplete,
			)
			w.textRow(
				"Extra trackers",
				"Comma-separated announce URLs appended to torrents.",
				w.btTrackerList,
				"udp://tracker.example:6969/announce",
				controlInputStyle,
			)
		})
	})
}

func (w *settingsPage) queueSection() {
	w.section("Queue & Scheduling", func() {
		ui.Column().Style(sectionColumnStyle).Children(func() {
			w.selectRow(
				"Queue ordering",
				"Order used when promoting queued transfers.",
				w.queueOrder,
				[]string{"FIFO", "LIFO", "Largest First", "Smallest First"},
			)
			w.switchRow(
				"Enable schedule window",
				"Restrict active transfers to a daily time range.",
				w.enableSchedule,
			)
			w.textRow(
				"Schedule start (HH:MM)",
				"Daily start time for scheduled downloads.",
				w.scheduleStartTime,
				"00:00",
				narrowInputStyle,
			)
			w.textRow(
				"Schedule end (HH:MM)",
				"Daily end time for scheduled downloads.",
				w.scheduleEndTime,
				"08:00",
				narrowInputStyle,
			)
			w.switchRow(
				"Pause on metered connection",
				"Hold transfers when OS reports a metered network.",
				w.pauseOnMetered,
			)
			w.switchRow(
				"Pause on battery power",
				"Suspend downloads when unplugged.",
				w.pauseOnBattery,
			)
			w.switchRow(
				"Sleep when all complete",
				"Put the system to sleep after the queue finishes.",
				w.sleepWhenDone,
			)
			w.switchRow(
				"Shut down when all complete",
				"Power off the system after the queue finishes.",
				w.shutdownWhenDone,
			)
			w.numberRow(
				"Auto-clear completed (days)",
				"0 keeps completed history indefinitely.",
				w.clearCompletedDays,
				0,
				365,
				1,
				narrowInputStyle,
			)
		})
	})
}

func (w *settingsPage) browserSection() {
	w.section("Browser & Clipboard", func() {
		ui.Column().Style(sectionColumnStyle).Children(func() {
			w.switchRow(
				"Watch clipboard for URLs",
				"Detect copied download links automatically.",
				w.watchClipboard,
			)
			w.textRow(
				"Clipboard extensions",
				"File suffixes that trigger clipboard capture.",
				w.clipboardExtensions,
				".zip, .mkv, .iso",
				controlInputStyle,
			)
			w.numberRow(
				"Extension bridge port",
				"Local port used by the browser companion extension.",
				w.browserExtensionPort,
				1024,
				65535,
				1,
				narrowInputStyle,
			)
			w.switchRow(
				"Intercept browser downloads",
				"Hand off matching browser downloads to Pull.",
				w.interceptDownloads,
			)
			w.switchRow(
				"Auto-import .torrent files",
				"Open downloaded torrent metadata in the queue.",
				w.autoImportTorrents,
			)
			w.switchRow(
				"Auto-import metalinks",
				"Open .meta4 / .metalink manifests automatically.",
				w.autoImportMetalinks,
			)
		})
	})
}

func (w *settingsPage) appearanceAndAdvancedSection() {
	w.section("Appearance & Advanced", func() {
		ui.Column().Style(sectionColumnStyle).Children(func() {
			w.selectRow(
				"Theme",
				"UI color palette.",
				w.themeMode,
				[]string{"Warm Dark", "OLED Dark", "System"},
			)
			w.switchRow(
				"Compact list rows",
				"Reduce vertical padding in the downloads list.",
				w.compactRows,
			)
			w.switchRow(
				"Show speed graph",
				"Display live throughput sparklines in detail views.",
				w.showSpeedGraph,
			)
			w.switchRow("Show file type icons", "Render icons next to filenames.", w.showFileIcons)

			w.divider()

			w.textRow(
				"aria2 RPC endpoint",
				"JSON-RPC URL for the download engine.",
				w.aria2RPCURL,
				"http://127.0.0.1:6800/jsonrpc",
				controlInputStyle,
			)
			w.textRow(
				"aria2 RPC secret",
				"Optional token passed as rpc-secret.",
				w.aria2RPCSecret,
				"secret token",
				controlInputStyle,
			)
			w.numberRow(
				"Disk cache (MB)",
				"In-memory write buffer before flushing to disk.",
				w.diskCacheSizeMB,
				0,
				2048,
				16,
				narrowInputStyle,
			)
			w.switchRow(
				"Enable debug logging",
				"Record verbose RPC and network diagnostics.",
				w.enableDebugLogging,
			)
			w.numberRow(
				"Log retention (days)",
				"How long to keep rotated log files.",
				w.logRetentionDays,
				1,
				90,
				1,
				narrowInputStyle,
			)
		})
	})
}

func (w *settingsPage) directoryPickerRow(
	label string,
	description string,
	signal *ui.Signal[string],
	placeholder string,
	dialogTitle string,
) {
	ui.Column().Style(fillWidth).Children(func() {
		w.labelColumn(label, description)
		ui.Row().Style(itemRowStyle).Children(func() {
			ui.TextInput(signal).
				Style(fillWidth).
				Placeholder(placeholder)
			ui.Button("Browse").OnClick(func() {
				paths, err := mygo.Dialog.Open(
					mygo.OpenDialogOptions{ //nolint:exhaustruct_v5
						Parent:            w.win,
						Title:             dialogTitle,
						Directory:         true,
						Multiple:          false,
						CreateDirectories: true,
					},
				)
				if err != nil || len(paths) == 0 {
					return
				}
				signal.Set(paths[0])
			})
		})
	})
}

func (w *settingsPage) switchRow(label, description string, signal *ui.Signal[bool]) {
	ui.Row().Style(itemRowStyle).Children(func() {
		w.labelColumn(label, description)
		ui.Spacer()
		ui.Switch(signal, "")
	})
}

func (w *settingsPage) numberRow(
	label string,
	description string,
	signal *ui.Signal[float64],
	minVal float64,
	maxVal float64,
	step float64,
	inputStyle s.Attr,
) {
	ui.Row().Style(itemRowStyle).Children(func() {
		w.labelColumn(label, description)
		ui.Spacer()
		ui.NumberInput(signal, minVal, maxVal, step).Style(inputStyle)
	})
}

func (w *settingsPage) textRow(
	label string,
	description string,
	signal *ui.Signal[string],
	placeholder string,
	inputStyle s.Attr,
) {
	ui.Row().Style(itemRowStyle).Children(func() {
		w.labelColumn(label, description)
		ui.Spacer()
		ui.TextInput(signal).Style(inputStyle).Placeholder(placeholder)
	})
}

func (w *settingsPage) selectRow(
	label string,
	description string,
	signal *ui.Signal[string],
	options []string,
) {
	ui.Row().Style(itemRowStyle).Children(func() {
		w.labelColumn(label, description)
		ui.Spacer()
		ui.Select(signal, options).Style(controlInputStyle)
	})
}

func (w *settingsPage) labelColumn(label, description string) {
	ui.Column().Style(itemColumnStyle).Children(func() {
		ui.Text(label)
		if description != "" {
			ui.Text(description).Style(descriptionStyle)
		}
	})
}

func (w *settingsPage) divider() {
	ui.Box().Style(sectionDividerStyle)
}

func (s *settingsPage) Close() error { return nil }

func (w *settingsPage) section(title string, view func()) {
	ui.Column().Style(sectionStyle).Children(func() {
		ui.Text(title).Style(sectionTitleStyle)
		view()
	})
}

func speedFormat(s *ui.Signal[unit.DataSpeed]) func() string {
	return func() string {
		speed := s.Get()
		if speed == 0 {
			return "-"
		}
		return speed.String()
	}
}
