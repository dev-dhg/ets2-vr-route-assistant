package version

import "testing"

func TestFormat(t *testing.T) {
	if got := format("88b0ffb123456", false); got != "0.0.1-88b0ffb" {
		t.Errorf("clean hash = %q, want 0.0.1-88b0ffb", got)
	}
	if got := format("88b0ffb123456", true); got != "0.0.1-88b0ffb-dev" {
		t.Errorf("dirty hash = %q, want 0.0.1-88b0ffb-dev", got)
	}
	if got := format("", false); got != "0.0.1-dev" {
		t.Errorf("empty hash = %q, want 0.0.1-dev", got)
	}
	if got := format("", true); got != "0.0.1-dev" {
		t.Errorf("empty dirty hash = %q, want 0.0.1-dev", got)
	}
}
