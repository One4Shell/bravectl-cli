package config

import "testing"

func TestDefaultsMaxChars(t *testing.T) {
	t.Setenv("BRAVECTL_MAX_CHARS", "123")
	if got := Defaults("BRAVECTL").MaxChars; got != 123 {
		t.Fatalf("MaxChars = %d, want 123", got)
	}
}

func TestDefaultsMaxCharsInvalid(t *testing.T) {
	t.Setenv("BRAVECTL_MAX_CHARS", "-5")
	if got := Defaults("BRAVECTL").MaxChars; got != 0 {
		t.Fatalf("MaxChars = %d, want 0", got)
	}
	t.Setenv("BRAVECTL_MAX_CHARS", "nope")
	if got := Defaults("BRAVECTL").MaxChars; got != 0 {
		t.Fatalf("MaxChars = %d, want 0", got)
	}
}
