package model

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"testing"
	"time"

	"pull/internal/aria2"
	"pull/internal/db"
	"pull/internal/unit"
)

func openTestStore(t *testing.T) DownloadStore {
	t.Helper()
	d, err := db.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatalf("db.Open(:memory:): %v", err)
	}
	t.Cleanup(func() {
		_ = d.Close()
	})
	return NewDownloadStore(d.DB)
}

func TestDownloadStoreCRUD(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := openTestStore(t)

	createdAt := time.Date(2026, 12, 19, 10, 0, 0, 123456789, time.UTC)
	rec := Download{
		GID:             aria2.GID(0x0011223344556677),
		DisplayName:     "a.zip",
		URIs:            []string{"https://example.com/a.zip", "https://mirror.example.com/a.zip"},
		Options:         Options{{"out", "a.zip"}, {"split", "4"}},
		Status:          aria2.StatusActive,
		TotalLength:     10 * unit.MiB,
		CompletedLength: 2 * unit.MiB,
		ErrorCode:       0,
		Dir:             "/tmp/downloads",
		NumFiles:        1,
		CreatedAt:       createdAt,
		UpdatedAt:       createdAt,
	}

	if err := store.Create(ctx, &rec); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if rec.ID == 0 {
		t.Fatal("expected non-zero ID after Create")
	}

	gotByID, err := store.GetByID(ctx, rec.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	assertDownloadEqual(t, gotByID, rec)

	gotByGID, err := store.GetByGID(ctx, rec.GID)
	if err != nil {
		t.Fatalf("GetByGID: %v", err)
	}
	assertDownloadEqual(t, gotByGID, rec)

	// Duplicate GID should fail.
	dup := rec
	dup.ID = 0
	if err := store.Create(ctx, &dup); err == nil {
		t.Fatal("expected error inserting duplicate GID")
	}

	// UpdateStateByGID marks completion and sets CompletedAt once.
	err = store.UpdateStateByGID(ctx, rec.GID, DownloadState{
		DisplayName:     "renamed-a.zip",
		Status:          aria2.StatusComplete,
		TotalLength:     10 * unit.MiB,
		CompletedLength: 10 * unit.MiB,
		ErrorCode:       0,
		Dir:             "/tmp/downloads",
		NumFiles:        1,
	})
	if err != nil {
		t.Fatalf("UpdateStateByGID: %v", err)
	}
	completed, err := store.GetByID(ctx, rec.ID)
	if err != nil {
		t.Fatalf("GetByID after complete: %v", err)
	}
	if completed.DisplayName != "renamed-a.zip" {
		t.Fatalf("display name = %q, want %q", completed.DisplayName, "renamed-a.zip")
	}
	if completed.Status != aria2.StatusComplete {
		t.Fatalf("status = %v, want complete", completed.Status)
	}
	if completed.CompletedLength != 10*unit.MiB {
		t.Fatalf("completed length = %v, want 10 MiB", completed.CompletedLength)
	}
	if completed.CompletedAt == nil {
		t.Fatal("expected CompletedAt to be set")
	}
	firstCompletedAt := *completed.CompletedAt

	// Calling UpdateStateByGID again preserves original CompletedAt.
	if err := store.UpdateStateByGID(ctx, rec.GID, DownloadState{
		Status:          aria2.StatusComplete,
		TotalLength:     10 * unit.MiB,
		CompletedLength: 10 * unit.MiB,
		Dir:             "/tmp/downloads",
		NumFiles:        1,
	}); err != nil {
		t.Fatalf("second UpdateStateByGID: %v", err)
	}
	again, err := store.GetByID(ctx, rec.ID)
	if err != nil {
		t.Fatalf("GetByID again: %v", err)
	}
	if again.CompletedAt == nil || !again.CompletedAt.Equal(firstCompletedAt) {
		t.Fatalf("CompletedAt changed: got %v, want %v", again.CompletedAt, firstCompletedAt)
	}

	// UpdateStatusByGID updates status cleanly.
	if err := store.UpdateStatusByGID(ctx, rec.GID, aria2.StatusRemoved); err != nil {
		t.Fatalf("UpdateStatusByGID: %v", err)
	}
	removed, err := store.GetByID(ctx, rec.ID)
	if err != nil {
		t.Fatalf("GetByID after remove status: %v", err)
	}
	if removed.Status != aria2.StatusRemoved {
		t.Fatalf("status = %v, want removed", removed.Status)
	}

	// Update replaces GID and options by ID (used when restarting an unfinished download).
	removed.GID = aria2.GID(0xabcdef0123456789)
	removed.Status = aria2.StatusWaiting
	removed.UpdatedAt = createdAt.Add(time.Minute)
	if err := store.Update(ctx, &removed); err != nil {
		t.Fatalf("Update: %v", err)
	}
	restarted, err := store.GetByGID(ctx, removed.GID)
	if err != nil {
		t.Fatalf("GetByGID after GID replace: %v", err)
	}
	if restarted.ID != rec.ID || restarted.Status != aria2.StatusWaiting {
		t.Fatalf("restarted = %+v, want ID %d status waiting", restarted, rec.ID)
	}

	// Delete removes the row.
	if err := store.Delete(ctx, rec.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := store.GetByID(ctx, rec.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("GetByID after Delete err = %v, want sql.ErrNoRows", err)
	}
	if err := store.Delete(ctx, rec.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("second Delete err = %v, want sql.ErrNoRows", err)
	}
}

func TestDownloadStoreListAndUnfinished(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := openTestStore(t)

	items := []Download{
		{GID: 1, URIs: []string{"https://example.com/1"}, Status: aria2.StatusActive},
		{GID: 2, URIs: []string{"https://example.com/2"}, Status: aria2.StatusComplete},
		{GID: 3, URIs: []string{"https://example.com/3"}, Status: aria2.StatusWaiting},
		{GID: 4, URIs: []string{"https://example.com/4"}, Status: aria2.StatusPaused},
		{
			GID:       5,
			URIs:      []string{"https://example.com/5"},
			Status:    aria2.StatusError,
			ErrorCode: aria2.Aria2StatusNetworkProblem,
		},
		{GID: 6, URIs: []string{"https://example.com/6"}, Status: aria2.StatusRemoved},
	}
	for i := range items {
		if err := store.Create(ctx, &items[i]); err != nil {
			t.Fatalf("Create item %d: %v", i, err)
		}
	}

	all, err := store.List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(all) != len(items) {
		t.Fatalf("List len = %d, want %d", len(all), len(items))
	}
	for i := range items {
		if all[i].GID != items[i].GID {
			t.Fatalf("List[%d].GID = %v, want %v", i, all[i].GID, items[i].GID)
		}
	}

	unfinished, err := store.ListUnfinished(ctx)
	if err != nil {
		t.Fatalf("ListUnfinished: %v", err)
	}
	if len(unfinished) != 2 {
		t.Fatalf("ListUnfinished len = %d, want 2: %+v", len(unfinished), unfinished)
	}
	if unfinished[0].GID != 1 || unfinished[1].GID != 3 {
		t.Fatalf(
			"ListUnfinished GIDs = [%v, %v], want [1, 3]",
			unfinished[0].GID,
			unfinished[1].GID,
		)
	}
}

func TestDownloadStoreNotFoundErrors(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := openTestStore(t)

	if _, err := store.GetByID(ctx, 999); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("GetByID err = %v, want sql.ErrNoRows", err)
	}
	if _, err := store.GetByGID(ctx, 999); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("GetByGID err = %v, want sql.ErrNoRows", err)
	}
	if err := store.Update(ctx, &Download{ID: 999, GID: 999}); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("Update err = %v, want sql.ErrNoRows", err)
	}
	if err := store.UpdateStateByGID(
		ctx,
		999,
		DownloadState{Status: aria2.StatusPaused},
	); !errors.Is(
		err,
		sql.ErrNoRows,
	) {
		t.Fatalf("UpdateStateByGID err = %v, want sql.ErrNoRows", err)
	}
	if err := store.UpdateStatusByGID(
		ctx,
		999,
		aria2.StatusRemoved,
	); !errors.Is(
		err,
		sql.ErrNoRows,
	) {
		t.Fatalf("UpdateStatusByGID err = %v, want sql.ErrNoRows", err)
	}
	if err := store.Delete(ctx, 999); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("Delete err = %v, want sql.ErrNoRows", err)
	}
}

