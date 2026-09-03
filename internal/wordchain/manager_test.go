// internal/wordchain/manager_test.go
package wordchain

import (
	"math/rand"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/phuc16/wordchain-bot/internal/dictionary"
)

func testManager(t *testing.T) *Manager {
	t.Helper()
	dir := t.TempDir()

	viPath := filepath.Join(dir, "vi.txt")
	if err := os.WriteFile(viPath, []byte("con mèo\nmèo béo\n"), 0o644); err != nil {
		t.Fatalf("failed to write vi fixture: %v", err)
	}
	enPath := filepath.Join(dir, "en.txt")
	if err := os.WriteFile(enPath, []byte("apple\nelephant\n"), 0o644); err != nil {
		t.Fatalf("failed to write en fixture: %v", err)
	}

	viDict, err := dictionary.Load(viPath)
	if err != nil {
		t.Fatalf("failed to load vi dict: %v", err)
	}
	enDict, err := dictionary.Load(enPath)
	if err != nil {
		t.Fatalf("failed to load en dict: %v", err)
	}

	return NewManager(viDict, enDict, rand.New(rand.NewSource(0)))
}

func TestManager_StartGame(t *testing.T) {
	m := testManager(t)

	game, err := m.StartGame("chan-1", LanguageVI)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(game.Chain) != 1 {
		t.Errorf("expected seeded chain of length 1, got %v", game.Chain)
	}
	if !m.HasActiveGame("chan-1") {
		t.Error("expected HasActiveGame to be true after StartGame")
	}
}

func TestManager_StartGame_AlreadyActive(t *testing.T) {
	m := testManager(t)
	if _, err := m.StartGame("chan-1", LanguageVI); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	_, err := m.StartGame("chan-1", LanguageVI)
	if err != ErrGameAlreadyActive {
		t.Errorf("err = %v, want ErrGameAlreadyActive", err)
	}
}

func TestManager_StopGame(t *testing.T) {
	m := testManager(t)
	if _, err := m.StartGame("chan-1", LanguageVI); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	summary, err := m.StopGame("chan-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if summary.ChainLength != 1 {
		t.Errorf("ChainLength = %d, want 1", summary.ChainLength)
	}
	if m.HasActiveGame("chan-1") {
		t.Error("expected HasActiveGame to be false after StopGame")
	}
}

func TestManager_StopGame_NoActiveGame(t *testing.T) {
	m := testManager(t)

	_, err := m.StopGame("chan-1")
	if err != ErrNoActiveGame {
		t.Errorf("err = %v, want ErrNoActiveGame", err)
	}
}

func TestManager_Submit_NoActiveGame(t *testing.T) {
	m := testManager(t)

	_, err := m.Submit("chan-1", "user-a", "mèo béo")
	if err != ErrNoActiveGame {
		t.Errorf("err = %v, want ErrNoActiveGame", err)
	}
}

func TestManager_Submit_RoutesToCorrectDictionary(t *testing.T) {
	m := testManager(t)
	if _, err := m.StartGame("chan-1", LanguageEN); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	result, err := m.Submit("chan-1", "user-a", "elephant")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.Accepted {
		t.Errorf("expected accepted, got rejected: %s", result.Reason)
	}
}

func TestManager_ChannelsAreIndependent(t *testing.T) {
	m := testManager(t)
	if _, err := m.StartGame("chan-1", LanguageVI); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if m.HasActiveGame("chan-2") {
		t.Error("expected chan-2 to have no active game")
	}
	if _, err := m.StartGame("chan-2", LanguageEN); err != nil {
		t.Fatalf("unexpected error starting game in chan-2: %v", err)
	}
}

