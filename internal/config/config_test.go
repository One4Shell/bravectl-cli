package config

import "testing"

func TestDefaultsMaxChars(t *testing.T) {
	t.Setenv("BRAVECTL_MAX_CHARS", "123")
	if got := Defaults("BRAVECTL").MaxChars; got != 123 {
		t.Fatalf("MaxChars = %d, want 123", got)
	}
}

func TestDefaultsMacrosPath(t *testing.T) {
	t.Setenv("BRAVECTL_MACROS", "/tmp/custom-macros.json")
	if got := Defaults("BRAVECTL").MacrosPath; got != "/tmp/custom-macros.json" {
		t.Fatalf("MacrosPath = %q", got)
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
