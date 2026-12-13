package id3

import (
	"bytes"
	"strings"
)

// parsePicture decodifica un frame APIC (v2.3/2.4) o PIC (v2.2).
func parsePicture(id string, payload []byte) (Picture, bool) {
	if len(payload) < 2 {
		return Picture{}, false
	}
	enc := payload[0]
	rest := payload[1:]

	var mime string
	if id == "PIC" {
		if len(rest) < 3 {
			return Picture{}, false
		}
		format := strings.ToUpper(string(rest[:3]))
		switch format {
		case "JPG", "JPEG":
			mime = "image/jpeg"
		case "PNG":
			mime = "image/png"
		default:
			mime = "image/" + strings.ToLower(format)
		}
		rest = rest[3:]
	} else {
		z := bytes.IndexByte(rest, 0)
		if z < 0 {
			return Picture{}, false
		}
		mime = string(rest[:z])
		rest = rest[z+1:]
		if mime == "" {
			mime = "image/unknown"
		}
	}

	if len(rest) < 1 {
		return Picture{}, false
	}
	ptype := rest[0]
	rest = rest[1:]

	desc, consumed := decodeTerminated(rest, enc)
	if consumed > len(rest) {
		return Picture{}, false
	}
	rest = rest[consumed:]
	if len(rest) == 0 {
		return Picture{}, false
	}
	return Picture{
		MIME:        mime,
		Type:        ptype,
		Description: desc,
		Data:        rest,
	}, true
}
