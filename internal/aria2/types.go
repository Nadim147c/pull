package aria2

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"pull/internal/unit"
)

// GID is the persistent identifier of a download.
type GID uint64

// String returns the 16 digit hex form used by aria2 (gidToHex).
func (g GID) String() string { return fmt.Sprintf("%016x", uint64(g)) }

// IsNull reports whether g is the invalid GID (isNull).
func (g GID) IsNull() bool { return g == 0 }

// ParseGID converts the hex form back to a GID (hexToGid).
func ParseGID(s string) (GID, error) {
	v, err := strconv.ParseUint(s, 16, 64)
	return GID(v), err
}

// Options is an ordered list of {name, value} pairs, named as on the aria2c
// command line without "--". Repeatable options such as "header" may appear
// more than once. Unknown options are silently ignored by libaria2, and so is
// "pause" (it only works with RPC): call Session.Pause after adding instead.
//
//	aria2.Options{{"dir", "/tmp"}, {"split", "4"}}
type Options [][2]string

func getOptions(m map[string]string) Options {
	opts := make(Options, 0, len(m))
	for k, v := range m {
		opts = append(opts, [2]string{strings.TrimPrefix(k, "aria2/"), v})
	}
	return opts
}

// Event is a download event.
type Event int

const (
	EventStart Event = iota + 1
	EventPause
	EventStop
	EventComplete
	EventError
	EventBtComplete // BitTorrent data complete; seeding may continue
)

func (e Event) String() string {
	return name(int(e)-1, "start", "pause", "stop", "complete", "error", "bt-complete")
}

// Status is the state of a download.
type Status int

const (
	StatusActive Status = iota
	StatusWaiting
	StatusPaused
	StatusComplete
	StatusError
	StatusRemoved
)

func (s Status) String() string {
	return name(int(s), "active", "waiting", "paused", "complete", "error", "removed")
}

func name(i int, names ...string) string {
	if i < 0 || i >= len(names) {
		return "unknown"
	}
	return names[i]
}

// OffsetMode says what a position passed to ChangePosition is relative to.
type OffsetMode int

const (
	OffsetSet OffsetMode = iota // beginning of the queue
	OffsetCur                   // current position
	OffsetEnd                   // end of the queue
)

// URIStatus tells whether a URI has been used.
type URIStatus int

const (
	URIUsed URIStatus = iota
	URIWaiting
)

// BtFileMode is the file layout of a torrent.
type BtFileMode int

const (
	BtFileModeNone BtFileMode = iota
	BtFileModeSingle
	BtFileModeMulti
)

// GlobalStat holds session wide statistics. Speeds are in bytes/sec.
type GlobalStat struct {
	DownloadSpeed int
	UploadSpeed   int
	NumActive     int
	NumWaiting    int
	NumStopped    int
}

// DownloadInfo is a snapshot of the scalar fields of a download.
type DownloadInfo struct {
	Status          Status
	TotalLength     unit.DataSize
	CompletedLength unit.DataSize
	UploadLength    unit.DataSize
	Bitfield        []byte // highest bit of byte 0 is piece 0
	DownloadSpeed   unit.DataSpeed
	UploadSpeed     unit.DataSpeed
	InfoHash        []byte // 20 bytes for BitTorrent, else empty
	PieceLength     unit.DataSize
	NumPieces       int
	Connections     int
	ErrorCode       int // aria2c exit status; meaningful once stopped
	FollowedBy      []GID
	Following       GID
	BelongsTo       GID
	Dir             string
	NumFiles        int
	DisplayName     string
	Files           []File
}

// URI is one source of a file.
type URI struct {
	URI    string
	Status URIStatus
}

// File describes one file of a download.
type File struct {
	Index           int // 1-based
	Path            string
	Length          int64
	CompletedLength int64
	Selected        bool
	URIs            []URI
}

func FilePaths(files []File) []string {
	paths := make([]string, len(files))
	for i, v := range files {
		paths[i] = v.Path
	}
	return paths
}

// BtMetaInfo is the data read from a .torrent file.
type BtMetaInfo struct {
	AnnounceList [][]string
	Comment      string
	CreationDate time.Time // zero if absent
	Mode         BtFileMode
	Name         string
}

// Errors.
var (
	ErrNotInitialized  = errors.New("aria2: library not initialized")
	ErrSessionExists   = errors.New("aria2: a session is already open")
	ErrClosed          = errors.New("aria2: session closed")
	ErrNotFound        = errors.New("aria2: no such download")
	ErrNeedKeepRunning = errors.New("aria2: pause requires Config.KeepRunning")
	ErrIncompatibleABI = errors.New("aria2: incompatible abi version")
)

// Aria2 process exit status codes.
const (
	Aria2StatusSuccess                             = 0
	Aria2StatusUnknownError                        = 1
	Aria2StatusTimeout                             = 2
	Aria2StatusResourceNotFound                    = 3
	Aria2StatusMaxFileNotFoundReached              = 4
	Aria2StatusDownloadSpeedTooLow                 = 5
	Aria2StatusNetworkProblem                      = 6
	Aria2StatusUnfinishedDownloads                 = 7
	Aria2StatusResumeNotSupported                  = 8
	Aria2StatusInsufficientDiskSpace               = 9
	Aria2StatusPieceLengthMismatch                 = 10
	Aria2StatusSameFileAlreadyDownloading          = 11
	Aria2StatusSameTorrentAlreadyDownloading       = 12
	Aria2StatusFileAlreadyExists                   = 13
	Aria2StatusFileRenameFailed                    = 14
	Aria2StatusCannotOpenExistingFile              = 15
	Aria2StatusCannotCreateOrTruncateFile          = 16
	Aria2StatusFileIOError                         = 17
	Aria2StatusCannotCreateDirectory               = 18
	Aria2StatusNameResolutionFailed                = 19
	Aria2StatusMetalinkParseError                  = 20
	Aria2StatusFTPCommandFailed                    = 21
	Aria2StatusHTTPResponseHeaderError             = 22
	Aria2StatusTooManyRedirects                    = 23
	Aria2StatusHTTPAuthorizationFailed             = 24
	Aria2StatusBencodedFileParseError              = 25
	Aria2StatusTorrentFileCorruptedOrMissingInfo   = 26
	Aria2StatusInvalidMagnetURI                    = 27
	Aria2StatusInvalidOption                       = 28
	Aria2StatusRemoteServerOverloadedOrMaintenance = 29
	Aria2StatusJSONRPCParseError                   = 30
	Aria2StatusReserved                            = 31
	Aria2StatusChecksumValidationFailed            = 32
)

// Error is a failed library call.
type Error struct {
	Op   string
	Code int
}

const codeNotFound = -1001

func (e *Error) Error() string {
	return fmt.Sprintf("aria2: %s failed (code %d)", e.Op, e.Code)
}

// Is lets errors.Is(err, ErrNotFound) work.
func (e *Error) Is(target error) bool {
	return target == ErrNotFound && e.Code == codeNotFound
}

func IsUnknown(err error) bool {
	e, ok := errors.AsType[*Error](err)
	if !ok {
		return false
	}
	return e.Code == -1
}
