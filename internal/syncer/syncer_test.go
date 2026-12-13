package syncer_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"github.com/fredyaranmx/musicapp/internal/apiclient"
	"github.com/fredyaranmx/musicapp/internal/syncer"
	"github.com/fredyaranmx/musicapp/internal/syncstate"
	"github.com/fredyaranmx/musicapp/internal/testutil"
	"github.com/fredyaranmx/musicapp/pkg/manifest"
)

// fakeAPI simula la API y B2 sin red.
type fakeAPI struct {
	existing   map[string]bool
	uploaded   map[string][]byte
	completes  []manifest.Track
	artUploads int
	checkCalls int
}

func newFakeAPI() *fakeAPI {
	return &fakeAPI{existing: map[string]bool{}, uploaded: map[string][]byte{}}
}

func (f *fakeAPI) Check(_ context.Context, hashes []string) (existing, missing []string, err error) {
	f.checkCalls++
	for _, h := range hashes {
		if f.existing[h] {
			existing = append(existing, h)
		} else {
			missing = append(missing, h)
		}
	}
	return existing, missing, nil
}

func (f *fakeAPI) PresignAudio(_ context.Context, sha string, _ int64) (*apiclient.Presign, error) {
	return &apiclient.Presign{Mode: "single", Key: "audio/" + sha + ".mp3", URL: "https://upload.test/" + sha}, nil
}

func (f *fakeAPI) PresignArt(_ context.Context, sha, ext, _ string, _ int64) (*apiclient.Presign, error) {
	return &apiclient.Presign{Key: "art/raw/" + sha + ext, URL: "https://upload.test/art/" + sha}, nil
}

func (f *fakeAPI) Upload(_ context.Context, rawURL string, data []byte, _ string) error {
	f.uploaded[rawURL] = append([]byte(nil), data...)
	return nil
}

func (f *fakeAPI) Complete(_ context.Context, track manifest.Track) (apiclient.IngestResult, int, error) {
	wasExisting := f.existing[track.SHA256]
	f.existing[track.SHA256] = true
	if track.ArtKey != "" {
		f.artUploads++
	}
	f.completes = append(f.completes, track)
	return apiclient.IngestResult{Existing: wasExisting}, 201, nil
}

// memState guarda el progreso en memoria.
type memState struct {
	files map[string]syncstate.FileState
}

func newMemState() *memState { return &memState{files: map[string]syncstate.FileState{}} }

func (m *memState) Get(_ context.Context, path string) (syncstate.FileState, bool, error) {
	st, ok := m.files[path]
	return st, ok, nil
}

func (m *memState) Set(_ context.Context, st syncstate.FileState) error {
	m.files[st.Path] = st
	return nil
}

func writeMP3(t *testing.T, path, title, artist, album string, art bool) []byte {
	t.Helper()
	frames := []testutil.TextFrame{
		{ID: "TIT2", Value: title, Encoding: 3},
		{ID: "TPE1", Value: artist, Encoding: 3},
		{ID: "TALB", Value: album, Encoding: 3},
		{ID: "TRCK", Value: "3/10", Encoding: 3},
	}
	var pics []testutil.Picture
	if art {
		pics = append(pics, testutil.Picture{MIME: "image/png", Type: 3, Data: testutil.PNG(600, 600)})
	}
	data := testutil.BuildMP3(testutil.BuildV2(3, frames, pics, 64), 2)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return data
}

func TestDiscoverSkipsHiddenAndNonMP3(t *testing.T) {
	root := t.TempDir()
	writeMP3(t, filepath.Join(root, "a.mp3"), "A", "B", "C", false)
	writeMP3(t, filepath.Join(root, ".trash", "b.mp3"), "A", "B", "C", false)
	if err := os.WriteFile(filepath.Join(root, "nota.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	files, err := syncer.Discover(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || filepath.Base(files[0]) != "a.mp3" {
		t.Fatalf("archivos = %v", files)
	}
}

func TestAnalyzeExtractsTagsAndArt(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "uno.mp3")
	data := writeMP3(t, path, "Canción", "Artista", "Álbum", true)

	got, err := syncer.Analyze(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Track.Tags.Title != "Canción" || got.Track.Tags.Artist != "Artista" || got.Track.Tags.Album != "Álbum" {
		t.Errorf("tags = %+v", got.Track.Tags)
	}
	sum := sha256.Sum256(data)
	if got.Track.SHA256 != hex.EncodeToString(sum[:]) {
		t.Errorf("sha = %q", got.Track.SHA256)
	}
	if got.Track.Size != int64(len(data)) {
		t.Errorf("size = %d", got.Track.Size)
	}
	if len(got.Art) == 0 || got.ArtExt != ".png" || got.ArtMIME != "image/png" {
		t.Errorf("art = %d bytes ext=%q mime=%q", len(got.Art), got.ArtExt, got.ArtMIME)
	}
}

func TestAnalyzeRejectsMissingTitle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sin-titulo.mp3")
	frames := []testutil.TextFrame{{ID: "TPE1", Value: "Artista", Encoding: 3}}
	data := testutil.BuildMP3(testutil.BuildV2(3, frames, nil, 32), 1)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := syncer.Analyze(path); err == nil {
		t.Fatal("se esperaba error por falta de título")
	}
}

