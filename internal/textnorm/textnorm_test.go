package textnorm

import (
	"reflect"
	"testing"
)

func TestNormalizeSpacing(t *testing.T) {
	cases := map[string]string{
		"  Con   Mèo  ": "con mèo",
		"HELLO":         "hello",
		"":               "",
		"   ":            "",
	}
	for in, want := range cases {
		if got := NormalizeSpacing(in); got != want {
			t.Errorf("NormalizeSpacing(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestComparableKey(t *testing.T) {
	// Case-insensitive and whitespace-collapsing, but diacritics are
	// preserved and must distinguish otherwise-identical-looking words.
	if got, want := ComparableKey("  Con MÈO  "), "con mèo"; got != want {
		t.Errorf("ComparableKey = %q, want %q", got, want)
	}
	if got, other := ComparableKey("về"), ComparableKey("ve"); got == other {
		t.Errorf(`ComparableKey("về") == ComparableKey("ve") == %q, want them distinct — different Vietnamese words`, got)
	}
}

func TestSyllables(t *testing.T) {
	got := Syllables("con meo")
	want := []string{"con", "meo"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Syllables = %v, want %v", got, want)
	}
}

func TestFirstLastRune(t *testing.T) {
	first, ok := FirstRune("apple")
	if !ok || first != 'a' {
		t.Errorf("FirstRune = %q, %v, want 'a', true", first, ok)
	}
	last, ok := LastRune("apple")
	if !ok || last != 'e' {
		t.Errorf("LastRune = %q, %v, want 'e', true", last, ok)
	}
	if _, ok := FirstRune(""); ok {
		t.Error("FirstRune(\"\") should return ok=false")
	}
	if _, ok := LastRune(""); ok {
		t.Error("LastRune(\"\") should return ok=false")
	}
}
