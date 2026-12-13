package normalize_test

import (
	"reflect"
	"testing"

	"github.com/fredyaranmx/musicapp/pkg/normalize"
)

func TestSplitArtists(t *testing.T) {
	got := normalize.SplitArtists("Artist A feat. Artist B; Artist C")
	want := []string{"Artist A", "Artist B", "Artist C"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestSplitArtistsKeepsExceptions(t *testing.T) {
	cases := []string{
		"Simon & Garfunkel",
		"AC/DC",
		"Earth, Wind & Fire",
		"Hall & Oates",
	}
	for _, c := range cases {
		got := normalize.SplitArtists(c)
		if len(got) != 1 {
			t.Errorf("%q se partió en %v", c, got)
		}
	}
}

func TestSplitArtistsWithCustomExceptions(t *testing.T) {
	got := normalize.SplitArtistsWith("Los & Amigos; Otro", []string{"Los & Amigos"})
	if len(got) != 2 || got[0] != "Los & Amigos" {
		t.Errorf("got %v", got)
	}
}

func TestParseTrack(t *testing.T) {
	cases := []struct {
		in         string
		num, total int
		ok         bool
	}{
		{"03/12", 3, 12, true},
		{"3", 3, 0, true},
		{"03 of 12", 3, 12, true},
		{"A1", 0, 0, false},
		{"", 0, 0, false},
	}
	for _, c := range cases {
		num, total, ok := normalize.ParseTrack(c.in)
		if num != c.num || total != c.total || ok != c.ok {
			t.Errorf("ParseTrack(%q) = %d,%d,%v", c.in, num, total, ok)
		}
	}
}

func TestParseYear(t *testing.T) {
	if y, ok := normalize.ParseYear("2019-05-17"); !ok || y != 2019 {
		t.Errorf("got %d,%v", y, ok)
	}
	if _, ok := normalize.ParseYear("sin fecha"); ok {
		t.Error("no debería encontrar año")
	}
}

func TestGenre(t *testing.T) {
	cases := map[string]string{
		"17":   "Rock",
		"(17)": "Rock",
		"Rock": "Rock",
		"":     "",
	}
	for in, want := range cases {
		if got := normalize.Genre(in); got != want {
			t.Errorf("Genre(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCleanTitle(t *testing.T) {
	cases := map[string]string{
		"01 - Bohemian Rhapsody (Official Video)": "Bohemian Rhapsody",
		"03_-_Tema.mp3":        "Tema",
		"Canción_[HD]":         "Canción",
		"  Espacios   raros  ": "Espacios raros",
	}
	for in, want := range cases {
		if got := normalize.CleanTitle(in); got != want {
			t.Errorf("CleanTitle(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCleanTagTitleKeepsLeadingNumber(t *testing.T) {
	if got := normalize.CleanTagTitle("200 COPAS"); got != "200 COPAS" {
		t.Errorf("CleanTagTitle = %q", got)
	}
	if got := normalize.CleanTitle("03 - 200 COPAS.mp3"); got != "200 COPAS" {
		t.Errorf("CleanTitle de archivo = %q", got)
	}
}

func TestCleanNameStripsInvisibleChars(t *testing.T) {
	if got := normalize.CleanName("Rap/Hip Hop; \uFEFFLatino"); got != "Rap/Hip Hop; Latino" {
		t.Errorf("CleanName = %q", got)
	}
}

func TestKey(t *testing.T) {
	if got := normalize.Key("Café"); got != "cafe" {
		t.Errorf("Key = %q", got)
	}
	if got := normalize.Key("AC/DC"); got != "ac dc" {
		t.Errorf("Key = %q", got)
	}
}

func TestGenreTable(t *testing.T) {
	if n := normalize.GenreCount(); n < 148 {
		t.Errorf("tabla de géneros demasiado corta: %d", n)
	}
	if normalize.GenreByID(17) != "Rock" {
		t.Errorf("género 17 = %q", normalize.GenreByID(17))
	}
}
