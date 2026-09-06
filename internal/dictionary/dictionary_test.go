package dictionary

import (
	"math/rand"
	"os"
	"path/filepath"
	"testing"
)

func writeFixture(t *testing.T, lines ...string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "words.txt")
	content := ""
	for _, l := range lines {
		content += l + "\n"
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("failed to write fixture: %v", err)
	}
	return path
}

func TestLoad_Success(t *testing.T) {
	path := writeFixture(t, "con mèo", "mèo béo", "", "  béo bụng  ")

	d, err := Load(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if d.Size() != 3 {
		t.Errorf("Size() = %d, want 3 (blank line must be skipped)", d.Size())
	}
}

func TestLoad_MissingFile(t *testing.T) {
	_, err := Load(filepath.Join(t.TempDir(), "does-not-exist.txt"))
	if err == nil {
		t.Fatal("expected error for missing file, got nil")
	}
}

func TestLoad_EmptyFile(t *testing.T) {
	path := writeFixture(t)

	_, err := Load(path)
	if err == nil {
		t.Fatal("expected error for empty wordlist, got nil")
	}
}

func TestContains(t *testing.T) {
	path := writeFixture(t, "con mèo", "mèo béo")
	d, err := Load(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	cases := map[string]bool{
		"con mèo": true,
		"CON MÈO": true,
		"con meo": true, // diacritic-insensitive per spec
		"con cho": false,
	}
	for word, want := range cases {
		if got := d.Contains(word); got != want {
			t.Errorf("Contains(%q) = %v, want %v", word, got, want)
		}
	}
}

func TestRandom(t *testing.T) {
	path := writeFixture(t, "con mèo", "mèo béo", "béo bụng")
	d, err := Load(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	rng := rand.New(rand.NewSource(1))
	word := d.Random(rng)
	if !d.Contains(word) {
		t.Errorf("Random() = %q, not present in dictionary", word)
	}
}

func TestHasContinuationBySyllable(t *testing.T) {
	path := writeFixture(t, "con mèo", "mèo béo", "mèo hoang")
	d, err := Load(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !d.HasContinuationBySyllable("mèo", nil) {
		t.Error("expected a continuation starting with \"mèo\" (mèo béo, mèo hoang)")
	}
	if d.HasContinuationBySyllable("khong-ton-tai", nil) {
		t.Error("expected no continuation for a syllable no entry starts with")
	}

	exclude := map[string]struct{}{
		"meo beo":   {}, // ComparableKey form of "mèo béo"
		"meo hoang": {}, // ComparableKey form of "mèo hoang"
	}
	if d.HasContinuationBySyllable("mèo", exclude) {
		t.Error("expected no continuation once all matching entries are excluded (already used)")
	}
}

func TestHasContinuationByLetter(t *testing.T) {
	path := writeFixture(t, "apple", "elephant", "egg")
	d, err := Load(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !d.HasContinuationByLetter('e', nil) {
		t.Error("expected a continuation starting with 'e' (elephant, egg)")
	}
	if d.HasContinuationByLetter('z', nil) {
		t.Error("expected no continuation for a letter no entry starts with")
	}

	exclude := map[string]struct{}{"elephant": {}, "egg": {}}
	if d.HasContinuationByLetter('e', exclude) {
		t.Error("expected no continuation once all matching entries are excluded (already used)")
	}
}

func TestContainsExact(t *testing.T) {
	path := writeFixture(t, "con mèo", "mèo béo", "ra vẻ")
	d, err := Load(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	cases := map[string]bool{
		"con mèo": true,
		"CON MÈO": true,  // still case-insensitive
		"con meo": false, // diacritics matter for exact matching
		"ra về":   false, // different tone from "ra vẻ" — must not match
		"ra vẻ":   true,
		"con cho": false,
	}
	for word, want := range cases {
		if got := d.ContainsExact(word); got != want {
			t.Errorf("ContainsExact(%q) = %v, want %v", word, got, want)
		}
	}
}

func TestHasExactContinuationBySyllable(t *testing.T) {
	path := writeFixture(t, "con mèo", "mèo béo", "mèo hoang")
	d, err := Load(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !d.HasExactContinuationBySyllable("mèo", nil) {
		t.Error("expected a continuation starting with exact \"mèo\"")
	}
	if d.HasExactContinuationBySyllable("meo", nil) {
		t.Error("expected no continuation for \"meo\" (no diacritic) — exact match only")
	}

	exclude := map[string]struct{}{"mèo béo": {}, "mèo hoang": {}}
	if d.HasExactContinuationBySyllable("mèo", exclude) {
		t.Error("expected no continuation once all matching entries are excluded")
	}
}

func TestHasExactContinuationByLetter(t *testing.T) {
	path := writeFixture(t, "apple", "elephant", "egg")
	d, err := Load(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !d.HasExactContinuationByLetter('e', nil) {
		t.Error("expected a continuation starting with 'e'")
	}
	if d.HasExactContinuationByLetter('z', nil) {
		t.Error("expected no continuation for a letter no entry starts with")
	}

	exclude := map[string]struct{}{"elephant": {}, "egg": {}}
	if d.HasExactContinuationByLetter('e', exclude) {
		t.Error("expected no continuation once all matching entries are excluded")
	}
}

func TestLoad_RealWordlists(t *testing.T) {
	for _, path := range []string{"../../data/words_vi.txt", "../../data/words_en.txt"} {
		d, err := Load(path)
		if err != nil {
			t.Fatalf("Load(%q) failed: %v", path, err)
		}
		if d.Size() < 1000 {
			t.Errorf("Load(%q).Size() = %d, want >= 1000 (sanity check on real data)", path, d.Size())
		}
	}
}
