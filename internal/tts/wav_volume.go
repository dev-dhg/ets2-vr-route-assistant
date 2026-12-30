package tts

import (
	"bytes"
	"encoding/binary"
	"math"
)

// ScalePCM16WAV scales the sample amplitude of a 16-bit PCM RIFF/WAVE buffer by volume in [0.0, 1.0].
// Returns a slice with the scaled bytes (or the original slice when volume >= 0.999 or format is non-PCM16).
func ScalePCM16WAV(data []byte, volume float64) []byte {
	if volume < 0 {
		volume = 0
	} else if volume > 1 {
		volume = 1
	}
	if volume >= 0.999 {
		return data
	}
	if len(data) < 44 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		return data
	}

	out := make([]byte, len(data))
	copy(out, data)

	var isPCM16 bool
	pos := 12
	for pos+8 <= len(out) {
		chunkID := string(out[pos : pos+4])
		chunkSize := int(binary.LittleEndian.Uint32(out[pos+4 : pos+8]))
		payloadStart := pos + 8
		payloadEnd := payloadStart + chunkSize
		if payloadEnd > len(out) {
			payloadEnd = len(out)
		}

		if chunkID == "fmt " && chunkSize >= 16 && payloadStart+16 <= len(out) {
			audioFmt := binary.LittleEndian.Uint16(out[payloadStart : payloadStart+2])
			bitsPerSample := binary.LittleEndian.Uint16(out[payloadStart+14 : payloadStart+16])
			isPCM16 = (audioFmt == 1 && bitsPerSample == 16)
		} else if chunkID == "data" && isPCM16 {
			for i := payloadStart; i+2 <= payloadEnd; i += 2 {
				sample := int16(binary.LittleEndian.Uint16(out[i : i+2]))
				scaled := math.Round(float64(sample) * volume)
				if scaled > 32767 {
					scaled = 32767
				} else if scaled < -32768 {
					scaled = -32768
				}
				binary.LittleEndian.PutUint16(out[i:i+2], uint16(int16(scaled)))
			}
			break
		}

		// RIFF chunks are word-aligned (padded to even byte count).
		next := payloadStart + chunkSize
		if chunkSize%2 == 1 {
			next++
		}
		if next <= pos {
			break
		}
		pos = next
	}
	return out
}

// isRIFFWave is a small helper used in tests.
func isRIFFWave(data []byte) bool {
	return len(data) >= 12 && bytes.Equal(data[0:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WAVE"))
}
