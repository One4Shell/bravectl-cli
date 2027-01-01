package output

import "testing"

func TestTruncateRunes(t *testing.T) {
	cases := []struct {
		name      string
		in        string
		max       int
		want      string
		wantTotal int
		wantCut   bool
	}{
		{"unlimited", "hello", 0, "hello", 5, false},
		{"negative unlimited", "hello", -1, "hello", 5, false},
		{"shorter", "hello", 10, "hello", 5, false},
		{"equal", "hello", 5, "hello", 5, false},
		{"cut ascii", "hello", 3, "hel", 5, true},
		{"cut multibyte", "caffè", 4, "caff", 5, true},
		{"empty", "", 3, "", 0, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, total, cut := TruncateRunes(tc.in, tc.max)
			if got != tc.want || total != tc.wantTotal || cut != tc.wantCut {
				t.Fatalf("TruncateRunes(%q,%d) = (%q,%d,%v), want (%q,%d,%v)",
					tc.in, tc.max, got, total, cut, tc.want, tc.wantTotal, tc.wantCut)
			}
		})
	}
}
