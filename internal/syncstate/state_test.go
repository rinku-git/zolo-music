package syncstate_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/fredyaranmx/musicapp/internal/syncstate"
)

func TestStoreRoundTripAndResume(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.db")
	store, err := syncstate.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := context.Background()

	if _, ok, err := store.Get(ctx, `C:\musica\a.mp3`); err != nil || ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}

	st := syncstate.FileState{
		Path: `C:\musica\a.mp3`, Size: 100, MTime: 42,
		SHA256: "abc", Status: syncstate.StatusUploading,
	}
	if err := store.Set(ctx, st); err != nil {
		t.Fatal(err)
	}
	got, ok, err := store.Get(ctx, st.Path)
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if got.SHA256 != "abc" || got.Size != 100 || got.Status != syncstate.StatusUploading {
		t.Errorf("got = %+v", got)
	}

	st.Status = syncstate.StatusUploaded
	if err := store.Set(ctx, st); err != nil {
		t.Fatal(err)
	}
	counts, err := store.CountByStatus(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if counts[syncstate.StatusUploaded] != 1 || counts[syncstate.StatusUploading] != 0 {
		t.Errorf("counts = %v", counts)
	}
}

func TestReopenKeepsState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.db")
	store, err := syncstate.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := store.Set(ctx, syncstate.FileState{Path: "a.mp3", Size: 1, MTime: 1, Status: syncstate.StatusUploaded}); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	store, err = syncstate.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if _, ok, err := store.Get(ctx, "a.mp3"); err != nil || !ok {
		t.Fatalf("estado perdido: ok=%v err=%v", ok, err)
	}
}
