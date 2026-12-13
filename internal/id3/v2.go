package id3

import (
	"encoding/binary"
	"fmt"
	"strings"
)

// synchsafe32 decodifica un entero de 4 bytes con 7 bits útiles por byte.
func synchsafe32(b []byte) int {
	if len(b) < 4 {
		return 0
	}
	return int(b[0]&0x7f)<<21 | int(b[1]&0x7f)<<14 | int(b[2]&0x7f)<<7 | int(b[3]&0x7f)
}

// deunsync aplica la des-unsincronización de ID3v2 (FF 00 -> FF).
func deunsync(b []byte) []byte {
	out := make([]byte, 0, len(b))
	for i := 0; i < len(b); i++ {
		out = append(out, b[i])
		if b[i] == 0xFF && i+1 < len(b) && b[i+1] == 0x00 {
			i++
		}
	}
	return out
}

func validFrameID(id string) bool {
	if len(id) != 3 && len(id) != 4 {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		if (c < 'A' || c > 'Z') && (c < '0' || c > '9') {
			return false
		}
	}
	return true
}

// parseV2 lee la primera etiqueta ID3v2 de data y devuelve la etiqueta, el
// número de bytes consumidos (cabecera + cuerpo + footer) y los problemas.
func parseV2(data []byte) (*Tag, int, []string) {
	var problems []string
	if len(data) < 10 || string(data[:3]) != "ID3" {
		return nil, 0, nil
	}

	major := data[3]
	flags := data[5]
	size := synchsafe32(data[6:10])

	headerLen := 10
	footerLen := 0
	if flags&0x10 != 0 && major >= 4 {
		footerLen = 10
	}
	total := headerLen + size + footerLen
	if total > len(data) {
		problems = append(problems, fmt.Sprintf(
			"etiqueta truncada: declara %d bytes y solo hay %d", size, len(data)-headerLen))
		total = len(data)
	}

	bodyEnd := headerLen + size
	if bodyEnd > len(data) {
		bodyEnd = len(data)
	}
	body := data[headerLen:bodyEnd]
	if flags&0x80 != 0 {
		body = deunsync(body)
	}

	tag := &Tag{TXXX: map[string]string{}}
	switch major {
	case 2:
		tag.Version = VersionV22
	case 3:
		tag.Version = VersionV23
	case 4:
		tag.Version = VersionV24
	default:
		problems = append(problems, fmt.Sprintf("versión ID3v2.%d desconocida", major))
		return nil, total, problems
	}

	pos := 0
	if flags&0x40 != 0 {
		switch {
		case major == 3 && len(body) >= 4:
			ext := int(binary.BigEndian.Uint32(body[:4])) + 4
			if ext > 0 && ext <= len(body) {
				pos = ext
			}
		case major == 4 && len(body) >= 4:
			ext := synchsafe32(body[:4])
			if ext >= 4 && ext <= len(body) {
				pos = ext
			}
		}
	}

	frameCount := 0
	for pos < len(body) {
		if major == 2 {
			if pos+6 > len(body) {
				break
			}
			id := string(body[pos : pos+3])
			if !validFrameID(id) {
				break // padding
			}
			fsize := int(body[pos+3])<<16 | int(body[pos+4])<<8 | int(body[pos+5])
			pos += 6
			if fsize <= 0 || pos+fsize > len(body) {
				problems = append(problems, fmt.Sprintf("frame %s con tamaño inválido (%d)", id, fsize))
				break
			}
			tag.handleFrame(id, body[pos:pos+fsize], &problems)
			pos += fsize
			frameCount++
			continue
		}

		if pos+10 > len(body) {
			break
		}
		id := string(body[pos : pos+4])
		if !validFrameID(id) {
			break // padding
		}

		rawSize := body[pos+4 : pos+8]
		fsize := int(binary.BigEndian.Uint32(rawSize))
		ss := synchsafe32(rawSize)
		remaining := len(body) - pos - 10

		if major == 4 {
			// v2.4 usa tamaño synchsafe. Algunos escritores usan entero plano;
			// si el synchsafe cabe y el plano no, preferimos el que quepa.
			if ss <= remaining {
				fsize = ss
			}
		} else if fsize > remaining && ss <= remaining {
			// v2.3 escrito erróneamente con tamaño synchsafe.
			fsize = ss
			problems = append(problems, fmt.Sprintf("frame %s con tamaño synchsafe en v2.3", id))
		}

		formatFlags := body[pos+9]
		pos += 10

		skip := 0
		compressed := false
		encrypted := false
		perFrameUnsync := false
		if major == 3 {
			compressed = formatFlags&0x80 != 0
			encrypted = formatFlags&0x40 != 0
			if formatFlags&0x20 != 0 {
				skip++
			}
		} else {
			if formatFlags&0x40 != 0 {
				skip++
			}
			compressed = formatFlags&0x08 != 0
			encrypted = formatFlags&0x04 != 0
			perFrameUnsync = formatFlags&0x02 != 0
			if formatFlags&0x01 != 0 {
				skip += 4
			}
		}

		if fsize < skip || pos+fsize > len(body) {
			problems = append(problems, fmt.Sprintf("frame %s fuera de rango (%d bytes)", id, fsize))
			break
		}
		payload := body[pos+skip : pos+fsize]
		pos += fsize
		frameCount++

		if compressed || encrypted {
			problems = append(problems, fmt.Sprintf("frame %s comprimido o cifrado: omitido", id))
			tag.Frames = append(tag.Frames, Frame{ID: id, Size: len(payload), Binary: true})
			continue
		}
		if perFrameUnsync {
			payload = deunsync(payload)
		}
		tag.handleFrame(id, payload, &problems)
	}

	if frameCount == 0 {
		problems = append(problems, "etiqueta sin frames legibles")
	}
	return tag, total, problems
}

