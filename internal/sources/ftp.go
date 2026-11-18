package sources

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/url"
	"path"
	"pull/internal/unit"
	"sync"
	"time"

	"github.com/jlaffaye/ftp"
	"github.com/spf13/pathologize"
)

// FTPSource downloads over ftp:// and ftps:// (implicit TLS, port 990) using
// github.com/jlaffaye/ftp. Chunks are fetched with REST + RETR. Every chunk
// attempt uses its own control connection, so the engine's connection limits
// map 1:1 to FTP sessions. Without credentials in the URL it logs in as
// "anonymous".
type FTPSource struct {
	Timeout   time.Duration
	TLSConfig *tls.Config // optional, for ftps://
}

func NewFTPSource() *FTPSource { return &FTPSource{Timeout: 30 * time.Second} }

func (s *FTPSource) dial(ctx context.Context, u *url.URL) (*ftp.ServerConn, error) {
	opts := []ftp.DialOption{ftp.DialWithContext(ctx), ftp.DialWithTimeout(s.Timeout)}
	if u.Scheme == "ftps" {
		cfg := s.TLSConfig
		if cfg == nil {
			cfg = &tls.Config{ServerName: u.Hostname()}
		}
		opts = append(opts, ftp.DialWithTLS(cfg))
	}
	c, err := ftp.Dial(net.JoinHostPort(u.Hostname(), portOf(u)), opts...)
	if err != nil {
		return nil, err
	}

	user, pass := "anonymous", "anonymous@"
	if u.User != nil {
		user = u.User.Username()
		pass, _ = u.User.Password()
	}
	if err := c.Login(user, pass); err != nil {
		_ = c.Quit()
		return nil, Permanent(fmt.Errorf("ftp login: %w", err))
	}
	return c, nil
}

func (s *FTPSource) Stat(ctx context.Context, u *url.URL) (*Remote, error) {
	c, err := s.dial(ctx, u)
	if err != nil {
		return nil, err
	}
	defer c.Quit()

	size, err := c.FileSize(u.Path)
	if err != nil {
		return nil, Permanent(fmt.Errorf("ftp size %s: %w", u.Path, err))
	}
	r := &Remote{
		Size:     unit.DataSize(size),
		Filename: pathologize.Clean(path.Base(u.Path)), AcceptRanges: true,
	}

	// Probe REST support: start a transfer at offset 1 and abort it. If the
	// server refuses, fall back to a single-stream download.
	if size > 1 {
		resp, err := c.RetrFrom(u.Path, 1)
		if err != nil {
			r.AcceptRanges = false
		} else {
			_ = resp.Close()
		}
	}
	return r, nil
}

func (s *FTPSource) Open(ctx context.Context, u *url.URL, _ *Remote, offset, length int64) (io.ReadCloser, error) {
	c, err := s.dial(ctx, u)
	if err != nil {
		return nil, err
	}
	resp, err := c.RetrFrom(u.Path, uint64(offset))
	if err != nil {
		_ = c.Quit()
		return nil, err
	}
	var r io.Reader = resp
	if length >= 0 {
		r = io.LimitReader(resp, length)
	}
	return &ftpBody{Reader: r, resp: resp, conn: c}, nil
}

// ftpBody closes both the data connection and the control connection.
// Close is idempotent and safe to call concurrently with Read (the engine
// does that to abort a stalled transfer).
type ftpBody struct {
	io.Reader
	resp *ftp.Response
	conn *ftp.ServerConn
	once sync.Once
}

func (b *ftpBody) Close() error {
	b.once.Do(func() {
		_ = b.resp.Close()
		_ = b.conn.Quit()
	})
	return nil
}
