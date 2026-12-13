package audit_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/fredyaranmx/musicapp/internal/audit"
	"github.com/fredyaranmx/musicapp/internal/testutil"
)

func mp3(title, artist string, seconds float64) []byte {
	return mp3InAlbum(title, artist, "Álbum", seconds)
}

func mp3InAlbum(title, artist, album string, seconds float64) []byte {
	tag := testutil.BuildV2(3, []testutil.TextFrame{
		{ID: "TIT2", Value: title, Encoding: 3},
		{ID: "TPE1", Value: artist, Encoding: 3},
		{ID: "TALB", Value: album, Encoding: 3},
	}, nil, 16)
	return testutil.BuildMP3(tag, seconds)
}

func TestRunDetectsDuplicatesAndPresence(t *testing.T) {
	dir := t.TempDir()
	files := map[string][]byte{
		"a.mp3":              mp3("Canción", "Artista", 2),
		"b.mp3":              mp3("Canción", "Artista", 2), // duplicado exacto de a
		"c.mp3":              mp3("Otra", "Artista", 3),
		"d.mp3":              testutil.BuildMP3(nil, 2), // sin etiqueta
		"03 - 200 COPAS.mp3": mp3("200 COPAS", "Artista", 2),
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	rep, err := audit.Run(audit.Options{Root: dir, Hash: true})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Totals.Files != 5 {
		t.Errorf("files = %d", rep.Totals.Files)
	}
	if rep.Totals.WithTags != 4 || rep.Totals.WithoutTags != 1 {
		t.Errorf("with_tags=%d without_tags=%d", rep.Totals.WithTags, rep.Totals.WithoutTags)
	}
	if len(rep.Duplicates) != 1 || rep.Duplicates[0].Count != 2 {
		t.Errorf("duplicados = %+v", rep.Duplicates)
	}
	if rep.FieldPresence["title"] != 4 {
		t.Errorf("presencia de título = %d", rep.FieldPresence["title"])
	}
	if rep.ID3Versions["sin tag"] != 1 {
		t.Errorf("versiones = %v", rep.ID3Versions)
	}
	if len(rep.Files) != 5 {
		t.Errorf("entradas = %d", len(rep.Files))
	}
	if rep.Releases.Compilations != 0 {
		t.Errorf("compilaciones = %d; un álbum con invitados no es recopilatorio", rep.Releases.Compilations)
	}
	for _, e := range rep.Files {
		if filepath.Base(e.Path) == "03 - 200 COPAS.mp3" && e.Title != "200 COPAS" {
			t.Errorf("título de etiqueta mutilado: %q", e.Title)
		}
	}
}

func TestReleaseTypeClassification(t *testing.T) {
	dir := t.TempDir()
	files := map[string][]byte{
		"s.mp3":  mp3InAlbum("Tema", "Artista", "Single", 2),
		"e1.mp3": mp3InAlbum("Uno", "Artista", "EP", 2),
		"e2.mp3": mp3InAlbum("Dos", "Artista", "EP", 2),
		"a1.mp3": mp3InAlbum("A", "Artista", "Álbum", 2),
		"a2.mp3": mp3InAlbum("B", "Artista", "Álbum", 2),
		"a3.mp3": mp3InAlbum("C", "Artista", "Álbum", 2),
		"a4.mp3": mp3InAlbum("D", "Artista", "Álbum", 2),
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	rep, err := audit.Run(audit.Options{Root: dir})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Releases.Distinct != 3 {
		t.Errorf("ediciones = %d", rep.Releases.Distinct)
	}
	if rep.Releases.Singles != 1 || rep.Releases.EPs != 1 || rep.Releases.FullAlbums != 1 {
		t.Errorf("clasificación = singles %d, EPs %d, álbumes %d",
			rep.Releases.Singles, rep.Releases.EPs, rep.Releases.FullAlbums)
	}
}
