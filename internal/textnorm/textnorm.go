package textnorm

import (
	"strings"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

var diacriticStripper = transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)

// NormalizeSpacing lowercases s and collapses/trims whitespace. It does not
// touch diacritics — the result is still safe to use for display.
func NormalizeSpacing(s string) string {
	fields := strings.Fields(strings.ToLower(s))
	return strings.Join(fields, " ")
}

// StripDiacritics removes combining diacritical marks (e.g. Vietnamese tone
// marks) from s. Intended for comparison purposes only — never use the
// result for display or storage.
func StripDiacritics(s string) string {
	result, _, err := transform.String(diacriticStripper, s)
	if err != nil {
		return s
	}
	return result
}

// ComparableKey produces the normalized form used for chain-matching and
// used-word lookups: lowercase, collapsed whitespace, diacritics stripped.
func ComparableKey(s string) string {
	return StripDiacritics(NormalizeSpacing(s))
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