func TestDownloadStoreNilSlicesRoundTrip(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := openTestStore(t)

	rec := Download{
		GID:    0x42,
		Status: aria2.StatusWaiting,
	}
	if err := store.Create(ctx, &rec); err != nil {
		t.Fatalf("Create: %v", err)
	}

	got, err := store.GetByID(ctx, rec.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if len(got.URIs) != 0 {
		t.Fatalf("URIs = %v, want empty", got.URIs)
	}
	if len(got.Options) != 0 {
		t.Fatalf("Options = %v, want empty", got.Options)
	}
}

func assertDownloadEqual(t *testing.T, got, want Download) {
	t.Helper()
	if got.ID != want.ID ||
		got.GID != want.GID ||
		got.DisplayName != want.DisplayName ||
		!slices.Equal(got.URIs, want.URIs) ||
		!slices.Equal(got.Options, want.Options) ||
		got.Status != want.Status ||
		got.TotalLength != want.TotalLength ||
		got.CompletedLength != want.CompletedLength ||
		got.ErrorCode != want.ErrorCode ||
		got.Dir != want.Dir ||
		got.NumFiles != want.NumFiles ||
		!got.CreatedAt.Equal(want.CreatedAt) ||
		!got.UpdatedAt.Equal(want.UpdatedAt) {
		t.Fatalf("download mismatch:\n got: %+v\nwant: %+v", got, want)
	}
}