// handleFrame mapea un frame a los campos canónicos de la etiqueta.
func (t *Tag) handleFrame(id string, payload []byte, problems *[]string) {
	if len(payload) == 0 {
		return
	}
	switch id {
	case "APIC", "PIC":
		if pic, ok := parsePicture(id, payload); ok {
			t.Pictures = append(t.Pictures, pic)
		}
		t.Frames = append(t.Frames, Frame{ID: id, Size: len(payload), Binary: true})
		return
	case "TXXX", "TXX":
		key, val := parseUserText(payload)
		if key != "" {
			t.TXXX[strings.ToUpper(strings.TrimSpace(key))] = val
		}
		t.Frames = append(t.Frames, Frame{ID: id, Size: len(payload)})
		return
	case "COMM", "COM":
		if c := parseComment(payload); c != "" {
			t.setField("comment", c)
		}
		t.Frames = append(t.Frames, Frame{ID: id, Size: len(payload)})
		return
	}

	value, enc, problem := decodeText(payload)
	if problem != "" {
		*problems = append(*problems, fmt.Sprintf("frame %s: %s (%s)", id, problem, enc))
	}
	t.Frames = append(t.Frames, Frame{ID: id, Size: len(payload)})
	if value == "" {
		return
	}

	switch id {
	// ID3v2.2
	case "TT2":
		t.setField("title", value)
	case "TP1":
		t.setField("artist", value)
	case "TP2":
		t.setField("album_artist", value)
	case "TAL":
		t.setField("album", value)
	case "TYE":
		t.setField("date", value)
	case "TCO":
		t.setField("genre", value)
	case "TCM":
		t.setField("composer", value)
	case "TPB":
		t.setField("label", value)
	case "TRK":
		t.setField("track", value)
	case "TPA":
		t.setField("disc", value)

	// ID3v2.3 / 2.4
	case "TIT2":
		t.setField("title", value)
	case "TPE1":
		t.setField("artist", value)
	case "TPE2":
		t.setField("album_artist", value)
	case "TALB":
		t.setField("album", value)
	case "TYER", "TDRC", "TDAT", "TORY":
		t.setField("date", value)
	case "TCON":
		t.setField("genre", value)
	case "TCOM":
		t.setField("composer", value)
	case "TPUB":
		t.setField("label", value)
	case "TRCK":
		t.setField("track", value)
	case "TPOS":
		t.setField("disc", value)
	}
}

// setField conserva el primer valor no vacío: el primer frame gana.
func (t *Tag) setField(field, value string) {
	value = strings.TrimSpace(value)
	if value == "" {
		return
	}
	switch field {
	case "title":
		if t.Title == "" {
			t.Title = value
		}
	case "artist":
		if t.Artist == "" {
			t.Artist = value
		}
	case "album_artist":
		if t.AlbumArtist == "" {
			t.AlbumArtist = value
		}
	case "album":
		if t.Album == "" {
			t.Album = value
		}
	case "date":
		if t.Date == "" {
			t.Date = value
		}
	case "genre":
		if t.Genre == "" {
			t.Genre = value
		}
	case "composer":
		if t.Composer == "" {
			t.Composer = value
		}
	case "label":
		if t.Label == "" {
			t.Label = value
		}
	case "track":
		if t.Track == "" {
			t.Track = value
		}
	case "disc":
		if t.Disc == "" {
			t.Disc = value
		}
	case "comment":
		if t.Comment == "" {
			t.Comment = value
		}
	}
}

func parseUserText(payload []byte) (string, string) {
	if len(payload) < 2 {
		return "", ""
	}
	enc := payload[0]
	desc, consumed := decodeTerminated(payload[1:], enc)
	if consumed > len(payload)-1 {
		return "", ""
	}
	value, _, _ := decodeText(append([]byte{enc}, payload[1+consumed:]...))
	return desc, value
}

func parseComment(payload []byte) string {
	if len(payload) < 4 {
		return ""
	}
	enc := payload[0]
	// 3 bytes de idioma
	desc, consumed := decodeTerminated(payload[4:], enc)
	_ = desc
	rest := payload[4+consumed:]
	if len(rest) == 0 {
		return ""
	}
	value, _, _ := decodeText(append([]byte{enc}, rest...))
	return value
}
