package sources

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"pull/internal/unit"
	"strings"
)

// Remote describes a remote file as reported by a Source.
type Remote struct {
	// Size is the total size in bytes, or -1 when the server does not say.
	Size unit.DataSize
	// AcceptRanges is true when arbitrary byte ranges can be requested.
	// Without it the file is downloaded as a single stream.
	AcceptRanges bool
	// Validator is an opaque version tag (ETag, mtime, ...). It is stored in
	// the manifest so a resume can detect that the remote file changed.
	Validator string
	// Filename is a suggested local file name ("" if the server has none).
	Filename string
}

// Source is a download protocol. To add a protocol, implement this interface
// and pass it in Config.Sources under its URL scheme.
//
// Both methods may be called concurrently from many goroutines. Open is
// called once per chunk attempt; the returned reader is always closed by the
// caller, and closing it must unblock a Read that is in progress (the engine
// relies on this for cancellation and stall detection).
type Source interface {
	// Stat returns metadata about the remote file.
	Stat(ctx context.Context, u *url.URL) (*Remote, error)

	// Open returns the bytes [offset, offset+length) of the file. A negative
	// length means "until the end of the file". When r.AcceptRanges is false
	// the engine always calls Open with offset 0 and length -1.
	Open(ctx context.Context, u *url.URL, r *Remote, offset, length int64) (io.ReadCloser, error)
}

// DefaultSources returns the built-in protocol handlers:
// http, https, ftp, ftps (implicit TLS) and sftp.
func DefaultSources() map[string]Source {
	httpSrc, ftpSrc := NewHTTPSource(), NewFTPSource()
	return map[string]Source{
		"http":  httpSrc,
		"https": httpSrc,
		"ftp":   ftpSrc,
		"ftps":  ftpSrc,
		"sftp":  NewSFTPSource(),
	}
}

var defaultPorts = map[string]string{
	"http":  "80",
	"https": "443",
	"ftp":   "21",
	"ftps":  "990",
	"sftp":  "22",
}

func portOf(u *url.URL) string {
	if p := u.Port(); p != "" {
		return p
	}
	return defaultPorts[strings.ToLower(u.Scheme)]
}

// serverKey identifies "a server" for the max-connections-per-server limit.
func ServerKey(u *url.URL) string {
	{
		ips, err := net.LookupIP(u.Hostname())
		if err != nil {
			goto basic
		}
		if len(ips) < 1 {
			goto basic
		}
		ip := ips[0]
		return fmt.Sprintf("%s:%s", ip, u.Port())
	}

basic:
	return fmt.Sprintf("%s:%s", u.Hostname(), portOf(u))
}

// permanentError marks an error that must not be retried.
type permanentError struct{ err error }

func (e *permanentError) Error() string { return e.err.Error() }
func (e *permanentError) Unwrap() error { return e.err }

// Permanent wraps err so the engine gives up immediately instead of retrying.
// Custom Sources should use it for errors like "404" or "bad credentials".
func Permanent(err error) error {
	if err == nil {
		return nil
	}
	return &permanentError{err}
}

// IsPermanent reports whether err (or anything it wraps) was marked Permanent.
func IsPermanent(err error) bool {
	_, ok := errors.AsType[*permanentError](err)
	return ok
}
