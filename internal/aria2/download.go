package aria2

// position returns the optional queue position; -1 appends.
func position(pos []int) int32 {
	if len(pos) > 0 {
		return int32(pos[0]) //nolint
	}
	return -1
}

// AddURI adds an HTTP(S), FTP or magnet download. All uris must point to the
// same file. pos optionally gives the position in the waiting queue.
func (s *Session) AddURI(uris []string, opts Options, pos ...int) (GID, error) {
	u, o := encodeStrings(uris), encodeOptions(opts)
	var gid uint64
	err := s.call("AddUri", func(p uintptr) int32 {
		return api.AddURI(p, u, uintptr(len(u)), o, uintptr(len(o)), position(pos), &gid)
	})
	return GID(gid), err
}

// AddMetalink adds the downloads described by a Metalink file.
func (s *Session) AddMetalink(path string, opts Options, pos ...int) (gids []GID, err error) {
	o := encodeOptions(opts)
	err = s.query("AddMetalink",
		func(p uintptr, out **byte, n *uintptr) int32 {
			return api.AddMetalink(p, path, o, uintptr(len(o)), position(pos), out, n)
		},
		func(d *decoder) { gids = d.gids() })
	return gids, err
}

// AddTorrent adds a .torrent file. webSeeds may be nil. Use AddURI for magnets.
func (s *Session) AddTorrent(
	path string,
	webSeeds []string,
	opts Options,
	pos ...int,
) (GID, error) {
	w, o := encodeStrings(webSeeds), encodeOptions(opts)
	var gid uint64
	err := s.call("AddTorrent", func(p uintptr) int32 {
		return api.AddTorrent(p, path, w, uintptr(len(w)), o, uintptr(len(o)), position(pos), &gid)
	})
	return GID(gid), err
}

// ActiveDownloads returns the GIDs of active downloads.
func (s *Session) ActiveDownloads() (gids []GID, err error) {
	err = s.query("GetActiveDownload", api.GetActiveDownload,
		func(d *decoder) { gids = d.gids() })
	return gids, err
}

// Remove stops and removes a download.
func (s *Session) Remove(gid GID, force bool) error {
	return s.call("RemoveDownload", func(p uintptr) int32 {
		return api.RemoveDownload(p, uint64(gid), b2i(force))
	})
}

// Pause pauses a download. It needs Config.KeepRunning.
func (s *Session) Pause(gid GID, force bool) error {
	if !s.cfg.KeepRunning {
		return ErrNeedKeepRunning // undefined behaviour in libaria2
	}
	return s.call("PauseDownload", func(p uintptr) int32 {
		return api.PauseDownload(p, uint64(gid), b2i(force))
	})
}

// Unpause makes a paused download eligible to run again.
func (s *Session) Unpause(gid GID) error {
	return s.call("UnpauseDownload", func(p uintptr) int32 {
		return api.UnpauseDownload(p, uint64(gid))
	})
}

// ChangePosition moves a waiting or paused download and returns its new position.
func (s *Session) ChangePosition(gid GID, pos int, how OffsetMode) (newPos int, err error) {
	err = s.call("ChangePosition", func(p uintptr) int32 {
		rc := api.ChangePosition(p, uint64(gid), int32(pos), int32(how)) //nolint
		newPos = int(rc)
		return rc
	})
	if err != nil {
		return 0, err
	}
	return newPos, nil
}

// ChangeOption changes options of one download.
func (s *Session) ChangeOption(gid GID, opts Options) error {
	o := encodeOptions(opts)
	return s.call("ChangeOption", func(p uintptr) int32 {
		return api.ChangeOption(p, uint64(gid), o, uintptr(len(o)))
	})
}

// ChangeGlobalOption changes global options.
func (s *Session) ChangeGlobalOption(opts Options) error {
	o := encodeOptions(opts)
	return s.call("ChangeGlobalOption", func(p uintptr) int32 {
		return api.ChangeGlobalOption(p, o, uintptr(len(o)))
	})
}

// GlobalOption returns a global option, or "" if it is not available.
func (s *Session) GlobalOption(name string) (value string, err error) {
	err = s.query(
		"GetGlobalOption",
		func(p uintptr, out **byte, n *uintptr) int32 { return api.GetGlobalOption(p, name, out, n) },
		func(d *decoder) { value = d.str() },
	)
	return value, err
}

// GlobalOptions returns all global options that have a value.
func (s *Session) GlobalOptions() (opts Options, err error) {
	err = s.query("GetGlobalOptions", api.GetGlobalOptions,
		func(d *decoder) { opts = d.options() })
	return opts, err
}

// GlobalStat returns session wide statistics.
func (s *Session) GlobalStat() (st GlobalStat, err error) {
	err = s.query("GetGlobalStat", api.GetGlobalStat, func(d *decoder) {
		st = GlobalStat{d.i32(), d.i32(), d.i32(), d.i32(), d.i32()}
	})
	return st, err
}

// byGID adapts a per download getter to query.
func byGID(
	gid GID,
	fn func(uintptr, uint64, **byte, *uintptr) int32,
) func(uintptr, **byte, *uintptr) int32 {
	return func(p uintptr, out **byte, n *uintptr) int32 { return fn(p, uint64(gid), out, n) }
}

// Info returns a snapshot of a download.
func (s *Session) Info(gid GID) (info DownloadInfo, err error) {
	err = s.query("GetDownloadHandle", byGID(gid, api.GetInfo),
		func(d *decoder) { info = d.info() })
	if err != nil {
		return info, err
	}
	err = s.query("GetFiles", byGID(gid, api.GetFiles),
		func(d *decoder) {
			count := d.u32()
			info.Files = make([]File, count)
			for i := range count {
				info.Files[i] = d.file()
			}
		})
	return info, err
}

// Files returns the files of a download.
func (s *Session) Files(gid GID) (files []File, err error) {
	err = s.query("GetFiles", byGID(gid, api.GetFiles), func(d *decoder) {
		files = make([]File, d.count(32))
		for i := range files {
			files[i] = d.file()
		}
	})
	return files, err
}

// File returns one file by its 1-based index.
func (s *Session) File(gid GID, index int) (file File, err error) {
	err = s.query("GetFile",
		func(p uintptr, out **byte, n *uintptr) int32 {
			return api.GetFile(p, uint64(gid), int32(index), out, n) //nolint
		},
		func(d *decoder) { file = d.file() })
	return file, err
}

// BtMetaInfo returns torrent metadata of a download that has not stopped.
func (s *Session) BtMetaInfo(gid GID) (m BtMetaInfo, err error) {
	err = s.query("GetBtMetaInfo", byGID(gid, api.GetBtMetaInfo),
		func(d *decoder) { m = d.btMetaInfo() })
	return m, err
}

// Option returns one option of a download, or "" if it is not available.
func (s *Session) Option(gid GID, name string) (value string, err error) {
	err = s.query("GetOption",
		func(p uintptr, out **byte, n *uintptr) int32 {
			return api.GetOption(p, uint64(gid), name, out, n)
		},
		func(d *decoder) { value = d.str() })
	return value, err
}

// Options returns the options of a download.
func (s *Session) Options(gid GID) (opts Options, err error) {
	err = s.query("GetOptions", byGID(gid, api.GetOptions),
		func(d *decoder) { opts = d.options() })
	return opts, err
}
