package manager

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"pull/internal/sources"
	"pull/internal/unit"
	"sort"
	"time"
	"uuid"
)

const manifestName = "manifest.json"

const (
	stateAssembling = iota + 1
	stateDownloading
)

// Manifest is the persistent description of one download request. It is
// written once, atomically, when the download is planned (and again when
// assembly starts). Which chunks are complete is NOT stored in it: that is
// derived from the chunk files on disk, so there is no state to get out of sync.
type Manifest struct {
	ID           uuid.UUID     `json:"id"`
	AcceptRanges bool          `json:"accept_ranges"`
	State        uint8         `json:"state"`
	Version      uint16        `json:"version"`
	URL          string        `json:"url"`
	Dest         string        `json:"dest"`
	Size         unit.DataSize `json:"size"`
	Validator    string        `json:"validator,omitempty"`
	Chunks       []Chunk       `json:"chunks"`
	Created      time.Time     `json:"created"`
}

// matches reports whether the remote file still looks like the one this
// manifest was planned for.
func (m *Manifest) matches(r *sources.Remote) bool {
	if m.Size != r.Size || m.AcceptRanges != r.AcceptRanges {
		return false
	}
	return m.Validator == "" || r.Validator == "" || m.Validator == r.Validator
}

// store manages <root>/<id>/{manifest.json, chunk-XXXXXXXX.part|.tmp}.
//
//	chunk-N.tmp  in-flight data, never trusted, deleted on startup
//	chunk-N.part complete chunk: written, fsynced, then atomically renamed
//	             from .tmp, and additionally size-checked when loaded
type store struct{ root string }

func newStore(root string) *store {
	if err := os.MkdirAll(root, 0o700); err != nil {
		panic(err)
	}
	return &store{root: root}
}

func (s *store) manifestPath(id uuid.UUID) string {
	return filepath.Join(s.root, id.String()+".json")
}

func (s *store) save(m *Manifest) error {
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return os.WriteFile(s.manifestPath(m.ID), data, 0o600)
}

func (s *store) remove(id uuid.UUID) error {
	if id == uuid.Nil() {
		return fmt.Errorf("invalid download id %q", id)
	}
	return os.Remove(s.manifestPath(id))
}

func (s *store) load(id uuid.UUID) (*Manifest, error) {
	if id == uuid.Nil() {
		return nil, fmt.Errorf("invalid download id %q", id)
	}
	data, err := os.ReadFile(s.manifestPath(id))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("%w: %s", ErrNotFound, id)
		}
		return nil, err
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("corrupt manifest for %s: %w", id, err)
	}
	if m.ID != id {
		return nil, fmt.Errorf("manifest id mismatch in %s", id)
	}
	return &m, nil
}

// list returns every readable manifest, oldest first. Directories without a
// valid manifest (e.g. a crash right after mkdir) are ignored.
func (s *store) list() ([]*Manifest, error) {
	entries, err := os.ReadDir(s.root)
	if err != nil {
		return nil, err
	}
	var out []*Manifest
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		id, err := uuid.Parse(e.Name())
		if err != nil {
			continue
		}
		if m, err := s.load(id); err == nil {
			out = append(out, m)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Created.Before(out[j].Created) })
	return out, nil
}

// findPending returns an unfinished download of the same URL to the same
// destination, so re-running an identical command resumes it.
func (s *store) findPending(rawURL, dest string) *Manifest {
	list, _ := s.list()
	for _, m := range list {
		if m.URL == rawURL && m.Dest == dest {
			return m
		}
	}
	return nil
}
