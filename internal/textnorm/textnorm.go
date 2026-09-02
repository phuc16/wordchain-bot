package textnorm

import (
	"strings"
)

// NormalizeSpacing lowercases s and collapses/trims whitespace. It does not
// touch diacritics — the result is still safe to use for display.
func NormalizeSpacing(s string) string {
	fields := strings.Fields(strings.ToLower(s))
	return strings.Join(fields, " ")
}

// ComparableKey produces the normalized form used for chain-matching,
// used-word lookups, and dictionary membership: lowercase, collapsed
// whitespace. Diacritics are preserved and DO matter — Vietnamese words are
// distinguished by tone mark (e.g. "về" [return] vs "ve" [cicada] vs "vẻ"
// [appearance] are different words), and stripping them previously let
// unrelated words falsely match (see the regression tests in
// dictionary_test.go and engine_test.go for the specific bugs this caused,
// including English words falsely matching diacritic-stripped Vietnamese
// input, e.g. "Tày" matching "tay").
func ComparableKey(s string) string {
	return NormalizeSpacing(s)
}

// Syllables splits an already-normalized (whitespace-collapsed) string into
// syllables.
func Syllables(s string) []string {
	return strings.Fields(s)
}

// FirstRune returns the first rune of s and true, or (0, false) if s is empty.
func FirstRune(s string) (rune, bool) {
	for _, r := range s {
		return r, true
	}
	return 0, false
}

// LastRune returns the last rune of s and true, or (0, false) if s is empty.
func LastRune(s string) (rune, bool) {
	var last rune
	found := false
	for _, r := range s {
		last = r
		found = true
	}
	return last, found
}
