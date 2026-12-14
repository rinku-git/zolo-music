// Package media lee un MP3 y construye el manifiesto de ingesta (etiquetas,
// datos técnicos y carátula). Lo comparten el sincronizador local y la API,
// que analiza los archivos subidos desde el panel.
package media

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"

	"github.com/fredyaranmx/musicapp/internal/art"
	"github.com/fredyaranmx/musicapp/internal/id3"
	"github.com/fredyaranmx/musicapp/pkg/manifest"
)

// Analysis es el resultado de leer un MP3 una sola vez.
type Analysis struct {
	Track   manifest.Track
	Audio   []byte
	Art     []byte
	ArtExt  string
	ArtMIME string
}

// Analyze decodifica las etiquetas ID3, los datos técnicos y la carátula de un
// MP3. name solo se usa como ruta descriptiva en el manifiesto.
func Analyze(name string, data []byte) (Analysis, error) {
	res := id3.Parse(name, data)
	tag := res.MergedTag()

	tags := manifest.Tags{Version: res.VersionLabel()}
	if tag != nil {
		artist := tag.Artist
		if strings.TrimSpace(artist) == "" {
			artist = tag.AlbumArtist
		}
		tags.Title = tag.Title
		tags.Artist = artist
		tags.AlbumArtist = tag.AlbumArtist
		tags.Album = tag.Album
		tags.Date = tag.Date
		tags.Genre = tag.Genre
		tags.Composer = tag.Composer
		tags.Label = tag.Label
		tags.Track = tag.Track
		tags.Disc = tag.Disc
		tags.Comment = tag.Comment
		tags.TXXX = tag.TXXX
		tags.Problems = res.Problems
		for _, p := range tag.Pictures {
			tags.Pictures = append(tags.Pictures, manifest.Picture{
				MIME:        p.MIME,
				Type:        p.Type,
				Description: p.Description,
				Size:        len(p.Data),
			})
		}
	} else {
		tags.Problems = res.Problems
	}

	if strings.TrimSpace(tags.Title) == "" {
		return Analysis{}, errors.New("la etiqueta no tiene título")
	}
	if strings.TrimSpace(tags.Artist) == "" {
		return Analysis{}, errors.New("la etiqueta no tiene artista")
	}

	sum := sha256.Sum256(data)
	track := manifest.Track{
		SHA256: hex.EncodeToString(sum[:]),
		Path:   name,
		Size:   int64(len(data)),
		Tech: manifest.Tech{
			DurationSec: res.Audio.DurationSec,
			Bitrate:     res.Audio.Bitrate,
			SampleRate:  res.Audio.SampleRate,
			Channels:    res.Audio.Channels,
			VBR:         res.Audio.VBR,
		},
		Tags: tags,
	}

	var artData []byte
	var artExt, artMIME string
	if tag != nil {
		artData, artExt, artMIME = pickArt(tag.Pictures)
	}
	return Analysis{Track: track, Audio: data, Art: artData, ArtExt: artExt, ArtMIME: artMIME}, nil
}

// pickArt elige la carátula frontal de mayor tamaño, ignorando imágenes
// diminutas, gigantes o con formato no soportado.
func pickArt(pics []id3.Picture) (data []byte, ext, mime string) {
	best := -1
	for _, p := range pics {
		if len(p.Data) < 512 || len(p.Data) > 10<<20 {
			continue
		}
		info := art.Detect(p.Data)
		var e, m string
		switch info.Format {
		case "jpeg":
			e, m = ".jpg", "image/jpeg"
		case "png":
			e, m = ".png", "image/png"
		case "webp":
			e, m = ".webp", "image/webp"
		default:
			continue
		}
		if info.Width < 300 || info.Height < 300 {
			continue
		}
		score := len(p.Data)
		if p.Type == 3 { // front cover
			score += 1 << 30
		}
		if score > best {
			best = score
			data, ext, mime = p.Data, e, m
		}
	}
	return data, ext, mime
}
