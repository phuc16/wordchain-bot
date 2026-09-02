package wordchain

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/phuc16/wordchain-bot/internal/dictionary"
)

func loadFixtureDict(t *testing.T, lines ...string) *dictionary.Dictionary {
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
	d, err := dictionary.Load(path)
	if err != nil {
		t.Fatalf("failed to load fixture dictionary: %v", err)
	}
	return d
}

func TestCanChain_VI_TrueWhenContinuationAvailable(t *testing.T) {
	dict := loadFixtureDict(t, "con mèo", "mèo béo")
	g := NewGame("chan-1", LanguageVI, "con mèo") // last syllable "mèo"; "mèo béo" is unused

	if !CanChain(g, dict) {
		t.Error("expected CanChain = true — \"mèo béo\" is a valid, unused continuation")
	}
}

func TestCanChain_VI_FalseWhenDeadEnd(t *testing.T) {
	dict := loadFixtureDict(t, "con mèo") // no entry starts with "mèo"
	g := NewGame("chan-1", LanguageVI, "con mèo")

	if CanChain(g, dict) {
		t.Error("expected CanChain = false — no dictionary entry starts with \"mèo\"")
	}
}

func TestCanChain_VI_FalseWhenOnlyContinuationAlreadyUsed(t *testing.T) {
	dict := loadFixtureDict(t, "con mèo", "mèo béo")
	g := NewGame("chan-1", LanguageVI, "con mèo")
	Submit(g, dict, "user-a", "mèo béo") // uses up the only continuation

	if CanChain(g, dict) {
		t.Error("expected CanChain = false — the only continuation is already used")
	}
}

func TestCanChain_EN_TrueWhenContinuationAvailable(t *testing.T) {
	dict := loadFixtureDict(t, "apple", "elephant")
	g := NewGame("chan-1", LanguageEN, "apple") // ends in "e"; "elephant" is unused

	if !CanChain(g, dict) {
		t.Error("expected CanChain = true — \"elephant\" is a valid, unused continuation")
	}
}

func TestCanChain_EN_FalseWhenDeadEnd(t *testing.T) {
	dict := loadFixtureDict(t, "apple") // no entry starts with "e"
	g := NewGame("chan-1", LanguageEN, "apple")

	if CanChain(g, dict) {
		t.Error("expected CanChain = false — no dictionary entry starts with \"e\"")
	}
}
