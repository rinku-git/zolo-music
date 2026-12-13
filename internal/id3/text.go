package id3

import (
	"encoding/binary"
	"fmt"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// decodeText decodifica un frame de texto completo (primer byte = encoding).
func decodeText(payload []byte) (text, enc, problem string) {
	if len(payload) == 0 {
		return "", "", ""
	}
	text, problem = decodeWithEnc(payload[1:], payload[0])
	return text, encodingName(payload[0]), problem
}

// decodeWithEnc decodifica bytes de texto según el byte de encoding ID3.
func decodeWithEnc(raw []byte, encByte byte) (string, string) {
	var s, problem string
	switch encByte {
	case 0:
		// ISO-8859-1 "oficial", pero muchísimos escritores meten UTF-8.
		if utf8.Valid(raw) && hasMultibyte(raw) {
			s = string(raw)
			problem = "utf8_en_latin1"
		} else {
			s = decodeLatin1(raw)
		}
	case 1:
		s = decodeUTF16(raw)
	case 2:
		s = decodeUTF16BE(raw)
	case 3:
		if utf8.Valid(raw) {
			s = string(raw)
		} else {
			s = decodeLatin1(raw)
			problem = "utf8_invalido"
		}
	default:
		s = decodeLatin1(raw)
		problem = fmt.Sprintf("encoding_desconocido(%d)", encByte)
	}
	s = strings.TrimRight(s, "\x00")
	s = strings.ReplaceAll(s, "\x00", "; ")
	s = strings.TrimSpace(s)
	if fixed, ok := RepairMojibake(s); ok {
		s = fixed
		problem = joinProblem(problem, "mojibake_reparado")
	}
	return s, problem
}

func encodingName(b byte) string {
	switch b {
	case 0:
		return "latin1"
	case 1:
		return "utf16"
	case 2:
		return "utf16be"
	case 3:
		return "utf8"
	default:
		return fmt.Sprintf("byte%d", b)
	}
}

func decodeLatin1(b []byte) string {
	runes := make([]rune, 0, len(b))
	for _, c := range b {
		runes = append(runes, rune(c))
	}
	return string(runes)
}

func hasMultibyte(b []byte) bool {
	for _, c := range b {
		if c >= 0x80 {
			return true
		}
	}
	return false
}

// decodeUTF16 decodifica UTF-16 detectando BOM y, si no hay, el orden de bytes
// por la posición de los ceros de los caracteres ASCII.
func decodeUTF16(b []byte) string {
	if len(b) < 2 {
		return ""
	}
	if b[0] == 0xFE && b[1] == 0xFF {
		return decodeUTF16BE(b[2:])
	}
	if b[0] == 0xFF && b[1] == 0xFE {
		return decodeUTF16LE(b[2:])
	}
	evenZeros, oddZeros := 0, 0
	for i, c := range b {
		if c == 0 {
			if i%2 == 0 {
				evenZeros++
			} else {
				oddZeros++
			}
		}
	}
	if evenZeros > oddZeros {
		return decodeUTF16BE(b)
	}
	return decodeUTF16LE(b)
}

func decodeUTF16BE(b []byte) string {
	if len(b)%2 == 1 {
		b = b[:len(b)-1]
	}
	u := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		u = append(u, binary.BigEndian.Uint16(b[i:i+2]))
	}
	return string(utf16.Decode(u))
}

func decodeUTF16LE(b []byte) string {
	if len(b)%2 == 1 {
		b = b[:len(b)-1]
	}
	u := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		u = append(u, binary.LittleEndian.Uint16(b[i:i+2]))
	}
	return string(utf16.Decode(u))
}

// decodeTerminated lee una cadena terminada en NUL respetando el encoding.
// Devuelve el texto y los bytes consumidos (incluido el terminador).
func decodeTerminated(b []byte, encByte byte) (string, int) {
	if encByte == 1 || encByte == 2 {
		for i := 0; i+1 < len(b); i += 2 {
			if b[i] == 0 && b[i+1] == 0 {
				s, _ := decodeWithEnc(b[:i], encByte)
				return s, i + 2
			}
		}
		s, _ := decodeWithEnc(b, encByte)
		return s, len(b)
	}
	for i := 0; i < len(b); i++ {
		if b[i] == 0 {
			s, _ := decodeWithEnc(b[:i], encByte)
			return s, i + 1
		}
	}
	s, _ := decodeWithEnc(b, encByte)
	return s, len(b)
}

// RepairMojibake intenta deshacer la doble decodificación UTF-8/CP1252.
// El caso típico es "Ã©" -> "é". Solo devuelve true si el resultado parece
// menos corrupto que la entrada.
func RepairMojibake(s string) (string, bool) {
	current := s
	repaired := false
	for i := 0; i < 2; i++ {
		bytes, ok := textToCP1252Bytes(current)
		if !ok {
			break
		}
		if !utf8.Valid(bytes) {
			break
		}
		candidate := string(bytes)
		if suspiciousScore(candidate) >= suspiciousScore(current) {
			break
		}
		current = candidate
		repaired = true
	}
	return current, repaired
}

// textToCP1252Bytes revierte una cadena Unicode a los bytes CP1252/Latin-1 que
// la produjeron. Falla si aparece algún carácter fuera de esa tabla.
func textToCP1252Bytes(s string) ([]byte, bool) {
	out := make([]byte, 0, len(s))
	for _, r := range s {
		if r <= 0xFF {
			out = append(out, byte(r))
			continue
		}
		if b, ok := cp1252Reverse[r]; ok {
			out = append(out, b)
			continue
		}
		return nil, false
	}
	return out, true
}

var cp1252Reverse = map[rune]byte{
	'€': 0x80, '‚': 0x82, 'ƒ': 0x83, '„': 0x84, '…': 0x85, '†': 0x86,
	'‡': 0x87, 'ˆ': 0x88, '‰': 0x89, 'Š': 0x8A, '‹': 0x8B, 'Œ': 0x8C,
	'Ž': 0x8E, '‘': 0x91, '’': 0x92, '“': 0x93, '”': 0x94, '•': 0x95,
	'–': 0x96, '—': 0x97, '˜': 0x98, '™': 0x99, 'š': 0x9A, '›': 0x9B,
	'œ': 0x9C, 'ž': 0x9E, 'Ÿ': 0x9F,
}

func suspiciousScore(s string) int {
	score := 0
	for _, r := range s {
		switch r {
		case 'Ã', 'Â', 'â', 'ƒ', '„':
			score++
		}
	}
	return score
}

func joinProblem(a, b string) string {
	if a == "" {
		return b
	}
	if b == "" {
		return a
	}
	return a + "," + b
}