func TestRunUploadsThenSkips(t *testing.T) {
	root := t.TempDir()
	writeMP3(t, filepath.Join(root, "Artista", "Álbum", "01.mp3"), "Uno", "Artista", "Álbum", true)
	writeMP3(t, filepath.Join(root, "Artista", "Álbum", "02.mp3"), "Dos", "Artista", "Álbum", false)

	api := newFakeAPI()
	state := newMemState()
	opts := syncer.Options{Root: root, API: api, State: state, Concurrency: 2}

	first, err := syncer.Run(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if first.Files != 2 || first.Uploaded != 2 || first.Errors != 0 {
		t.Fatalf("primera pasada = %+v", first)
	}
	if len(api.completes) != 2 || api.artUploads != 1 {
		t.Fatalf("completes=%d art=%d", len(api.completes), api.artUploads)
	}
	if first.BytesUploaded <= 0 {
		t.Errorf("bytes subidos = %d", first.BytesUploaded)
	}

	second, err := syncer.Run(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if second.Skipped != 2 || second.Uploaded != 0 || len(api.completes) != 2 {
		t.Fatalf("segunda pasada = %+v (completes=%d)", second, len(api.completes))
	}
}

func TestRunLinksExistingAudio(t *testing.T) {
	root := t.TempDir()
	writeMP3(t, filepath.Join(root, "a.mp3"), "Tema", "Artista", "", false)

	api := newFakeAPI()
	file := filepath.Join(root, "a.mp3")
	state := newMemState()
	// Simula que el audio ya está en B2 pero sin enlace local.
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	api.existing[hex.EncodeToString(sum[:])] = true

	summary, err := syncer.Run(context.Background(), syncer.Options{
		Root: root, API: api, State: state, Concurrency: 1, SkipExisting: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if summary.Linked != 1 || summary.Uploaded != 0 {
		t.Fatalf("resumen = %+v", summary)
	}
	if len(api.uploaded) != 0 {
		t.Errorf("no debía subir audio: %v", api.uploaded)
	}
	if len(api.completes) != 1 {
		t.Errorf("completes = %d", len(api.completes))
	}
}

func TestRunCountsBadFilesAsErrors(t *testing.T) {
	root := t.TempDir()
	writeMP3(t, filepath.Join(root, "ok.mp3"), "Bien", "Artista", "", false)
	bad := filepath.Join(root, "roto.mp3")
	if err := os.WriteFile(bad, testutil.BuildMP3(nil, 1), 0o644); err != nil {
		t.Fatal(err)
	}

	api := newFakeAPI()
	summary, err := syncer.Run(context.Background(), syncer.Options{
		Root: root, API: api, State: newMemState(), Concurrency: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	if summary.Errors != 1 || summary.Uploaded != 1 {
		t.Fatalf("resumen = %+v", summary)
	}
}

func TestRunDryRunDoesNotUpload(t *testing.T) {
	root := t.TempDir()
	writeMP3(t, filepath.Join(root, "a.mp3"), "Tema", "Artista", "", false)

	api := newFakeAPI()
	summary, err := syncer.Run(context.Background(), syncer.Options{
		Root: root, API: api, DryRun: true, Concurrency: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if summary.Files != 1 || summary.Uploaded != 0 || summary.Errors != 0 {
		t.Fatalf("resumen = %+v", summary)
	}
	if api.checkCalls != 0 || len(api.completes) != 0 {
		t.Errorf("la simulación llamó a la API")
	}
}
