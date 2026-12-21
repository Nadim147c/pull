package aria2_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"pull/internal/aria2"
	"pull/internal/unit"
)

func must[T any](v T, err error) func(*testing.T) T {
	return func(t *testing.T) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func torrent(name string, data []byte) []byte {
	const piece = 32 << 10
	var hashes []byte
	for i := 0; i < len(data); i += piece {
		h := sha1.Sum(data[i:min(i+piece, len(data))])
		hashes = append(hashes, h[:]...)
	}
	b := fmt.Appendf(
		nil,
		"d7:comment5:hello4:infod6:lengthi%de4:name%d:%s12:piece lengthi%de6:pieces%d:",
		len(data),
		len(name),
		name,
		piece,
		len(hashes),
	)
	return append(append(b, hashes...), "ee"...)
}

// One test function: libaria2 documents one session per process.
func TestBinding(t *testing.T) {
	data := make([]byte, 3<<20)
	rand.Read(data)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "f.bin", time.Time{}, bytes.NewReader(data))
	}))
	defer srv.Close()
	dir := t.TempDir()

	check(t, aria2.Init())

	events := map[aria2.GID][]aria2.Event{}
	s := must(aria2.NewSession(map[string]string{
		"dir":         dir,
		"no-conf":     "true",
		"no-proxy":    "127.0.0.1",
		"enable-dht":  "false",
		"seed-time":   "0",
		"listen-port": "46881-46899",
	}, aria2.Config{
		KeepRunning: true,
		OnEvent: func(s *aria2.Session, e aria2.Event, g aria2.GID) {
			events[g] = append(events[g], e)
			if _, err := s.Info(g); err != nil { // re-entrancy
				t.Errorf("Info in handler: %v", err)
			}
		},
	}))(t)

	if _, err := aria2.NewSession(nil, aria2.Config{}); !errors.Is(err, aria2.ErrSessionExists) {
		t.Fatalf("second session: %v", err)
	}

	wait := func(g aria2.GID, e aria2.Event) {
		t.Helper()
		deadline := time.Now().Add(20 * time.Second)
		for !slices.Contains(events[g], e) {
			if time.Now().After(deadline) {
				t.Fatalf("timeout waiting for %v, got %v", e, events[g])
			}
			must(s.RunOnce())(t)
		}
	}
	verify := func(name string) {
		t.Helper()
		if !bytes.Equal(must(os.ReadFile(filepath.Join(dir, name)))(t), data) {
			t.Fatalf("%s: content differs", name)
		}
	}
	url := srv.URL + "/f.bin"

	// HTTP
	g := must(s.AddURI([]string{url}, aria2.Options{{"out", "http.bin"}}))(t)
	wait(g, aria2.EventComplete)
	verify("http.bin")
	info := must(s.Info(g))(t)
	if info.Status != aria2.StatusComplete || info.CompletedLength != unit.DataSize(len(data)) ||
		info.Dir != dir ||
		info.DisplayName != "http.bin" {
		t.Fatalf("info: %+v", info)
	}

	// HTTP with Content-Disposition header and no explicit out option
	hdrSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Disposition", `attachment; filename="from-header.bin"`)
		http.ServeContent(w, r, "ignored.bin", time.Time{}, bytes.NewReader(data))
	}))
	defer hdrSrv.Close()
	hg := must(s.AddURI([]string{hdrSrv.URL + "/download?id=1"}, nil))(t)
	wait(hg, aria2.EventComplete)
	verify("from-header.bin")
	if hInfo := must(s.Info(hg))(t); hInfo.DisplayName != "from-header.bin" {
		t.Fatalf("header display name = %q, want %q", hInfo.DisplayName, "from-header.bin")
	}

	// HTTP with URL basename only (no out option, no Content-Disposition)
	ug := must(s.AddURI([]string{srv.URL + "/url-base.bin"}, nil))(t)
	wait(ug, aria2.EventComplete)
	verify("url-base.bin")
	if uInfo := must(s.Info(ug))(t); uInfo.DisplayName != "url-base.bin" {
		t.Fatalf("url display name = %q, want %q", uInfo.DisplayName, "url-base.bin")
	}
	files := must(s.Files(g))(t)
	if len(files) != 1 || files[0].Index != 1 || len(files[0].URIs) == 0 {
		t.Fatalf("files: %+v", files)
	}
	must(s.File(g, 1))(t)
	if _, err := s.File(g, 2); err == nil {
		t.Fatal("out of range index accepted")
	}
	if _, err := s.Info(12345); !errors.Is(err, aria2.ErrNotFound) {
		t.Fatalf("unknown gid: %v", err)
	}
	if p := must(aria2.ParseGID(g.String()))(t); p != g {
		t.Fatal("GID round trip")
	}

	// Queue control
	headers := aria2.Options{{"header", "X-A: 1"}, {"header", "X-B: 2"}}
	a := must(s.AddURI([]string{url}, append(headers, [2]string{"out", "a"})))(t)
	b := must(s.AddURI([]string{url}, append(headers, [2]string{"out", "b"})))(t)
	// The "pause" option is ignored without RPC, so pause explicitly.
	check(t, s.Pause(a, false))
	check(t, s.Pause(b, false))
	if n := must(s.ChangePosition(b, 0, aria2.OffsetSet))(t); n != 0 {
		t.Fatal("position", n)
	}
	check(t, s.ChangeOption(a, aria2.Options{{"max-download-limit", "1024"}}))
	if v := must(s.Option(a, "max-download-limit"))(t); v != "1024" {
		t.Fatal("option", v)
	}
	if h := must(s.Option(a, "header"))(t); h != "X-A: 1\nX-B: 2\n" {
		t.Fatalf("header %q", h)
	}
	if len(must(s.Options(a))(t)) == 0 {
		t.Fatal("no options")
	}
	if st := must(s.GlobalStat())(t); st.NumWaiting != 2 {
		t.Fatalf("stat %+v", st)
	}
	check(t, s.Unpause(a))
	must(s.RunOnce())(t)
	if got := must(s.ActiveDownloads())(t); !slices.Contains(got, a) {
		t.Fatal("not active", got)
	}
	events[a] = nil
	check(t, s.Pause(a, true))
	wait(a, aria2.EventPause)
	check(t, s.Remove(a, true))
	check(t, s.Remove(b, true))

	// Global options
	check(t, s.ChangeGlobalOption(aria2.Options{{"max-concurrent-downloads", "3"}}))
	if v := must(s.GlobalOption("max-concurrent-downloads"))(t); v != "3" {
		t.Fatal("global option", v)
	}
	if len(must(s.GlobalOptions())(t)) == 0 {
		t.Fatal("no global options")
	}

	// Torrent with a web seed
	tf := filepath.Join(dir, "t.torrent")
	check(t, os.WriteFile(tf, torrent("bt.bin", data), 0o600))
	g = must(s.AddTorrent(tf, []string{url}, nil))(t)
	check(t, s.Pause(g, false))
	meta := must(s.BtMetaInfo(g))(t)
	if meta.Name != "bt.bin" || meta.Comment != "hello" || meta.Mode != aria2.BtFileModeSingle {
		t.Fatalf("meta %+v", meta)
	}
	if n := len(must(s.Info(g))(t).InfoHash); n != 20 {
		t.Fatal("infohash length", n)
	}
	if btInfo := must(s.Info(g))(t); btInfo.DisplayName != "bt.bin" {
		t.Fatalf("torrent display name = %q, want %q", btInfo.DisplayName, "bt.bin")
	}
	check(t, s.Unpause(g))
	wait(g, aria2.EventComplete)
	verify("bt.bin")

	// Metalink
	mf := filepath.Join(dir, "m.meta4")
	check(t, os.WriteFile(mf, fmt.Appendf(
		nil,
		`<?xml version="1.0"?><metalink xmlns="urn:ietf:params:xml:ns:metalink"><file name="ml.bin"><url>%s</url></file></metalink>`,
		url,
	), 0o600))
	ids := must(s.AddMetalink(mf, nil))(t)
	if len(ids) != 1 {
		t.Fatal("metalink gids", ids)
	}
	wait(ids[0], aria2.EventComplete)
	verify("ml.bin")

	// Concurrent callers, then cancellation of a KeepRunning session
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error)
	go func() { done <- s.Run(ctx) }()

	// Verify DownloadSpeed is reported during an active download under 1s polling.
	slowSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		chunk := make([]byte, 32<<10)
		w.Header().Set("Content-Length", fmt.Sprintf("%d", len(chunk)*8))
		for range 8 {
			_, _ = w.Write(chunk)
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			time.Sleep(100 * time.Millisecond)
		}
	}))
	defer slowSrv.Close()
	sg := must(s.AddURI([]string{slowSrv.URL + "/slow.bin"}, aria2.Options{{"out", "slow.bin"}}))(t)
	var sawNonZeroSpeed bool
	for range 12 {
		time.Sleep(150 * time.Millisecond)
		si := must(s.Info(sg))(t)
		if si.DownloadSpeed > 0 {
			sawNonZeroSpeed = true
		}
		if si.Status == aria2.StatusComplete {
			break
		}
	}
	if !sawNonZeroSpeed {
		t.Fatal("expected non-zero DownloadSpeed during active download")
	}

	for range [3]int{} {
		start := time.Now()
		must(s.GlobalStat())(t)
		if d := time.Since(start); d > 3*time.Second {
			t.Fatal("caller starved", d)
		}
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}

	status := must(s.Close())(t)
	t.Log("exit status", status)
	if _, err := s.GlobalStat(); !errors.Is(err, aria2.ErrClosed) {
		t.Fatal(err)
	}
	check(t, aria2.Deinit())
}
