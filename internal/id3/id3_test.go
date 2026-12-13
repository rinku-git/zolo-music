package id3_test

import (
	"strings"
	"testing"

	"github.com/fredyaranmx/musicapp/internal/art"
	"github.com/fredyaranmx/musicapp/internal/id3"
	"github.com/fredyaranmx/musicapp/internal/testutil"
)

func parse(data []byte) *id3.Result {
	return id3.Parse("test.mp3", data)
}

func TestV23UTF16(t *testing.T) {
	data := testutil.BuildMP3(testutil.BuildV2(3, []testutil.TextFrame{
		{ID: "TIT2", Value: "Café del Mar", Encoding: 1},
		{ID: "TPE1", Value: "Röyksopp", Encoding: 1},
		{ID: "TALB", Value: "Melody A.M.", Encoding: 1},
		{ID: "TRCK", Value: "03/12", Encoding: 1},
		{ID: "TYER", Value: "2001", Encoding: 1},
	}, nil, 32), 5)

	res := parse(data)
	tag := res.MergedTag()
	if tag == nil {
		t.Fatal("no se leyó la etiqueta")
	}
	if tag.Title != "Café del Mar" {
		t.Errorf("title = %q", tag.Title)
	}
	if tag.Artist != "Röyksopp" {
		t.Errorf("artist = %q", tag.Artist)
	}
	if tag.Album != "Melody A.M." {
		t.Errorf("album = %q", tag.Album)
	}
	if tag.Track != "03/12" {
		t.Errorf("track = %q", tag.Track)
	}
	if tag.Date != "2001" {
		t.Errorf("date = %q", tag.Date)
	}
	if !res.Audio.Present {
		t.Fatal("no se detectó audio")
	}
	if res.Audio.DurationSec < 4 || res.Audio.DurationSec > 6 {
		t.Errorf("duración inesperada: %.2f", res.Audio.DurationSec)
	}
	if res.Audio.Bitrate != 128 {
		t.Errorf("bitrate = %d", res.Audio.Bitrate)
	}
}

func TestUTF8DisguisedAsLatin1(t *testing.T) {
	data := testutil.BuildMP3(testutil.BuildV2(3, []testutil.TextFrame{
		{ID: "TIT2", Payload: append([]byte{0}, []byte("José Antonio")...)},
	}, nil, 8), 2)

	res := parse(data)
	if got := res.MergedTag().Title; got != "José Antonio" {
		t.Errorf("title = %q", got)
	}
	if !hasProblem(res.Problems, "utf8_en_latin1") {
		t.Errorf("esperaba problema utf8_en_latin1, obtuve %v", res.Problems)
	}
}

func TestMojibakeRepair(t *testing.T) {
	data := testutil.BuildMP3(testutil.BuildV2(3, []testutil.TextFrame{
		{ID: "TIT2", Payload: append([]byte{3}, []byte(mojibake("Café"))...)},
	}, nil, 8), 2)

	res := parse(data)
	if got := res.MergedTag().Title; got != "Café" {
		t.Errorf("title = %q (se esperaba reparar el mojibake)", got)
	}
}

func TestV1Only(t *testing.T) {
	data := testutil.BuildMP3(nil, 3)
	data = append(data, testutil.BuildV1(
		"La Bamba", "Los Lobos", "La Bamba", "1987", "soundtrack", 1, 12)...)

	res := parse(data)
	if res.Tag != nil {
		t.Fatal("no debería haber ID3v2")
	}
	if res.V1 == nil {
		t.Fatal("no se leyó ID3v1")
	}
	tag := res.MergedTag()
	if tag.Title != "La Bamba" || tag.Artist != "Los Lobos" {
		t.Errorf("tag v1 = %+v", tag)
	}
	if tag.Track != "1" {
		t.Errorf("track = %q", tag.Track)
	}
	if tag.Genre != "12" {
		t.Errorf("genre = %q (debe quedar numérico hasta normalizar)", tag.Genre)
	}
}

func TestV22(t *testing.T) {
	data := testutil.BuildMP3(testutil.BuildV2(2, []testutil.TextFrame{
		{ID: "TT2", Value: "Aguanilé", Encoding: 0},
		{ID: "TP1", Value: "Willie Colón", Encoding: 0},
		{ID: "TAL", Value: "El Baile", Encoding: 0},
	}, nil, 8), 2)

	tag := parse(data).MergedTag()
	if tag == nil {
		t.Fatal("sin tag")
	}
	if tag.Version != id3.VersionV22 {
		t.Errorf("version = %s", tag.Version)
	}
	if tag.Title != "Aguanilé" || tag.Artist != "Willie Colón" {
		t.Errorf("tag = %+v", tag)
	}
}

func TestCoverDetection(t *testing.T) {
	cover := testutil.PNG(600, 600)
	data := testutil.BuildMP3(testutil.BuildV2(3, []testutil.TextFrame{
		{ID: "TIT2", Value: "Con carátula", Encoding: 3},
	}, []testutil.Picture{
		{MIME: "image/png", Type: 3, Desc: "front", Data: cover},
	}, 16), 2)

	tag := parse(data).MergedTag()
	if len(tag.Pictures) != 1 {
		t.Fatalf("pictures = %d", len(tag.Pictures))
	}
	img := art.Detect(tag.Pictures[0].Data)
	if img.Width != 600 || img.Height != 600 || img.Format != "png" {
		t.Errorf("imagen = %+v", img)
	}
}

func TestV2WinsOverV1AndV1FillsGaps(t *testing.T) {
	v2 := testutil.BuildV2(3, []testutil.TextFrame{
		{ID: "TIT2", Value: "Título v2", Encoding: 3},
	}, nil, 16)
	data := testutil.BuildMP3(v2, 2)
	data = append(data, testutil.BuildV1("Título v1", "Artista v1", "Álbum v1", "1999", "", 2, 17)...)

	tag := parse(data).MergedTag()
	if tag.Title != "Título v2" {
		t.Errorf("title = %q; v2 debe ganar", tag.Title)
	}
	if tag.Album != "Álbum v1" {
		t.Errorf("album = %q; v1 debe rellenar huecos", tag.Album)
	}
}

func TestNoTags(t *testing.T) {
	res := parse(testutil.BuildMP3(nil, 2))
	if res.MergedTag() != nil {
		t.Fatal("no debería haber tag")
	}
	if res.VersionLabel() != "sin tag" {
		t.Errorf("label = %q", res.VersionLabel())
	}
	if !res.Audio.Present {
		t.Fatal("debería detectar audio sin ID3")
	}
}

func hasProblem(list []string, sub string) bool {
	for _, p := range list {
		if strings.Contains(p, sub) {
			return true
		}
	}
	return false
}

func mojibake(s string) string {
	raw := []byte(s)
	var b strings.Builder
	for _, c := range raw {
		b.WriteRune(rune(c))
	}
	return b.String()
}
