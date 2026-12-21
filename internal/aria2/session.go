package aria2

import (
	"bytes"
	"context"
	"log/slog"
	"time"
	"unsafe"
)

// ShutdownGrace is how long Run and Close wait for a graceful shutdown before
// forcing it.
var ShutdownGrace = 2 * time.Second

// Config configures a session. libaria2's signal handlers are always disabled
// because the Go runtime owns signals: cancel Run's context instead.
type Config struct {
	// KeepRunning keeps Run going when there is nothing to download, so that
	// downloads can be added later. Required for Pause.
	KeepRunning bool

	// OnEvent is called from the goroutine running Run or RunOnce, after the
	// event poll, with no lock held: it may call any Session method. Closures
	// take the place of SessionConfig::userData.
	OnEvent func(s *Session, event Event, gid GID)
}

// Session is an aria2 session. Its methods are safe for concurrent use. A call
// made while RunOnce is polling waits for it, at most about one second.
type Session struct {
	// A channel rather than sync.Mutex: blocked senders are served in order,
	// so the Run loop cannot starve other callers.
	lock    chan struct{}
	ptr     uintptr
	closing bool
	cfg     Config
}

// NewSession creates a session. opts are treated like aria2c command line
// options. Only one session can be open at a time; libaria2 documents a limit
// of one per process, so prefer to create it once.
func NewSession(opts map[string]string, cfg Config) (*Session, error) {
	global.Lock()
	defer global.Unlock()
	if !global.initialized {
		return nil, ErrNotInitialized
	}
	if global.session {
		return nil, ErrSessionExists
	}
	buf := encodeOptions(getOptions(opts))
	keep := b2i(cfg.KeepRunning)
	ptr := api.SessionNew(buf, uintptr(len(buf)), keep)
	if ptr == 0 {
		return nil, &Error{"sessionNew", -1}
	}
	global.session = true
	return &Session{lock: make(chan struct{}, 1), ptr: ptr, cfg: cfg}, nil //nolint
}

func b2i(b bool) int32 {
	if b {
		return 1
	}
	return 0
}

// do runs fn with exclusive access to the native session.
func (s *Session) do(fn func(p uintptr) error) error {
	s.lock <- struct{}{}
	defer func() { <-s.lock }()
	if s.ptr == 0 {
		return ErrClosed
	}
	return fn(s.ptr)
}

// call runs a function returning an aria2 status code.
func (s *Session) call(op string, fn func(p uintptr) int32) error {
	return s.do(func(p uintptr) error {
		if rc := fn(p); rc < 0 {
			return &Error{op, int(rc)}
		}
		return nil
	})
}

// query runs a function returning a buffer, then decodes and frees it.
func (s *Session) query(
	op string,
	fn func(p uintptr, out **byte, n *uintptr) int32,
	parse func(*decoder),
) error {
	var data []byte
	err := s.do(func(p uintptr) error {
		var out *byte
		var n uintptr
		if rc := fn(p, &out, &n); rc < 0 {
			return &Error{op, int(rc)}
		}
		data = bytes.Clone(unsafe.Slice(out, n))
		api.Free(out)
		return nil
	})
	if err != nil {
		return err
	}
	d := &decoder{b: data} //nolint
	parse(d)
	return d.err()
}

// RunOnce polls for events once (RUN_ONCE) and dispatches download events.
// more is false when no downloads are left.
func (s *Session) RunOnce() (more bool, err error) {
	type pending struct {
		event Event
		gid   GID
	}
	var events []pending
	err = s.do(func(p uintptr) error {
		rc := api.RunOnce(p)
		var ev int32
		var gid uint64
		for api.NextEvent(p, &ev, &gid) == 1 {
			events = append(events, pending{Event(ev), GID(gid)})
		}
		if rc < 0 {
			return &Error{"run", int(rc)}
		}
		more = rc == 1
		return nil
	})
	if s.cfg.OnEvent != nil {
		for _, e := range events {
			s.cfg.OnEvent(s, e.event, e.gid)
		}
	}
	return more, err
}

// Run processes downloads until none are left (RUN_DEFAULT). Cancelling ctx
// shuts the session down, forcibly after ShutdownGrace, and returns ctx.Err().
func (s *Session) Run(ctx context.Context) error {
	var stopAt time.Time
	forced := false
	for {
		select {
		case <-ctx.Done():
			switch {
			case stopAt.IsZero():
				slog.Info("trying to stop aria2 session")
				err := s.Shutdown(false)
				if err != nil {
					return err
				}
				stopAt = time.Now()
			case !forced && time.Since(stopAt) > ShutdownGrace:
				slog.Warn("trying force to stop aria2 session")
				err := s.Shutdown(true)
				if err != nil {
					return err
				}
				forced = true
			}
		default:
		}

		more, err := s.RunOnce()
		if err != nil {
			return err
		}
		if !more {
			return ctx.Err()
		}
	}
}

// Shutdown schedules a shutdown. Keep calling Run or RunOnce until done.
func (s *Session) Shutdown(force bool) error {
	return s.call("shutdown", func(p uintptr) int32 { return api.Shutdown(p, b2i(force)) })
}

// Close shuts down, runs the post download actions (saving the session and so
// on) and frees the session. exitStatus is the aria2c exit status. Cancel any
// concurrent Run first.
func (s *Session) Close() (exitStatus int, err error) {
	err = s.do(func(uintptr) error {
		if s.closing {
			return ErrClosed
		}
		s.closing = true
		return nil
	})
	if err != nil {
		return 0, err
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	runErr := s.Run(ctx)
	if runErr == context.Canceled {
		runErr = nil
	}

	err = s.do(func(p uintptr) error {
		exitStatus = int(api.SessionFinal(p))
		s.ptr = 0
		return nil
	})
	if err != nil {
		return 0, err
	}
	global.Lock()
	global.session = false
	global.Unlock()
	return exitStatus, runErr
}
