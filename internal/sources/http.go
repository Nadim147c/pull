package sources

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"pull/internal/unit"

	"github.com/spf13/pathologize"
)

// HTTPSource downloads over http:// and https:// with Range requests.
// Credentials in the URL (user:pass@host) are sent as Basic auth.
type HTTPSource struct {
	Client    *http.Client
	UserAgent string
}

// NewHTTPSource returns an HTTPSource tuned for segmented downloads.
func NewHTTPSource() *HTTPSource {
	tr := &http.Transport{
		Proxy:       http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		// An empty (non-nil) map disables HTTP/2 so that every "connection"
		// the engine counts is a real TCP connection with its own congestion
		// window, instead of a multiplexed stream on one shared connection.
		TLSNextProto:          map[string]func(string, *tls.Conn) http.RoundTripper{},
		MaxIdleConns:          64,
		MaxIdleConnsPerHost:   16,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		DisableCompression:    true,
	}
	// No Client.Timeout: it would also cut off long, healthy body reads.
	// Stalls are handled by the engine's watchdog instead.
	return &HTTPSource{Client: &http.Client{Transport: tr}, UserAgent: "pull/1.0"}
}

func (s *HTTPSource) newRequest(ctx context.Context, u *url.URL) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, Permanent(err)
	}
	req.Header.Set("User-Agent", s.UserAgent)
	// We want the raw bytes, never a compressed representation.
	req.Header.Set("Accept-Encoding", "identity")
	return req, nil
}

// Stat issues "GET Range: bytes=0-0", which (unlike HEAD) works on servers
// that mishandle HEAD, and tells us both the total size and range support.
func (s *HTTPSource) Stat(ctx context.Context, u *url.URL) (*Remote, error) {
	req, err := s.newRequest(ctx, u)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Range", "bytes=0-0")
	resp, err := s.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close() // not drained on purpose: a 200 body may be huge

	r := &Remote{
		Size:      -1,
		Filename:  filenameFromHeader(resp.Header),
		Validator: validator(resp.Header),
	}
	switch resp.StatusCode {
	case http.StatusPartialContent:
		if total, ok := contentRangeTotal(resp.Header.Get("Content-Range")); ok {
			r.Size, r.AcceptRanges = unit.DataSize(total), true
		}
	case http.StatusOK:
		// Range ignored: single stream, size from Content-Length (-1 if absent).
		r.Size = unit.DataSize(resp.ContentLength)
	case http.StatusRequestedRangeNotSatisfiable:
		// Only happens for an empty file ("Content-Range: bytes */0").
		r.Size = 0
		if total, ok := contentRangeTotal(resp.Header.Get("Content-Range")); ok {
			r.Size = unit.DataSize(total)
		}
	default:
		return nil, statusError(resp)
	}
	return r, nil
}

func (s *HTTPSource) Open(ctx context.Context, u *url.URL, r *Remote, offset, length int64) (io.ReadCloser, error) {
	req, err := s.newRequest(ctx, u)
	if err != nil {
		return nil, err
	}

	want := http.StatusOK
	if r.AcceptRanges {
		want = http.StatusPartialContent
		if length >= 0 {
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", offset, offset+length-1))
		} else {
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
		}
		// Weak ETags are not allowed in If-Range.
		if v := r.Validator; v != "" && !strings.HasPrefix(v, "W/") {
			req.Header.Set("If-Range", v)
		}
	}

	resp, err := s.Client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != want {
		defer resp.Body.Close()
		if r.AcceptRanges && resp.StatusCode == http.StatusOK {
			// With If-Range, a 200 means the file changed (or Range is ignored).
			return nil, Permanent(errors.New("remote file changed or ignored the Range request"))
		}
		return nil, statusError(resp)
	}
	if r.AcceptRanges {
		var start int64
		cr := resp.Header.Get("Content-Range")
		if _, err := fmt.Sscanf(cr, "bytes %d-", &start); err != nil || start != offset {
			resp.Body.Close()
			return nil, Permanent(fmt.Errorf("unexpected Content-Range %q for offset %d", cr, offset))
		}
	}
	return resp.Body, nil
}

// HTTPStatusError is returned for unexpected HTTP status codes.
type HTTPStatusError struct {
	StatusCode int
	Status     string
}

func (e *HTTPStatusError) Error() string { return "http: " + e.Status }

// statusError classifies a response: 408, 429 and 5xx are worth retrying,
// everything else (404, 403, 401, ...) is permanent.
func statusError(resp *http.Response) error {
	err := &HTTPStatusError{StatusCode: resp.StatusCode, Status: resp.Status}
	switch c := resp.StatusCode; {
	case c == http.StatusRequestTimeout, c == http.StatusTooManyRequests, c >= 500:
		return err
	default:
		return Permanent(err)
	}
}

func validator(h http.Header) string {
	if v := h.Get("ETag"); v != "" {
		return v
	}
	return h.Get("Last-Modified")
}

// contentRangeTotal extracts N from "bytes a-b/N" or "bytes */N".
func contentRangeTotal(h string) (int64, bool) {
	i := strings.LastIndexByte(h, '/')
	if i < 0 {
		return 0, false
	}
	n, err := strconv.ParseInt(strings.TrimSpace(h[i+1:]), 10, 64)
	if err != nil || n < 0 {
		return 0, false
	}
	return n, true
}

func filenameFromHeader(h http.Header) string {
	if cd := h.Get("Content-Disposition"); cd != "" {
		if _, params, err := mime.ParseMediaType(cd); err == nil {
			return pathologize.Clean(params["filename"])
		}
	}
	return ""
}
