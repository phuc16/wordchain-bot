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
		"con meo": false, // diacritics matter — "meo" != "mèo"
		"con cho": false,
	}
	for word, want := range cases {
		if got := d.Contains(word); got != want {
			t.Errorf("Contains(%q) = %v, want %v", word, got, want)
		}
	}
}

func TestContains_DiacriticsMatter(t *testing.T) {
	// Regression test: "ra vẻ" (real word, hỏi tone) and "ra về" (return,
	// huyền tone) are different words. Contains must not conflate them
	// just because they share the same base letters.
	path := writeFixture(t, "ra vẻ")
	d, err := Load(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if d.Contains("ra về") {
		t.Fatal(`Contains("ra về") = true, want false — different tone from dictionary entry "ra vẻ"`)
	}
	if !d.Contains("ra vẻ") {
		t.Fatal(`Contains("ra vẻ") = false, want true — exact dictionary entry`)
	}
}

func TestContains_VietnameseWordDoesNotMatchStrippedEnglishWord(t *testing.T) {
	// Regression test: reported live in an English game — "Tày" (a
	// Vietnamese proper noun) was accepted as a chain continuation because
	// stripping its diacritic produces "tay", a real English dictionary
	// word. Contains must not conflate the two.
	path := writeFixture(t, "tay")
	d, err := Load(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if d.Contains("Tày") {
		t.Fatal(`Contains("Tày") = true, want false — must not match English "tay" via diacritic stripping`)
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
