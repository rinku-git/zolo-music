package id3

import (
	"encoding/binary"
	"math"
)

type frameHeader struct {
	versionID    byte
	layerID      byte
	bitrate      int // kbps
	sampleRate   int // Hz
	padding      int
	channelMode  byte
	length       int // bytes del frame
	samplesFrame int
}

var (
	bitratesV1 = [16]int{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 0}
	bitratesV2 = [16]int{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160, 0}

	sampleRatesV1 = [3]int{44100, 48000, 32000}
	sampleRatesV2 = [3]int{22050, 24000, 16000}
	sampleRatesV3 = [3]int{11025, 12000, 8000}
)

// parseFrameHeader valida y decodifica una cabecera MPEG de 4 bytes.
func parseFrameHeader(b []byte) (frameHeader, bool) {
	var h frameHeader
	if len(b) < 4 || b[0] != 0xFF || b[1]&0xE0 != 0xE0 {
		return h, false
	}

	h.versionID = (b[1] >> 3) & 0x03 // 0=2.5, 1=reservado, 2=MPEG2, 3=MPEG1
	h.layerID = (b[1] >> 1) & 0x03   // 0=reservado, 1=III, 2=II, 3=I
	bitrateIdx := int(b[2] >> 4)
	sampleIdx := (b[2] >> 2) & 0x03
	h.padding = int((b[2] >> 1) & 0x01)
	h.channelMode = (b[3] >> 6) & 0x03

	if h.versionID == 1 || h.layerID == 0 || bitrateIdx == 0 || bitrateIdx == 15 || sampleIdx == 3 {
		return h, false
	}

	switch h.versionID {
	case 3:
		h.bitrate = bitratesV1[bitrateIdx]
		h.sampleRate = sampleRatesV1[sampleIdx]
	case 2:
		h.bitrate = bitratesV2[bitrateIdx]
		h.sampleRate = sampleRatesV2[sampleIdx]
	default: // 2.5
		h.bitrate = bitratesV2[bitrateIdx]
		h.sampleRate = sampleRatesV3[sampleIdx]
	}
	if h.bitrate == 0 || h.sampleRate == 0 {
		return h, false
	}

	switch h.layerID {
	case 3: // Layer I
		h.samplesFrame = 384
		h.length = (12*h.bitrate*1000/h.sampleRate + h.padding) * 4
	case 2: // Layer II
		h.samplesFrame = 1152
		h.length = 144*h.bitrate*1000/h.sampleRate + h.padding
	default: // Layer III
		h.samplesFrame = 1152
		if h.versionID != 3 {
			h.samplesFrame = 576
			h.length = 72*h.bitrate*1000/h.sampleRate + h.padding
		} else {
			h.length = 144*h.bitrate*1000/h.sampleRate + h.padding
		}
	}
	if h.length < 4 {
		return h, false
	}
	return h, true
}

func (h frameHeader) versionLabel() string {
	switch h.versionID {
	case 3:
		return "1"
	case 2:
		return "2"
	default:
		return "2.5"
	}
}

func (h frameHeader) layerLabel() string {
	switch h.layerID {
	case 3:
		return "I"
	case 2:
		return "II"
	default:
		return "III"
	}
}

func (h frameHeader) channels() int {
	if h.channelMode == 3 {
		return 1
	}
	return 2
}

// parseAudio busca el primer frame MPEG válido y estima duración/bitrate.
func parseAudio(data []byte, start int) AudioInfo {
	info := AudioInfo{AudioOffset: int64(start)}
	if start < 0 {
		start = 0
	}
	if start >= len(data) {
		return info
	}

	limit := start + 1<<20 // ventana de búsqueda: 1 MB
	if limit > len(data) {
		limit = len(data)
	}

	var (
		offset = -1
		header frameHeader
	)
	for i := start; i+4 <= limit; i++ {
		if data[i] != 0xFF || data[i+1]&0xE0 != 0xE0 {
			continue
		}
		h, ok := parseFrameHeader(data[i : i+4])
		if !ok {
			continue
		}
		// Verificación: el siguiente frame debe empezar donde termina este.
		next := i + h.length
		if next+4 <= len(data) {
			if _, ok := parseFrameHeader(data[next : next+4]); !ok {
				continue
			}
		}
		offset, header = i, h
		break
	}
	if offset < 0 {
		return info
	}

	info.Present = true
	info.MPEGVersion = header.versionLabel()
	info.Layer = header.layerLabel()
	info.Bitrate = header.bitrate
	info.SampleRate = header.sampleRate
	info.Channels = header.channels()

	if frames, ok := xingFrames(data, offset, header); ok && frames > 0 {
		info.VBR = string(data[xingOffset(offset, header):xingOffset(offset, header)+4]) == "Xing"
		info.DurationSec = float64(frames) * float64(header.samplesFrame) / float64(header.sampleRate)
		info.DurationExact = true
	} else if frames, ok := vbriFrames(data, offset); ok && frames > 0 {
		info.VBR = true
		info.DurationSec = float64(frames) * float64(header.samplesFrame) / float64(header.sampleRate)
		info.DurationExact = true
	} else {
		audioBytes := len(data) - offset
		info.DurationSec = float64(audioBytes) * 8 / float64(header.bitrate*1000)
	}

	info.DurationSec = math.Round(info.DurationSec*100) / 100
	return info
}

func xingOffset(frameStart int, h frameHeader) int {
	sideInfo := 32
	if h.channels() == 1 {
		sideInfo = 17
	}
	if h.versionID != 3 { // MPEG2 / 2.5
		if h.channels() == 1 {
			sideInfo = 9
		} else {
			sideInfo = 17
		}
	}
	return frameStart + 4 + sideInfo
}

func xingFrames(data []byte, frameStart int, h frameHeader) (int, bool) {
	off := xingOffset(frameStart, h)
	if off+8 > len(data) {
		return 0, false
	}
	tag := string(data[off : off+4])
	if tag != "Xing" && tag != "Info" {
		return 0, false
	}
	flags := binary.BigEndian.Uint32(data[off+4 : off+8])
	if flags&0x01 == 0 {
		return 0, false
	}
	if off+12 > len(data) {
		return 0, false
	}
	return int(binary.BigEndian.Uint32(data[off+8 : off+12])), true
}

func vbriFrames(data []byte, frameStart int) (int, bool) {
	off := frameStart + 4 + 32
	if off+18 > len(data) {
		return 0, false
	}
	if string(data[off:off+4]) != "VBRI" {
		return 0, false
	}
	return int(binary.BigEndian.Uint32(data[off+14 : off+18])), true
}