func TestManager_ResetGame(t *testing.T) {
	m := testManager(t)
	if _, err := m.StartGame("chan-1", LanguageEN); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := m.Submit("chan-1", "user-a", "elephant"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	stoppedSummary, newGame, err := m.ResetGame("chan-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if stoppedSummary.ChainLength != 2 {
		t.Errorf("stoppedSummary.ChainLength = %d, want 2 (old game's chain)", stoppedSummary.ChainLength)
	}
	if newGame.Language != LanguageEN {
		t.Errorf("newGame.Language = %q, want %q (must match the reset game's language)", newGame.Language, LanguageEN)
	}
	if len(newGame.Chain) != 1 {
		t.Errorf("newGame.Chain = %v, want a fresh single-word chain", newGame.Chain)
	}
	if !m.HasActiveGame("chan-1") {
		t.Error("expected a new active game in chan-1 after reset")
	}
}

func TestManager_ResetGame_NoActiveGame(t *testing.T) {
	m := testManager(t)

	_, _, err := m.ResetGame("chan-1")
	if err != ErrNoActiveGame {
		t.Errorf("err = %v, want ErrNoActiveGame", err)
	}
}

func TestManager_ResetGame_OtherChannelsUnaffected(t *testing.T) {
	m := testManager(t)
	if _, err := m.StartGame("chan-1", LanguageVI); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := m.StartGame("chan-2", LanguageEN); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if _, _, err := m.ResetGame("chan-1"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !m.HasActiveGame("chan-2") {
		t.Error("expected chan-2's game to be unaffected by resetting chan-1")
	}
}

// deadEndManager builds a Manager whose dictionaries have exactly one entry
// each, so a freshly-started game has no possible continuation — used to
// test the "genuinely stuck" idle-reset path in isolation from whether a
// continuation happens to exist.
func deadEndManager(t *testing.T) *Manager {
	t.Helper()
	dir := t.TempDir()

	viPath := filepath.Join(dir, "vi.txt")
	if err := os.WriteFile(viPath, []byte("con mèo\n"), 0o644); err != nil {
		t.Fatalf("failed to write vi fixture: %v", err)
	}
	enPath := filepath.Join(dir, "en.txt")
	if err := os.WriteFile(enPath, []byte("apple\n"), 0o644); err != nil {
		t.Fatalf("failed to write en fixture: %v", err)
	}

	viDict, err := dictionary.Load(viPath)
	if err != nil {
		t.Fatalf("failed to load vi dict: %v", err)
	}
	enDict, err := dictionary.Load(enPath)
	if err != nil {
		t.Fatalf("failed to load en dict: %v", err)
	}

	return NewManager(viDict, enDict, rand.New(rand.NewSource(0)))
}

func TestManager_CheckIdleGames_ResetsDeadEndGames(t *testing.T) {
	m := deadEndManager(t)
	if _, err := m.StartGame("chan-1", LanguageVI); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	m.games["chan-1"].LastActivityAt = time.Now().Add(-10 * time.Minute)

	resets := m.CheckIdleGames(5*time.Minute, 0)

	if len(resets) != 1 {
		t.Fatalf("len(resets) = %d, want 1", len(resets))
	}
	if resets[0].ChannelID != "chan-1" {
		t.Errorf("ChannelID = %q, want %q", resets[0].ChannelID, "chan-1")
	}
	if resets[0].EndedSummary.ChainLength != 1 {
		t.Errorf("EndedSummary.ChainLength = %d, want 1", resets[0].EndedSummary.ChainLength)
	}
	if resets[0].NewGame.Language != LanguageVI {
		t.Errorf("NewGame.Language = %q, want %q", resets[0].NewGame.Language, LanguageVI)
	}
	if resets[0].Reason != IdleResetStuck {
		t.Errorf("Reason = %q, want %q", resets[0].Reason, IdleResetStuck)
	}
	if !m.HasActiveGame("chan-1") {
		t.Error("expected a fresh active game in chan-1 after idle reset")
	}
}

func TestManager_CheckIdleGames_LeavesChainableGamesAlone(t *testing.T) {
	// The user's exact requirement: idle alone isn't enough to reset — if
	// the current last word could still be validly continued, leave it.
	m := testManager(t) // VI: "con mèo", "mèo béo" — a continuation exists
	if _, err := m.StartGame("chan-1", LanguageVI); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	m.games["chan-1"].LastActivityAt = time.Now().Add(-10 * time.Minute)

	resets := m.CheckIdleGames(5*time.Minute, 0)

	if len(resets) != 0 {
		t.Errorf("resets = %v, want none — \"mèo béo\" is still a valid, unused continuation", resets)
	}
	if !m.HasActiveGame("chan-1") {
		t.Error("expected the original game to remain active (not reset)")
	}
}

func TestManager_CheckIdleGames_LeavesActiveGamesAlone(t *testing.T) {
	m := testManager(t)
	if _, err := m.StartGame("chan-1", LanguageVI); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// LastActivityAt defaults to "now" from StartGame — well within the window.

	resets := m.CheckIdleGames(5*time.Minute, 0)

	if len(resets) != 0 {
		t.Errorf("resets = %v, want none — game is not idle", resets)
	}
}

func TestManager_CheckIdleGames_NoActiveGames(t *testing.T) {
	m := testManager(t)

	resets := m.CheckIdleGames(5*time.Minute, 0)

	if len(resets) != 0 {
		t.Errorf("resets = %v, want none — no games running", resets)
	}
}

func TestManager_CheckIdleGames_VIHardResetOverridesChainable(t *testing.T) {
	// The user's exact requirement: a Vietnamese-only fallback that resets
	// past viHardResetAfter even if a continuation is still theoretically
	// possible.
	m := testManager(t) // VI: "con mèo", "mèo béo" — a continuation exists
	if _, err := m.StartGame("chan-1", LanguageVI); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	m.games["chan-1"].LastActivityAt = time.Now().Add(-90 * time.Minute)

	resets := m.CheckIdleGames(5*time.Minute, 60*time.Minute)

	if len(resets) != 1 {
		t.Fatalf("len(resets) = %d, want 1 — VI hard-reset threshold exceeded", len(resets))
	}
	if resets[0].Reason != IdleResetHardTimeout {
		t.Errorf("Reason = %q, want %q", resets[0].Reason, IdleResetHardTimeout)
	}
}

func TestManager_CheckIdleGames_HardResetDoesNotApplyToEnglish(t *testing.T) {
	m := testManager(t) // EN: "apple", "elephant" — a continuation exists
	if _, err := m.StartGame("chan-1", LanguageEN); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	m.games["chan-1"].LastActivityAt = time.Now().Add(-90 * time.Minute)

	resets := m.CheckIdleGames(5*time.Minute, 60*time.Minute)

	if len(resets) != 0 {
		t.Errorf("resets = %v, want none — hard-reset fallback is Vietnamese-only", resets)
	}
}

func TestManager_CheckIdleGames_VIHardResetDisabledWhenZero(t *testing.T) {
	m := testManager(t)
	if _, err := m.StartGame("chan-1", LanguageVI); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	m.games["chan-1"].LastActivityAt = time.Now().Add(-24 * time.Hour)

	resets := m.CheckIdleGames(5*time.Minute, 0)

	if len(resets) != 0 {
		t.Errorf("resets = %v, want none — viHardResetAfter=0 disables the fallback", resets)
	}
}
