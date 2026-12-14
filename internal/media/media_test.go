package media_test

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/fredyaranmx/musicapp/internal/media"
	"github.com/fredyaranmx/musicapp/internal/testutil"
)

func buildMP3(t *testing.T, frames []testutil.TextFrame, pictures []testutil.Picture) []byte {
	t.Helper()
	tag := testutil.BuildV2(3, frames, pictures, 16)
	return testutil.BuildMP3(tag, 5)
}

func TestAnalyzeBuildsManifest(t *testing.T) {
	data := buildMP3(t, []testutil.TextFrame{
		{ID: "TIT2", Value: "Canción", Encoding: 3},
		{ID: "TPE1", Value: "Artista", Encoding: 3},
		{ID: "TALB", Value: "Álbum", Encoding: 3},
		{ID: "TPE2", Value: "Artista del álbum", Encoding: 3},
		{ID: "TRCK", Value: "3/12", Encoding: 3},
		{ID: "TPOS", Value: "1/2", Encoding: 3},
		{ID: "TYER", Value: "2024", Encoding: 3},
		{ID: "TCON", Value: "Pop", Encoding: 3},
		{ID: "TCOM", Value: "Compositor", Encoding: 3},
	}, []testutil.Picture{{
		MIME: "image/jpeg",
		Type: 3,
		Desc: "portada",
		Data: testutil.JPEG(600, 600),
	}})

	analysis, err := media.Analyze("test.mp3", data)
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}

	sum := sha256.Sum256(data)
	if analysis.Track.SHA256 != hex.EncodeToString(sum[:]) {
		t.Errorf("sha256 = %s", analysis.Track.SHA256)
	}
	if analysis.Track.Size != int64(len(data)) {
		t.Errorf("size = %d", analysis.Track.Size)
	}
	if analysis.Track.Tech.DurationSec < 4.5 || analysis.Track.Tech.DurationSec > 5.5 {
		t.Errorf("duración = %v", analysis.Track.Tech.DurationSec)
	}
	if analysis.Track.Tech.Bitrate == 0 || analysis.Track.Tech.SampleRate == 0 {
		t.Errorf("datos técnicos incompletos: %+v", analysis.Track.Tech)
	}

	tags := analysis.Track.Tags
	if tags.Title != "Canción" || tags.Artist != "Artista" || tags.Album != "Álbum" {
		t.Errorf("tags = %+v", tags)
	}
	if tags.AlbumArtist != "Artista del álbum" || tags.Track != "3/12" || tags.Disc != "1/2" {
		t.Errorf("tags de posición = %+v", tags)
	}
	if tags.Date != "2024" || tags.Genre != "Pop" || tags.Composer != "Compositor" {
		t.Errorf("tags de detalle = %+v", tags)
	}
	if len(tags.Pictures) != 1 || tags.Pictures[0].Size == 0 {
		t.Errorf("pictures = %+v", tags.Pictures)
	}

	if len(analysis.Art) == 0 || analysis.ArtExt != ".jpg" || analysis.ArtMIME != "image/jpeg" {
		t.Errorf("carátula = %d bytes ext=%q mime=%q", len(analysis.Art), analysis.ArtExt, analysis.ArtMIME)
	}
}

func TestAnalyzeRejectsMissingFields(t *testing.T) {
	data := buildMP3(t, []testutil.TextFrame{
		{ID: "TPE1", Value: "Sin título", Encoding: 3},
	}, nil)
	if _, err := media.Analyze("sin-titulo.mp3", data); err == nil ||
		!strings.Contains(err.Error(), "título") {
		t.Fatalf("se esperaba error de título, obtuve %v", err)
	}

	data = buildMP3(t, []testutil.TextFrame{
		{ID: "TIT2", Value: "Sin artista", Encoding: 3},
	}, nil)
	if _, err := media.Analyze("sin-artista.mp3", data); err == nil ||
		!strings.Contains(err.Error(), "artista") {
		t.Fatalf("se esperaba error de artista, obtuve %v", err)
	}
}
