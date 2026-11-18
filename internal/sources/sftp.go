package sources

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"os/user"
	"path"
	"path/filepath"
	"pull/internal/unit"
	"sync"
	"time"

	"github.com/pkg/sftp"
	"github.com/spf13/pathologize"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
	"golang.org/x/crypto/ssh/knownhosts"
)

// SFTPSource downloads over sftp:// using github.com/pkg/sftp.
//
//	sftp://user:password@host[:port]/absolute/path/to/file
//
// Authentication is tried in this order: password from the URL, private key
// files (KeyFiles, or ~/.ssh/id_ed25519, id_ecdsa, id_rsa when unset;
// passphrase-protected keys are skipped), then ssh-agent ($SSH_AUTH_SOCK).
// Host keys are verified against ~/.ssh/known_hosts unless
// InsecureIgnoreHostKey is set.
type SFTPSource struct {
	KeyFiles              []string
	KnownHostsFile        string
	InsecureIgnoreHostKey bool
	Timeout               time.Duration
}

func NewSFTPSource() *SFTPSource { return &SFTPSource{Timeout: 30 * time.Second} }

// sftpConn bundles an SFTP client with its underlying SSH connection.
type sftpConn struct {
	*sftp.Client
	conn *ssh.Client
}

func (c *sftpConn) Close() error {
	_ = c.Client.Close()
	return c.conn.Close()
}

func (s *SFTPSource) connect(ctx context.Context, u *url.URL) (*sftpConn, error) {
	methods, cleanup, err := s.authMethods(u)
	if err != nil {
		return nil, err
	}
	defer cleanup()
	if len(methods) == 0 {
		return nil, Permanent(errors.New("sftp: no credentials (put a password in the URL, provide a key file, or run ssh-agent)"))
	}
	hostKey, err := s.hostKeyCallback()
	if err != nil {
		return nil, Permanent(err)
	}

	name := ""
	if u.User != nil {
		name = u.User.Username()
	}
	if name == "" {
		if cu, err := user.Current(); err == nil {
			name = cu.Username
		}
	}

	addr := net.JoinHostPort(u.Hostname(), portOf(u))
	cfg := &ssh.ClientConfig{User: name, Auth: methods, HostKeyCallback: hostKey, Timeout: s.Timeout}

	nc, err := (&net.Dialer{Timeout: s.Timeout}).DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	// Bound the SSH handshake, then clear the deadline for the real transfer.
	_ = nc.SetDeadline(time.Now().Add(s.Timeout))
	sc, chans, reqs, err := ssh.NewClientConn(nc, addr, cfg)
	if err != nil {
		_ = nc.Close()
		return nil, err
	}
	_ = nc.SetDeadline(time.Time{})

	client := ssh.NewClient(sc, chans, reqs)
	sftpClient, err := sftp.NewClient(client)
	if err != nil {
		_ = client.Close()
		return nil, err
	}
	return &sftpConn{Client: sftpClient, conn: client}, nil
}

func (s *SFTPSource) authMethods(u *url.URL) (methods []ssh.AuthMethod, cleanup func(), err error) {
	cleanup = func() {}

	if u.User != nil {
		if pw, ok := u.User.Password(); ok {
			methods = append(methods, ssh.Password(pw))
		}
	}

	explicit := len(s.KeyFiles) > 0
	keys := s.KeyFiles
	if !explicit {
		if home, herr := os.UserHomeDir(); herr == nil {
			for _, n := range []string{"id_ed25519", "id_ecdsa", "id_rsa"} {
				keys = append(keys, filepath.Join(home, ".ssh", n))
			}
		}
	}
	var signers []ssh.Signer
	for _, k := range keys {
		pem, rerr := os.ReadFile(k)
		if rerr == nil {
			var signer ssh.Signer
			if signer, rerr = ssh.ParsePrivateKey(pem); rerr == nil {
				signers = append(signers, signer)
				continue
			}
		}
		if explicit { // only complain about keys the caller asked for
			return nil, cleanup, Permanent(fmt.Errorf("sftp key %s: %w", k, rerr))
		}
	}
	if len(signers) > 0 {
		methods = append(methods, ssh.PublicKeys(signers...))
	}

	if sock := os.Getenv("SSH_AUTH_SOCK"); sock != "" {
		if ac, derr := net.Dial("unix", sock); derr == nil {
			cleanup = func() { _ = ac.Close() }
			methods = append(methods, ssh.PublicKeysCallback(agent.NewClient(ac).Signers))
		}
	}
	return methods, cleanup, nil
}

func (s *SFTPSource) hostKeyCallback() (ssh.HostKeyCallback, error) {
	if s.InsecureIgnoreHostKey {
		return ssh.InsecureIgnoreHostKey(), nil
	}
	file := s.KnownHostsFile
	if file == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		file = filepath.Join(home, ".ssh", "known_hosts")
	}
	cb, err := knownhosts.New(file)
	if err != nil {
		return nil, fmt.Errorf("sftp: cannot load known_hosts %s: %w (connect once with ssh to trust the host, or set InsecureIgnoreHostKey)", file, err)
	}
	return cb, nil
}

func (s *SFTPSource) Stat(ctx context.Context, u *url.URL) (*Remote, error) {
	c, err := s.connect(ctx, u)
	if err != nil {
		return nil, err
	}
	defer c.Close()

	fi, err := c.Stat(u.Path)
	if err != nil {
		return nil, Permanent(fmt.Errorf("sftp stat %s: %w", u.Path, err))
	}
	if fi.IsDir() {
		return nil, Permanent(fmt.Errorf("sftp: %s is a directory", u.Path))
	}
	return &Remote{
		Size:         unit.DataSize(fi.Size()),
		AcceptRanges: true,
		Validator:    fi.ModTime().UTC().Format(time.RFC3339),
		Filename:     pathologize.Clean(path.Base(u.Path)),
	}, nil
}

// Open dials a fresh SSH connection per chunk attempt (so the engine's
// connection limits are real connection limits), then seeks to offset.
func (s *SFTPSource) Open(ctx context.Context, u *url.URL, _ *Remote, offset, length int64) (io.ReadCloser, error) {
	c, err := s.connect(ctx, u)
	if err != nil {
		return nil, err
	}
	f, err := c.Open(u.Path)
	if err != nil {
		_ = c.Close()
		return nil, err
	}
	if offset > 0 {
		if _, err := f.Seek(offset, io.SeekStart); err != nil {
			_ = f.Close()
			_ = c.Close()
			return nil, err
		}
	}
	var r io.Reader = f
	if length >= 0 {
		r = io.LimitReader(f, length)
	}
	return &sftpBody{Reader: r, f: f, conn: c}, nil
}

type sftpBody struct {
	io.Reader
	f    *sftp.File
	conn *sftpConn
	once sync.Once
}

func (b *sftpBody) Close() error {
	var err error
	b.once.Do(func() {
		err = b.f.Close()
		_ = b.conn.Close()
	})
	return err
}
