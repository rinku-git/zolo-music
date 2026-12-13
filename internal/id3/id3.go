// Package id3 lee etiquetas MP3 (ID3v1 e ID3v2.2/2.3/2.4) e información técnica
// del flujo de audio.
//
// El parser es deliberadamente tolerante: el objetivo es sobrevivir a
// etiquetas escritas por decenas de programas distintos a lo largo de 25 años,
// no validar el estándar. Los problemas encontrados se reportan en
// Result.Problems en vez de abortar la lectura.
package id3

import (
	"os"
	"strconv"
	"strings"
)

// Version identifica la versión de la etiqueta leída.
type Version string

const (
	VersionV1  Version = "1.0"
	VersionV22 Version = "2.2.0"
	VersionV23 Version = "2.3.0"
	VersionV24 Version = "2.4.0"
)

// Frame es un frame ID3v2 tal como aparece en el archivo.
type Frame struct {
	ID     string `json:"id"`
	Size   int    `json:"size"`
	Binary bool   `json:"binary,omitempty"`
}

// Picture es una imagen incrustada (APIC en v2.3/2.4, PIC en v2.2).
type Picture struct {
	MIME        string `json:"mime"`
	Type        byte   `json:"type"`
	Description string `json:"description,omitempty"`
	Data        []byte `json:"-"`
}

// Tag contiene los campos canónicos ya decodificados de una etiqueta.
type Tag struct {
	Version     Version           `json:"version"`
	Title       string            `json:"title,omitempty"`
	Artist      string            `json:"artist,omitempty"`
	AlbumArtist string            `json:"album_artist,omitempty"`
	Album       string            `json:"album,omitempty"`
	Date        string            `json:"date,omitempty"`
	Genre       string            `json:"genre,omitempty"`
	Composer    string            `json:"composer,omitempty"`
	Label       string            `json:"label,omitempty"`
	Track       string            `json:"track,omitempty"`
	Disc        string            `json:"disc,omitempty"`
	Comment     string            `json:"comment,omitempty"`
	TXXX        map[string]string `json:"txxx,omitempty"`
	Pictures    []Picture         `json:"pictures,omitempty"`
	Frames      []Frame           `json:"frames,omitempty"`
}

// AudioInfo describe el primer frame MPEG encontrado y estima la duración.
type AudioInfo struct {
	Present       bool    `json:"present"`
	MPEGVersion   string  `json:"mpeg_version,omitempty"`
	Layer         string  `json:"layer,omitempty"`
	Bitrate       int     `json:"bitrate_kbps,omitempty"`
	SampleRate    int     `json:"sample_rate,omitempty"`
	Channels      int     `json:"channels,omitempty"`
	VBR           bool    `json:"vbr"`
	DurationSec   float64 `json:"duration_sec,omitempty"`
	DurationExact bool    `json:"duration_exact"`
	AudioOffset   int64   `json:"audio_offset"`
}

// Result es el resultado completo de leer un archivo.
type Result struct {
	Path     string    `json:"path"`
	Size     int64     `json:"size"`
	Tag      *Tag      `json:"tag,omitempty"`
	V1       *Tag      `json:"v1,omitempty"`
	Audio    AudioInfo `json:"audio"`
	Problems []string  `json:"problems,omitempty"`
}

// ReadFile lee y analiza un archivo MP3.
func ReadFile(path string) (*Result, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(path, data), nil
}

// Parse analiza un archivo MP3 ya cargado en memoria.
func Parse(path string, data []byte) *Result {
	r := &Result{Path: path, Size: int64(len(data))}
	if r.Size == 0 {
		r.Problems = append(r.Problems, "archivo vacío")
		return r
	}

	audioStart := 0
	if len(data) >= 10 && string(data[:3]) == "ID3" {
		tag, consumed, problems := parseV2(data)
		r.Tag = tag
		r.Problems = append(r.Problems, problems...)
		if consumed > 0 && consumed <= len(data) {
			audioStart = consumed
		}
		// Algunos archivos (o editores) concatenan más de una etiqueta ID3v2.
		for audioStart+10 <= len(data) && string(data[audioStart:audioStart+3]) == "ID3" {
			_, consumed, _ := parseV2(data[audioStart:])
			if consumed <= 0 {
				break
			}
			r.Problems = append(r.Problems, "etiqueta ID3v2 concatenada")
			audioStart += consumed
		}
	}

	r.Audio = parseAudio(data, audioStart)

	if len(data) >= 128 {
		if v1 := parseV1(data[len(data)-128:]); v1 != nil {
			r.V1 = v1
		}
	}
	return r
}

// MergedTag devuelve la etiqueta efectiva: v2 con huecos rellenados desde v1.
func (r *Result) MergedTag() *Tag {
	if r.Tag == nil && r.V1 == nil {
		return nil
	}
	if r.Tag == nil {
		return r.V1
	}
	if r.V1 == nil {
		return r.Tag
	}
	merged := *r.Tag
	fill := func(dst *string, src string) {
		if strings.TrimSpace(*dst) == "" {
			*dst = src
		}
	}
	fill(&merged.Title, r.V1.Title)
	fill(&merged.Artist, r.V1.Artist)
	fill(&merged.Album, r.V1.Album)
	fill(&merged.Date, r.V1.Date)
	fill(&merged.Genre, r.V1.Genre)
	fill(&merged.Track, r.V1.Track)
	fill(&merged.Comment, r.V1.Comment)
	return &merged
}

// VersionLabel devuelve una etiqueta legible de las versiones presentes.
func (r *Result) VersionLabel() string {
	var parts []string
	if r.Tag != nil {
		parts = append(parts, string(r.Tag.Version))
	}
	if r.V1 != nil {
		parts = append(parts, string(VersionV1))
	}
	if len(parts) == 0 {
		return "sin tag"
	}
	return strings.Join(parts, "+")
}

func parseV1(b []byte) *Tag {
	if len(b) < 128 || string(b[:3]) != "TAG" {
		return nil
	}
	field := func(off, n int) string {
		raw := b[off : off+n]
		raw = trimBytes(raw, 0x00, ' ')
		s := strings.TrimSpace(decodeLatin1(raw))
		if fixed, ok := RepairMojibake(s); ok {
			s = fixed
		}
		return s
	}
	t := &Tag{
		Version: VersionV1,
		Title:   field(3, 30),
		Artist:  field(33, 30),
		Album:   field(63, 30),
		Date:    field(93, 4),
	}
	// ID3v1.1: el byte 125 es cero y el 126 contiene el número de pista.
	if b[125] == 0 && b[126] != 0 {
		t.Comment = field(97, 28)
		t.Track = strconv.Itoa(int(b[126]))
	} else {
		t.Comment = field(97, 30)
	}
	if g := b[127]; g != 255 {
		t.Genre = strconv.Itoa(int(g))
	}
	return t
}

func trimBytes(b []byte, cut ...byte) []byte {
	start, end := 0, len(b)
	for start < end && contains(cut, b[start]) {
		start++
	}
	for end > start && contains(cut, b[end-1]) {
		end--
	}
	return b[start:end]
}

func contains(set []byte, v byte) bool {
	for _, s := range set {
		if s == v {
			return true
		}
	}
	return false
}
