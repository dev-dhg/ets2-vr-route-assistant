package setup

import (
	"encoding/json"
	"testing"
)

func TestSanitizePiperConfig(t *testing.T) {
	raw := []byte(`{"phoneme_id_map":{"a":[1],"aɪ":[2],"oʊ":[3],"_":[0]}}`)
	clean, err := SanitizePiperConfig(raw)
	if err != nil {
		t.Fatalf("SanitizePiperConfig failed: %v", err)
	}
	var parsed struct {
		PhonemeIDMap map[string]any `json:"phoneme_id_map"`
	}
	if err := json.Unmarshal(clean, &parsed); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if _, exists := parsed.PhonemeIDMap["aɪ"]; exists {
		t.Fatalf("expected multi-codepoint key aɪ to be stripped")
	}
	if _, exists := parsed.PhonemeIDMap["oʊ"]; exists {
		t.Fatalf("expected multi-codepoint key oʊ to be stripped")
	}
	if _, exists := parsed.PhonemeIDMap["a"]; !exists {
		t.Fatalf("expected single-codepoint key a to remain")
	}
	if _, exists := parsed.PhonemeIDMap["_"]; !exists {
		t.Fatalf("expected single-codepoint key _ to remain")
	}
}
