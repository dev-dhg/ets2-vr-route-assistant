package tts

import (
	"math"
	"testing"
)

func TestParsePiperModelName(t *testing.T) {
	v, ok := ParsePiperModelName("es_ES-davefx-medium.onnx")
	if !ok || v.ID != "piper:es_ES-davefx-medium" || v.Lang != "es-ES" || v.Source != "piper" {
		t.Fatalf("unexpected es_ES parse: ok=%v %+v", ok, v)
	}
	v2, ok := ParsePiperModelName("es_MX-ald-medium.onnx")
	if !ok || v2.ID != "piper:es_MX-ald-medium" || v2.Lang != "es-MX" {
		t.Fatalf("unexpected es_MX parse: ok=%v %+v", ok, v2)
	}
	v3, ok := ParsePiperModelName("en_US-lessac-medium.onnx")
	if !ok || v3.ID != "piper:en_US-lessac-medium" || v3.Lang != "en-US" {
		t.Fatalf("unexpected en_US parse: ok=%v %+v", ok, v3)
	}
	if _, ok := ParsePiperModelName("fr_FR-siwis-medium.onnx"); ok {
		t.Fatalf("expected fr_FR model to be filtered out")
	}
	if _, ok := ParsePiperModelName("notes.txt"); ok {
		t.Fatalf("expected non-onnx file to be ignored")
	}
}

func TestRateToLengthScale(t *testing.T) {
	if got := RateToLengthScale(1.0); math.Abs(got-1.0) > 1e-6 {
		t.Errorf("rate 1.0 -> %v, want 1.0", got)
	}
	if got := RateToLengthScale(1.25); math.Abs(got-0.8) > 1e-6 {
		t.Errorf("rate 1.25 -> %v, want 0.8", got)
	}
	if got := RateToLengthScale(0.4); got != 2.0 {
		t.Errorf("rate 0.4 -> %v, want clamped 2.0", got)
	}
	if got := RateToLengthScale(3.0); got != 0.5 {
		t.Errorf("rate 3.0 -> %v, want clamped 0.5", got)
	}
}
