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

	// A third entry in each dict keeps "mèo béo"/"elephant" from being a
	// dead end (nothing would start with "béo"/"t" otherwise), so tests
	// that submit them don't trigger an unrelated immediate auto-reset.
	viPath := filepath.Join(dir, "vi.txt")
	if err := os.WriteFile(viPath, []byte("con mèo\nmèo béo\nbéo phì\n"), 0o644); err != nil {
		t.Fatalf("failed to write vi fixture: %v", err)
	}
	enPath := filepath.Join(dir, "en.txt")
	if err := os.WriteFile(enPath, []byte("apple\nelephant\ntiger\n"), 0o644); err != nil {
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

	_, _, err := m.Submit("chan-1", "user-a", "mèo béo")
	if err != ErrNoActiveGame {
		t.Errorf("err = %v, want ErrNoActiveGame", err)
	}
}

func TestManager_Submit_RoutesToCorrectDictionary(t *testing.T) {
	m := testManager(t)
	if _, err := m.StartGame("chan-1", LanguageEN); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	result, _, err := m.Submit("chan-1", "user-a", "elephant")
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
	if _, _, err := m.Submit("chan-1", "user-a", "elephant"); err != nil {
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
// each, so any accepted submission immediately dead-ends (no possible
// continuation) — used to test the immediate auto-reset-on-submit path.
func deadEndManager(t *testing.T) *Manager {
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

func TestManager_Submit_ImmediatelyAutoResetsOnDeadEnd_VI(t *testing.T) {
	// The user's exact requirement: check chainability as soon as the word
	// is submitted, not after waiting for a periodic idle poll. Dict has
	// exactly "con mèo" -> "mèo béo", and nothing starts with "béo".
	m := deadEndManager(t)
	if _, err := m.StartGame("chan-1", LanguageVI); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	result, autoReset, err := m.Submit("chan-1", "user-a", "mèo béo")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.Accepted {
		t.Fatalf("setup: expected \"mèo béo\" accepted, got rejected: %s", result.Reason)
	}

	if autoReset == nil {
		t.Fatal("expected a non-nil AutoReset — the chain is now a dead end")
	}
	if autoReset.ChannelID != "chan-1" {
		t.Errorf("ChannelID = %q, want %q", autoReset.ChannelID, "chan-1")
	}
	if autoReset.EndedSummary.ChainLength != 2 {
		t.Errorf("EndedSummary.ChainLength = %d, want 2 (con mèo -> mèo béo)", autoReset.EndedSummary.ChainLength)
	}
	if autoReset.NewGame.Language != LanguageVI {
		t.Errorf("NewGame.Language = %q, want %q", autoReset.NewGame.Language, LanguageVI)
	}
	if len(autoReset.NewGame.Chain) != 1 {
		t.Errorf("NewGame.Chain = %v, want a fresh single-word chain", autoReset.NewGame.Chain)
	}
	if autoReset.Reason != AutoResetStuck {
		t.Errorf("Reason = %q, want %q", autoReset.Reason, AutoResetStuck)
	}
	if !m.HasActiveGame("chan-1") {
		t.Error("expected a fresh active game in chan-1 after the immediate auto-reset")
	}
}

func TestManager_Submit_ImmediatelyAutoResetsOnDeadEnd_EN(t *testing.T) {
	m := deadEndManager(t) // "apple" -> "elephant", nothing starts with "t"
	if _, err := m.StartGame("chan-1", LanguageEN); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	result, autoReset, err := m.Submit("chan-1", "user-a", "elephant")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.Accepted {
		t.Fatalf("setup: expected \"elephant\" accepted, got rejected: %s", result.Reason)
	}
	if autoReset == nil {
		t.Fatal("expected a non-nil AutoReset — the chain is now a dead end (nothing starts with \"t\")")
	}
	if autoReset.Reason != AutoResetStuck {
		t.Errorf("Reason = %q, want %q", autoReset.Reason, AutoResetStuck)
	}
}

func TestManager_Submit_NoAutoResetWhenStillChainable(t *testing.T) {
	m := testManager(t) // VI: "con mèo", "mèo béo", "béo phì" — a continuation exists after "mèo béo"
	if _, err := m.StartGame("chan-1", LanguageVI); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	result, autoReset, err := m.Submit("chan-1", "user-a", "mèo béo")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.Accepted {
		t.Fatalf("setup: expected accepted, got rejected: %s", result.Reason)
	}
	if autoReset != nil {
		t.Errorf("autoReset = %+v, want nil — \"béo phì\" is still a valid, unused continuation", autoReset)
	}
	if len(m.games["chan-1"].Chain) != 2 {
		t.Errorf("expected the original chain to still have 2 words, got %v", m.games["chan-1"].Chain)
	}
}

func TestManager_Submit_NoAutoResetOnRejectedSubmission(t *testing.T) {
	m := deadEndManager(t)
	if _, err := m.StartGame("chan-1", LanguageVI); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	result, autoReset, err := m.Submit("chan-1", "user-a", "khong-hop-le")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Accepted {
		t.Fatal("setup: expected rejection (not in dictionary)")
	}
	if autoReset != nil {
		t.Errorf("autoReset = %+v, want nil — a rejected submission must never trigger an auto-reset", autoReset)
	}
}

func TestManager_CheckForceEndGames_ResetsPastThreshold(t *testing.T) {
	// The user's exact requirement: keep the 60-minute Vietnamese-only
	// unconditional force-end, independent of chainability.
	m := testManager(t) // VI: a continuation exists — must reset anyway
	if _, err := m.StartGame("chan-1", LanguageVI); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	m.games["chan-1"].LastActivityAt = time.Now().Add(-90 * time.Minute)

	resets := m.CheckForceEndGames(60 * time.Minute)

	if len(resets) != 1 {
		t.Fatalf("len(resets) = %d, want 1", len(resets))
	}
	if resets[0].ChannelID != "chan-1" {
		t.Errorf("ChannelID = %q, want %q", resets[0].ChannelID, "chan-1")
	}
	if resets[0].Reason != AutoResetForceEnd {
		t.Errorf("Reason = %q, want %q", resets[0].Reason, AutoResetForceEnd)
	}
	if !m.HasActiveGame("chan-1") {
		t.Error("expected a fresh active game in chan-1 after the force-end reset")
	}
}

func TestManager_CheckForceEndGames_DoesNotApplyToEnglish(t *testing.T) {
	m := testManager(t)
	if _, err := m.StartGame("chan-1", LanguageEN); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	m.games["chan-1"].LastActivityAt = time.Now().Add(-90 * time.Minute)

	resets := m.CheckForceEndGames(60 * time.Minute)

	if len(resets) != 0 {
		t.Errorf("resets = %v, want none — force-end is Vietnamese-only", resets)
	}
}

func TestManager_CheckForceEndGames_LeavesRecentGamesAlone(t *testing.T) {
	m := testManager(t)
	if _, err := m.StartGame("chan-1", LanguageVI); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// LastActivityAt defaults to "now" — well within the threshold.

	resets := m.CheckForceEndGames(60 * time.Minute)

	if len(resets) != 0 {
		t.Errorf("resets = %v, want none — game is not past the threshold", resets)
	}
}

func TestManager_CheckForceEndGames_DisabledWhenZero(t *testing.T) {
	m := testManager(t)
	if _, err := m.StartGame("chan-1", LanguageVI); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	m.games["chan-1"].LastActivityAt = time.Now().Add(-24 * time.Hour)

	resets := m.CheckForceEndGames(0)

	if len(resets) != 0 {
		t.Errorf("resets = %v, want none — viForceEndAfter=0 disables the fallback", resets)
	}
}

func TestManager_CheckForceEndGames_NoActiveGames(t *testing.T) {
	m := testManager(t)

	resets := m.CheckForceEndGames(60 * time.Minute)

	if len(resets) != 0 {
		t.Errorf("resets = %v, want none — no games running", resets)
	}
}
