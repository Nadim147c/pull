package aria2

import (
	_ "embed"
	"errors"
	"sync"

	"github.com/egoist/mygo/ffi"
)

//go:embed mygo-plugin.json
var manifest []byte

var a2w = ffi.New("a2w", manifest)

const abiVersion = 2

var api struct {
	AbiVersion         func() int32                                                                  `ffi:"a2w_abi_version"`
	Free               func(*byte)                                                                   `ffi:"a2w_free"`
	LibraryInit        func() int32                                                                  `ffi:"a2w_library_init"`
	LibraryDeinit      func() int32                                                                  `ffi:"a2w_library_deinit"`
	SessionNew         func([]byte, uintptr, int32) uintptr                                          `ffi:"a2w_session_new"`
	SessionFinal       func(uintptr) int32                                                           `ffi:"a2w_session_final"`
	RunOnce            func(uintptr) int32                                                           `ffi:"a2w_run_once"`
	Shutdown           func(uintptr, int32) int32                                                    `ffi:"a2w_shutdown"`
	NextEvent          func(uintptr, *int32, *uint64) int32                                          `ffi:"a2w_next_event"`
	AddURI             func(uintptr, []byte, uintptr, []byte, uintptr, int32, *uint64) int32         `ffi:"a2w_add_uri"`
	AddMetalink        func(uintptr, string, []byte, uintptr, int32, **byte, *uintptr) int32         `ffi:"a2w_add_metalink"`
	AddTorrent         func(uintptr, string, []byte, uintptr, []byte, uintptr, int32, *uint64) int32 `ffi:"a2w_add_torrent"`
	GetActiveDownload  func(uintptr, **byte, *uintptr) int32                                         `ffi:"a2w_get_active_download"`
	RemoveDownload     func(uintptr, uint64, int32) int32                                            `ffi:"a2w_remove_download"`
	PauseDownload      func(uintptr, uint64, int32) int32                                            `ffi:"a2w_pause_download"`
	UnpauseDownload    func(uintptr, uint64) int32                                                   `ffi:"a2w_unpause_download"`
	ChangePosition     func(uintptr, uint64, int32, int32) int32                                     `ffi:"a2w_change_position"`
	ChangeOption       func(uintptr, uint64, []byte, uintptr) int32                                  `ffi:"a2w_change_option"`
	ChangeGlobalOption func(uintptr, []byte, uintptr) int32                                          `ffi:"a2w_change_global_option"`
	GetGlobalOption    func(uintptr, string, **byte, *uintptr) int32                                 `ffi:"a2w_get_global_option"`
	GetGlobalOptions   func(uintptr, **byte, *uintptr) int32                                         `ffi:"a2w_get_global_options"`
	GetGlobalStat      func(uintptr, **byte, *uintptr) int32                                         `ffi:"a2w_get_global_stat"`
	GetInfo            func(uintptr, uint64, **byte, *uintptr) int32                                 `ffi:"a2w_get_info"`
	GetFiles           func(uintptr, uint64, **byte, *uintptr) int32                                 `ffi:"a2w_get_files"`
	GetFile            func(uintptr, uint64, int32, **byte, *uintptr) int32                          `ffi:"a2w_get_file"`
	GetBtMetaInfo      func(uintptr, uint64, **byte, *uintptr) int32                                 `ffi:"a2w_get_bt_meta_info"`
	GetOption          func(uintptr, uint64, string, **byte, *uintptr) int32                         `ffi:"a2w_get_option"`
	GetOptions         func(uintptr, uint64, **byte, *uintptr) int32                                 `ffi:"a2w_get_options"`
}

var global struct {
	sync.Mutex
	bound       bool
	initialized bool
	finished    bool
	session     bool
}

func Init() error {
	global.Lock()
	defer global.Unlock()
	if global.finished {
		return errors.New("aria2: cannot Init again after Deinit")
	}
	if global.initialized {
		return nil
	}
	if !global.bound {
		err := a2w.Bind(&api)
		if err != nil {
			return err
		}
	}
	if rc := api.LibraryInit(); rc < 0 {
		return &Error{"libraryInit", int(rc)}
	}

	if api.AbiVersion() != abiVersion {
		return ErrIncompatibleABI
	}

	global.initialized = true
	return nil
}

// Deinit calls libraryDeinit. Call it once, at the end of the program.
func Deinit() error {
	global.Lock()
	defer global.Unlock()
	if !global.initialized {
		return ErrNotInitialized
	}
	if global.session {
		return ErrSessionExists
	}
	global.initialized, global.finished = false, true
	if rc := api.LibraryDeinit(); rc < 0 {
		return &Error{"libraryDeinit", int(rc)}
	}
	return nil
}
