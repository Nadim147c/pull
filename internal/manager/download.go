package manager

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/url"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"pull/internal/config"
	"pull/internal/sources"
	"pull/internal/unit"
)

// download is the runtime state of one Download call.
type download struct {
	m          *Manager
	mf         *Manifest
	u          *url.URL
	src        sources.Source
	remote     *sources.Remote
	onProgress func(Progress)
	key        string // server limiter key

	doneBytes  atomic.Int64
	doneChunks atomic.Int32
	assembling atomic.Bool
}

var bufPool = sync.Pool{New: func() any {
	b := make([]byte, int(32*unit.MiB))
	return &b
}}

// fetchAll downloads the pending chunks with up to MaxConnsPerFile workers.
// The first fatal error cancels the remaining work and is returned.
func (d *download) fetchAll(parent context.Context, pending []int) error {
	if !config.Config.Bool(config.KeyInOrder) {
		rand.Shuffle(len(pending), func(i, j int) { pending[i], pending[j] = pending[j], pending[i] })
	}

	ctx, cancel := context.WithCancel(parent)
	defer cancel()

	var (
		once     sync.Once
		firstErr error
		wg       sync.WaitGroup
	)
	fail := func(err error) {
		once.Do(func() {
			firstErr = err
			cancel()
		})
	}

	partFile, err := os.Create(d.mf.Dest + ".part")
	if err != nil {
		return sources.Permanent(err)
	}
	defer partFile.Close()

	if size := d.mf.Size.Value(); size > 0 {
		err := partFile.Truncate(d.mf.Size.Value())
		if err != nil {
			return sources.Permanent(err)
		}
	}

	workers := min(config.Config.Int(config.KeyMaxConnsPerFile), len(pending))
	jobs := make(chan int)
	for range workers {
		wg.Go(func() {
			for idx := range jobs {
				err := d.fetchChunk(ctx, partFile, idx)
				if err != nil {
					fail(err)
					return
				}
				d.doneChunks.Add(1)
			}
		})
	}

feed:
	for _, idx := range pending {
		select {
		case jobs <- idx:
		case <-ctx.Done():
			break feed
		}
	}
	close(jobs)
	wg.Wait()

	if firstErr != nil {
		return firstErr
	}
	return parent.Err()
}

// fetchChunk downloads one chunk into chunk-N.tmp, retrying transient errors
// (and continuing from the bytes already received), then publishes it with an
// fsync + atomic rename to chunk-N.part.
func (d *download) fetchChunk(ctx context.Context, file *os.File, idx int) error {
	c := d.mf.Chunks[idx]

	resumable := d.remote.AcceptRanges
	var written unit.DataSize
	fails := 0
	for {
		length := unit.DataSize(-1)
		if c.Len() >= 0 {
			length = c.Len() - written
		}
		n, err := d.copyRange(ctx, file, int64(c.Start+written), int64(length))
		written += unit.DataSize(n)

		if err == nil && (c.Len() < 0 || written == c.Len()) {
			slog.Debug("chunk complete", "idx", idx, "written", written)
			break // chunk complete
		}
		if err == nil {
			err = io.ErrUnexpectedEOF // server closed early
		}
		if cerr := ctx.Err(); cerr != nil {
			return cerr
		}
		if sources.IsPermanent(err) {
			return fmt.Errorf("chunk %d: %w", idx, err)
		}
		if n > 0 && resumable {
			fails = 0 // progress was made: not a consecutive failure
		}
		fails++
		maxRetries := config.Config.Int(config.KeyMaxRetries)
		if fails > maxRetries {
			return fmt.Errorf("chunk %d: giving up after %d retries: %w", idx, maxRetries, err)
		}
		retryBackoff := config.Config.Duration(config.KeyRetryBackoff)
		if err := sleepCtx(ctx, backoff(retryBackoff, fails)); err != nil {
			return err
		}
	}

	return nil
}

// copyRange streams [offset, offset+length) from the source into w while
// holding one connection slot for the server. It returns the bytes written.
func (d *download) copyRange(parent context.Context, w io.WriterAt, offset, length int64) (int64, error) {
	release, err := d.m.limiter.acquire(parent, d.key)
	if err != nil {
		return 0, err
	}
	defer release()

	// ctx is cancelled by the stall watchdog or when the parent is cancelled.
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	stallTimeout := config.Config.Duration(config.KeyStallTimeout)
	stall := time.AfterFunc(stallTimeout, cancel)
	defer stall.Stop()

	rc, err := d.src.Open(ctx, d.u, d.remote, offset, length)
	if err != nil {
		return 0, err
	}
	defer rc.Close()
	// Closing the body unblocks a Read stuck in any protocol.
	stop := context.AfterFunc(ctx, func() { _ = rc.Close() })
	defer stop()

	var r io.Reader = rc
	if length >= 0 {
		r = io.LimitReader(rc, length)
	}

	bufp := bufPool.Get().(*[]byte)
	defer bufPool.Put(bufp)
	buf := *bufp

	var written int64
	for {
		nr, rerr := r.Read(buf)
		if nr > 0 {
			stall.Reset(stallTimeout)
			nw, werr := w.WriteAt(buf[:nr], offset+written)
			written += int64(nw)
			d.doneBytes.Add(int64(nw))
			if werr != nil {
				return written, sources.Permanent(werr) // local disk problem
			}
		}
		if rerr == io.EOF {
			return written, nil
		}
		if rerr != nil {
			return written, rerr
		}
	}
}

func (d *download) snapshot() Progress {
	return Progress{
		ID:          d.mf.ID,
		URL:         redact(d.mf.URL),
		Dest:        d.mf.Dest,
		Total:       d.mf.Size,
		Done:        unit.DataSize(d.doneBytes.Load()),
		ChunksTotal: len(d.mf.Chunks),
		ChunksDone:  int(d.doneChunks.Load()),
		Assembling:  d.assembling.Load(),
	}
}

// startReporter emits progress callbacks until the returned function is
// called; that function emits the final report.
func (d *download) startReporter() (finish func(err error)) {
	cb := d.onProgress
	if cb == nil {
		return func(error) {}
	}
	quit := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		t := time.NewTicker(config.ProgressInterval)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				cb(d.snapshot())
			case <-quit:
				return
			}
		}
	}()
	cb(d.snapshot())
	return func(err error) {
		close(quit)
		wg.Wait()
		p := d.snapshot()
		p.Finished, p.Err = true, err
		cb(p)
	}
}

func redact(raw string) string {
	if u, err := url.Parse(raw); err == nil {
		return u.Redacted()
	}
	return raw
}

// backoff returns base*2^(attempt-1), capped at 30s, with 50% jitter.
func backoff(base time.Duration, attempt int) time.Duration {
	d := base << min(attempt-1, 6)
	if d > 30*time.Second {
		d = 30 * time.Second
	}
	return d/2 + time.Duration(rand.Int64N(int64(d/2)+1))
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
