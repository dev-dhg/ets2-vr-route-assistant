package tts

import (
	"encoding/binary"
	"testing"
)

func makeTestPCM16WAV(samples []int16) []byte {
	dataSize := uint32(len(samples) * 2)
	buf := make([]byte, 44+dataSize)
	copy(buf[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], 36+dataSize)
	copy(buf[8:12], "WAVE")
	copy(buf[12:16], "fmt ")
	binary.LittleEndian.PutUint32(buf[16:20], 16)
	binary.LittleEndian.PutUint16(buf[20:22], 1) // PCM
	binary.LittleEndian.PutUint16(buf[22:24], 1) // mono
	binary.LittleEndian.PutUint32(buf[24:28], 22050)
	binary.LittleEndian.PutUint32(buf[28:32], 44100)
	binary.LittleEndian.PutUint16(buf[32:34], 2)
	binary.LittleEndian.PutUint16(buf[34:36], 16)
	copy(buf[36:40], "data")
	binary.LittleEndian.PutUint32(buf[40:44], dataSize)
	for i, s := range samples {
		binary.LittleEndian.PutUint16(buf[44+i*2:46+i*2], uint16(s))
	}
	return buf
}

func readSamples(wav []byte) []int16 {
	n := (len(wav) - 44) / 2
	out := make([]int16, n)
	for i := 0; i < n; i++ {
		out[i] = int16(binary.LittleEndian.Uint16(wav[44+i*2 : 46+i*2]))
	}
	return out
}

func TestScalePCM16WAV(t *testing.T) {
	orig := makeTestPCM16WAV([]int16{10000, -10000, 2000, -500})
	if !isRIFFWave(orig) {
		t.Fatal("invalid test wav")
	}

	full := readSamples(ScalePCM16WAV(orig, 1.0))
	if full[0] != 10000 || full[1] != -10000 {
		t.Fatalf("volume=1.0 modified samples: %v", full)
	}

	half := readSamples(ScalePCM16WAV(orig, 0.5))
	if half[0] != 5000 || half[1] != -5000 || half[2] != 1000 || half[3] != -250 {
		t.Fatalf("volume=0.5 unexpected samples: %v", half)
	}

	muted := readSamples(ScalePCM16WAV(orig, 0.0))
	for i, s := range muted {
		if s != 0 {
			t.Fatalf("volume=0.0 sample[%d]=%d, want 0", i, s)
		}
	}
}
