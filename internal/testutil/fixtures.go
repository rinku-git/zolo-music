// Package testutil construye archivos MP3 sintéticos con etiquetas buenas y
// deliberadamente rotas. Se usa en tests y en cmd/fixtures.
package testutil

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"strings"
	"unicode/utf16"
)

// TextFrame describe un frame de texto ID3v2.
type TextFrame struct {
	ID       string
	Value    string
	Encoding byte   // 0=latin1, 1=utf16+BOM, 2=utf16BE, 3=utf8
	Payload  []byte // si no es nil, se usa tal cual (incluye el byte de encoding)
}

// Picture describe una imagen incrustada.
type Picture struct {
	MIME string
	Type byte
	Desc string
	Data []byte
}

// BuildV2 construye una etiqueta ID3v2 completa (major 2, 3 o 4).
func BuildV2(major byte, frames []TextFrame, pictures []Picture, padding int) []byte {
	var body bytes.Buffer

	for _, f := range frames {
		payload := f.Payload
		if payload == nil {
			payload = append([]byte{f.Encoding}, encodeText(f.Value, f.Encoding)...)
		}
		writeFrame(&body, major, f.ID, payload)
	}
	for _, p := range pictures {
		payload := encodePicture(major, p)
		id := "APIC"
		if major == 2 {
			id = "PIC"
		}
		writeFrame(&body, major, id, payload)
	}
	body.Write(make([]byte, padding))

	var out bytes.Buffer
	out.WriteString("ID3")
	out.WriteByte(major)
	out.WriteByte(0)
	out.WriteByte(0) // flags
	out.Write(encodeSynchsafe(body.Len()))
	out.Write(body.Bytes())
	return out.Bytes()
}

func writeFrame(w *bytes.Buffer, major byte, id string, payload []byte) {
	if major == 2 {
		if len(id) != 3 {
			id = id[:3]
		}
		w.WriteString(id)
		w.WriteByte(byte(len(payload) >> 16))
		w.WriteByte(byte(len(payload) >> 8))
		w.WriteByte(byte(len(payload)))
		w.Write(payload)
		return
	}
	if len(id) != 4 {
		id = (id + "    ")[:4]
	}
	w.WriteString(id)
	if major == 4 {
		w.Write(encodeSynchsafe(len(payload)))
	} else {
		var size [4]byte
		binary.BigEndian.PutUint32(size[:], uint32(len(payload)))
		w.Write(size[:])
	}
	w.Write([]byte{0, 0}) // flags
	w.Write(payload)
}

func encodePicture(major byte, p Picture) []byte {
	var b bytes.Buffer
	b.WriteByte(0) // encoding latin1 para mime/desc
	if major == 2 {
		format := "JPG"
		if strings.Contains(p.MIME, "png") {
			format = "PNG"
		}
		b.WriteString(format)
	} else {
		b.WriteString(p.MIME)
		b.WriteByte(0)
	}
	b.WriteByte(p.Type)
	b.WriteString(p.Desc)
	b.WriteByte(0)
	b.Write(p.Data)
	return b.Bytes()
}

func encodeText(value string, enc byte) []byte {
	switch enc {
	case 1:
		var b bytes.Buffer
		b.Write([]byte{0xFF, 0xFE}) // BOM little-endian
		for _, u := range utf16.Encode([]rune(value)) {
			var pair [2]byte
			binary.LittleEndian.PutUint16(pair[:], u)
			b.Write(pair[:])
		}
		return b.Bytes()
	case 2:
		var b bytes.Buffer
		for _, u := range utf16.Encode([]rune(value)) {
			var pair [2]byte
			binary.BigEndian.PutUint16(pair[:], u)
			b.Write(pair[:])
		}
		return b.Bytes()
	case 3:
		return []byte(value)
	default:
		out := make([]byte, 0, len(value))
		for _, r := range value {
			if r > 0xFF {
				r = '?'
			}
			out = append(out, byte(r))
		}
		return out
	}
}

func encodeSynchsafe(n int) []byte {
	return []byte{
		byte((n >> 21) & 0x7F),
		byte((n >> 14) & 0x7F),
		byte((n >> 7) & 0x7F),
		byte(n & 0x7F),
	}
}

// BuildV1 construye una etiqueta ID3v1 de 128 bytes.
func BuildV1(title, artist, album, year, comment string, track int, genre byte) []byte {
	b := bytes.Repeat([]byte{' '}, 128)
	copy(b[0:3], "TAG")
	copyFixed(b[3:33], title)
	copyFixed(b[33:63], artist)
	copyFixed(b[63:93], album)
	copyFixed(b[93:97], year)
	copyFixed(b[97:125], comment)
	b[125] = 0
	if track > 0 {
		b[126] = byte(track)
	}
	b[127] = genre
	return b
}

func copyFixed(dst []byte, src string) {
	n := 0
	for _, r := range src {
		if n >= len(dst) {
			break
		}
		if r > 0xFF {
			r = '?'
		}
		dst[n] = byte(r) // ID3v1 es Latin-1
		n++
	}
	for i := n; i < len(dst); i++ {
		dst[i] = 0
	}
}

// BuildMP3 genera audio MPEG-1 Layer III CBR 128 kbps / 44.1 kHz estéreo.
func BuildMP3(prefix []byte, seconds float64) []byte {
	const (
		bitrate    = 128000
		sampleRate = 44100
		frameLen   = 144 * bitrate / sampleRate // 417
		samples    = 1152
	)
	frames := int(seconds * sampleRate / samples)
	if frames < 1 {
		frames = 1
	}
	out := make([]byte, 0, len(prefix)+frames*frameLen)
	out = append(out, prefix...)
	for i := 0; i < frames; i++ {
		out = append(out, 0xFF, 0xFB, 0x90, 0x00)
		out = append(out, make([]byte, frameLen-4)...)
	}
	return out
}

// PNG genera una imagen PNG sólida del tamaño indicado.
func PNG(width, height int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x % 256), G: uint8(y % 256), B: 120, A: 255})
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}

// JPEG genera una imagen JPEG sólida del tamaño indicado.
func JPEG(width, height int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, color.RGBA{R: 40, G: uint8(y % 256), B: uint8(x % 256), A: 255})
		}
	}
	var b bytes.Buffer
	_ = jpeg.Encode(&b, img, &jpeg.Options{Quality: 85})
	return b.Bytes()
}
