// internal/wordchain/manager_test.go
package wordchain

import (
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"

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

	return NewManager(viDict, enDict, rand.New(rand.NewSource(0)), 0)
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

// mixedDeadEndManager builds a Manager whose VI dictionary has a chain of
// 3 chainable words plus one that is a dead end as a seed ("phì nhiêu" —
// nothing else starts with "nhiêu"), and similarly for EN ("tiger" — ends
// in "r", nothing starts with "r"). Used to verify that seeding retries
// away from a dead-end pick.
func mixedDeadEndManager(t *testing.T, rngSeed int64) *Manager {
	t.Helper()
	dir := t.TempDir()

	viPath := filepath.Join(dir, "vi.txt")
	if err := os.WriteFile(viPath, []byte("con mèo\nmèo béo\nbéo phì\nphì nhiêu\n"), 0o644); err != nil {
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

	return NewManager(viDict, enDict, rand.New(rand.NewSource(rngSeed)), 0)
}

func TestManager_StartGame_SeedIsAlwaysChainable(t *testing.T) {
	// The user's exact requirement: the very first word a game starts with
	// must itself be chainable — a game must never start already stuck.
	for seed := int64(0); seed < 100; seed++ {
		m := mixedDeadEndManager(t, seed)

		viGame, err := m.StartGame("vi-chan", LanguageVI)
		if err != nil {
			t.Fatalf("rng seed %d: unexpected error: %v", seed, err)
		}
		if !CanChain(viGame, m.dicts[LanguageVI]) {
			t.Errorf("rng seed %d: VI seed word %q is not chainable", seed, viGame.Chain[0])
		}

		enGame, err := m.StartGame("en-chan", LanguageEN)
		if err != nil {
			t.Fatalf("rng seed %d: unexpected error: %v", seed, err)
		}
		if !CanChain(enGame, m.dicts[LanguageEN]) {
			t.Errorf("rng seed %d: EN seed word %q is not chainable", seed, enGame.Chain[0])
		}
	}
}

func TestManager_ResetGame_NewSeedIsAlwaysChainable(t *testing.T) {
	for seed := int64(0); seed < 100; seed++ {
		m := mixedDeadEndManager(t, seed)
		if _, err := m.StartGame("chan-1", LanguageVI); err != nil {
			t.Fatalf("rng seed %d: unexpected error: %v", seed, err)
		}

		_, newGame, err := m.ResetGame("chan-1")
		if err != nil {
			t.Fatalf("rng seed %d: unexpected error: %v", seed, err)
		}
		if !CanChain(newGame, m.dicts[LanguageVI]) {
			t.Errorf("rng seed %d: reset seed word %q is not chainable", seed, newGame.Chain[0])
		}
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

	return NewManager(viDict, enDict, rand.New(rand.NewSource(0)), 0)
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

// managerWithFailThreshold builds a Manager like testManager (a
// continuation always remains available, so acceptances don't trigger the
// dead-end path and interfere with these tests), but with a configurable
// maxFailedAttempts instead of the disabled (0) default.
func managerWithFailThreshold(t *testing.T, maxFailedAttempts int) *Manager {
	t.Helper()
	dir := t.TempDir()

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

	return NewManager(viDict, enDict, rand.New(rand.NewSource(0)), maxFailedAttempts)
}

func TestManager_Submit_TooManyFailedAttempts_VI(t *testing.T) {
	// The user's exact requirement: reset once everyone has failed to
	// chain the word N times in a row, regardless of elapsed wall-clock
	// time — replacing the old flat force-end timer.
	m := managerWithFailThreshold(t, 3)
	if _, err := m.StartGame("chan-1", LanguageVI); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var lastAutoReset *AutoReset
	for i := 0; i < 3; i++ {
		_, autoReset, err := m.Submit("chan-1", "user-a", "khong-hop-le")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		lastAutoReset = autoReset
	}

	if lastAutoReset == nil {
		t.Fatal("expected a non-nil AutoReset after 3 consecutive failed attempts")
	}
	if lastAutoReset.Reason != AutoResetTooManyFailures {
		t.Errorf("Reason = %q, want %q", lastAutoReset.Reason, AutoResetTooManyFailures)
	}
	if !m.HasActiveGame("chan-1") {
		t.Error("expected a fresh active game in chan-1 after the too-many-failures reset")
	}
}

func TestManager_Submit_TooManyFailedAttempts_EN(t *testing.T) {
	m := managerWithFailThreshold(t, 2)
	if _, err := m.StartGame("chan-1", LanguageEN); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if _, _, err := m.Submit("chan-1", "user-a", "zzz-not-a-word"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	_, autoReset, err := m.Submit("chan-1", "user-a", "zzz-not-a-word-2")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if autoReset == nil {
		t.Fatal("expected a non-nil AutoReset after 2 consecutive failed attempts")
	}
	if autoReset.Reason != AutoResetTooManyFailures {
		t.Errorf("Reason = %q, want %q", autoReset.Reason, AutoResetTooManyFailures)
	}
}

func TestManager_Submit_FailedAttemptsResetOnAccept(t *testing.T) {
	m := managerWithFailThreshold(t, 3)
	if _, err := m.StartGame("chan-1", LanguageVI); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Two failed attempts, then an accepted word: the streak must reset to
	// 0 rather than carrying over, so two MORE failures afterward should
	// not yet trigger a reset (2 < 3), even though 2 + 2 >= 3.
	for i := 0; i < 2; i++ {
		if _, _, err := m.Submit("chan-1", "user-a", "khong-hop-le"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if result, autoReset, err := m.Submit("chan-1", "user-a", "mèo béo"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	} else if !result.Accepted {
		t.Fatalf("setup: expected accepted, got rejected: %s", result.Reason)
	} else if autoReset != nil {
		t.Fatalf("setup: unexpected auto-reset on acceptance: %+v", autoReset)
	}

	for i := 0; i < 2; i++ {
		_, autoReset, err := m.Submit("chan-1", "user-b", "khong-hop-le")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if autoReset != nil {
			t.Fatalf("expected no auto-reset yet (streak reset by the acceptance), got %+v", autoReset)
		}
	}
	if !m.HasActiveGame("chan-1") {
		t.Error("expected the game to still be active")
	}
}

func TestManager_Submit_SamePlayerRejectionDoesNotCountTowardFailedAttempts(t *testing.T) {
	// Same-player rejections aren't a wrong word — just the same player
	// trying again before someone else's turn — so they must never count
	// down toward the auto-reset threshold.
	m := managerWithFailThreshold(t, 2)
	if _, err := m.StartGame("chan-1", LanguageVI); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result, _, err := m.Submit("chan-1", "user-a", "mèo béo"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	} else if !result.Accepted {
		t.Fatalf("setup: expected accepted, got rejected: %s", result.Reason)
	}

	// user-a immediately tries again, repeatedly — well past the
	// threshold of 2 — and none of it should ever trigger an auto-reset.
	for i := 0; i < 5; i++ {
		result, autoReset, err := m.Submit("chan-1", "user-a", "béo phì")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if result.Accepted {
			t.Fatalf("setup: expected same-player rejection, got accepted")
		}
		if result.Kind != RejectSamePlayer {
			t.Fatalf("setup: expected RejectSamePlayer, got %q", result.Kind)
		}
		if autoReset != nil {
			t.Fatalf("attempt %d: expected no auto-reset from same-player rejections, got %+v", i, autoReset)
		}
		if strings.Contains(result.Reason, "còn") {
			t.Errorf("attempt %d: Reason = %q, must not be annotated with a remaining-attempts countdown", i, result.Reason)
		}
	}
	if !m.HasActiveGame("chan-1") {
		t.Error("expected the game to still be active")
	}
}

func TestManager_Submit_FailedAttemptsDisabledWhenZero(t *testing.T) {
	m := managerWithFailThreshold(t, 0)
	if _, err := m.StartGame("chan-1", LanguageVI); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	for i := 0; i < 50; i++ {
		_, autoReset, err := m.Submit("chan-1", "user-a", "khong-hop-le")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if autoReset != nil {
			t.Fatalf("maxFailedAttempts=0 must disable this reset entirely, got %+v", autoReset)
		}
	}
}

func TestManager_Submit_RejectionMessageShowsRemainingAttempts(t *testing.T) {
	m := managerWithFailThreshold(t, 3)
	if _, err := m.StartGame("chan-1", LanguageVI); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	result, _, err := m.Submit("chan-1", "user-a", "khong-hop-le")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(result.Reason, "2") {
		t.Errorf("Reason = %q, want it to mention 2 remaining attempts", result.Reason)
	}
}
