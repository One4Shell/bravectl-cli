package output

import "unicode/utf8"

// TruncateRunes limits s to max Unicode code points. It returns the possibly
// truncated string, the original rune count, and whether truncation happened.
// A non-positive max disables truncation.
func TruncateRunes(s string, max int) (string, int, bool) {
	total := utf8.RuneCountInString(s)
	if max <= 0 || total <= max {
		return s, total, false
	}
	n := 0
	for i := range s {
		if n == max {
			return s[:i], total, true
		}
		n++
	}
	return s, total, false
}
