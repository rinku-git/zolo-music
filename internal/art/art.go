// Package art detecta el formato real de una imagen incrustada y sus
// dimensiones, sin depender del MIME declarado en la etiqueta ID3.
package art

import "encoding/binary"

// Info describe una imagen detectada.
type Info struct {
	Format string `json:"format"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// Detect identifica el formato por magic bytes y extrae las dimensiones.
func Detect(data []byte) Info {
	switch {
	case len(data) >= 24 && string(data[:8]) == "\x89PNG\r\n\x1a\n":
		return Info{
			Format: "png",
			Width:  int(binary.BigEndian.Uint32(data[16:20])),
			Height: int(binary.BigEndian.Uint32(data[20:24])),
		}
	case len(data) >= 3 && data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF:
		w, h := jpegSize(data)
		return Info{Format: "jpeg", Width: w, Height: h}
	case len(data) >= 10 && (string(data[:6]) == "GIF87a" || string(data[:6]) == "GIF89a"):
		return Info{
			Format: "gif",
			Width:  int(binary.LittleEndian.Uint16(data[6:8])),
			Height: int(binary.LittleEndian.Uint16(data[8:10])),
		}
	case len(data) >= 30 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		w, h := webpSize(data)
		return Info{Format: "webp", Width: w, Height: h}
	default:
		return Info{Format: "unknown"}
	}
}

func jpegSize(data []byte) (int, int) {
	for i := 2; i+9 < len(data); {
		if data[i] != 0xFF {
			i++
			continue
		}
		marker := data[i+1]
		// Marcadores sin longitud.
		if marker == 0xD8 || marker == 0xD9 || (marker >= 0xD0 && marker <= 0xD7) {
			i += 2
			continue
		}
		if i+3 >= len(data) {
			break
		}
		segLen := int(binary.BigEndian.Uint16(data[i+2 : i+4]))
		if segLen < 2 {
			break
		}
		if isSOF(marker) && i+9 < len(data) {
			h := int(binary.BigEndian.Uint16(data[i+5 : i+7]))
			w := int(binary.BigEndian.Uint16(data[i+7 : i+9]))
			return w, h
		}
		i += 2 + segLen
	}
	return 0, 0
}

func isSOF(marker byte) bool {
	switch marker {
	case 0xC0, 0xC1, 0xC2, 0xC3, 0xC5, 0xC6, 0xC7, 0xC9, 0xCA, 0xCB, 0xCD, 0xCE, 0xCF:
		return true
	}
	return false
}

func webpSize(data []byte) (int, int) {
	switch string(data[12:16]) {
	case "VP8 ":
		if len(data) >= 30 {
			w := int(binary.LittleEndian.Uint16(data[26:28]) & 0x3FFF)
			h := int(binary.LittleEndian.Uint16(data[28:30]) & 0x3FFF)
			return w, h
		}
	case "VP8L":
		if len(data) >= 25 {
			bits := binary.LittleEndian.Uint32(data[21:25])
			return int(bits&0x3FFF) + 1, int((bits>>14)&0x3FFF) + 1
		}
	case "VP8X":
		if len(data) >= 30 {
			w := int(data[24]) | int(data[25])<<8 | int(data[26])<<16
			h := int(data[27]) | int(data[28])<<8 | int(data[29])<<16
			return w + 1, h + 1
		}
	}
	return 0, 0
}
