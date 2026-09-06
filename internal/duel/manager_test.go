package duel

import (
	"math/rand"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/phuc16/wordchain-bot/internal/dictionary"
	"github.com/phuc16/wordchain-bot/internal/wordchain"
)

func testDicts(t *testing.T) (vi, en *dictionary.Dictionary) {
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
	return viDict, enDict
}

func testManager(t *testing.T) *Manager {
	t.Helper()
	viDict, enDict := testDicts(t)
	return NewManager(viDict, enDict, rand.New(rand.NewSource(0)), time.Hour, time.Hour, time.Hour) // long timeouts: these tests never wait for a real timer
}

func TestManager_IssueChallenge(t *testing.T) {
	m := testManager(t)

	c, err := m.IssueChallenge("chan-1", "challenger", "opponent", wordchain.LanguageVI)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if c.ChannelID != "chan-1" || c.ChallengerID != "challenger" || c.OpponentID != "opponent" || c.Language != wordchain.LanguageVI {
		t.Errorf("Challenge = %+v, fields don't match input", c)
	}
	if c.ID == "" {
		t.Error("expected a non-empty Challenge.ID")
	}
}

func TestManager_IssueChallenge_RejectsSelfChallenge(t *testing.T) {
	m := testManager(t)

	_, err := m.IssueChallenge("chan-1", "player", "player", wordchain.LanguageVI)
	if err != ErrSelfChallenge {
		t.Errorf("err = %v, want ErrSelfChallenge", err)
	}
}

func TestManager_IssueChallenge_RejectsWhenChallengerBusy(t *testing.T) {
	m := testManager(t)
	if _, err := m.IssueChallenge("chan-1", "a", "b", wordchain.LanguageVI); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	_, err := m.IssueChallenge("chan-1", "a", "c", wordchain.LanguageVI) // "a" already has a pending challenge
	if err != ErrAlreadyBusy {
		t.Errorf("err = %v, want ErrAlreadyBusy", err)
	}
}

func TestManager_IssueChallenge_RejectsWhenOpponentBusy(t *testing.T) {
	m := testManager(t)
	if _, err := m.IssueChallenge("chan-1", "a", "b", wordchain.LanguageVI); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	_, err := m.IssueChallenge("chan-1", "c", "b", wordchain.LanguageVI) // "b" already has a pending challenge
	if err != ErrAlreadyBusy {
		t.Errorf("err = %v, want ErrAlreadyBusy", err)
	}
}

func TestManager_Decline(t *testing.T) {
	m := testManager(t)
	c, err := m.IssueChallenge("chan-1", "a", "b", wordchain.LanguageVI)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if err := m.Decline(c.ID); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Both players should be free again.
	if _, err := m.IssueChallenge("chan-1", "a", "d", wordchain.LanguageVI); err != nil {
		t.Errorf("expected \"a\" to be free after decline, got: %v", err)
	}
}

func TestManager_Decline_NotFound(t *testing.T) {
	m := testManager(t)

	if err := m.Decline("no-such-id"); err != ErrChallengeNotFound {
		t.Errorf("err = %v, want ErrChallengeNotFound", err)
	}
}

func TestManager_Decline_AlreadyResolved(t *testing.T) {
	m := testManager(t)
	c, err := m.IssueChallenge("chan-1", "a", "b", wordchain.LanguageVI)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := m.Decline(c.ID); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if err := m.Decline(c.ID); err != ErrChallengeNotFound {
		t.Errorf("second Decline: err = %v, want ErrChallengeNotFound", err)
	}
}

func TestManager_Expire(t *testing.T) {
	m := testManager(t)
	c, err := m.IssueChallenge("chan-1", "a", "b", wordchain.LanguageVI)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expired, err := m.Expire(c.ID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if expired.ID != c.ID {
		t.Errorf("expired.ID = %q, want %q", expired.ID, c.ID)
	}

	if _, err := m.IssueChallenge("chan-1", "a", "d", wordchain.LanguageVI); err != nil {
		t.Errorf("expected \"a\" to be free after expiry, got: %v", err)
	}
}

func TestManager_Expire_NotFound(t *testing.T) {
	m := testManager(t)

	if _, err := m.Expire("no-such-id"); err != ErrChallengeNotFound {
		t.Errorf("err = %v, want ErrChallengeNotFound", err)
	}
}

func TestManager_IsDuelThread_FalseWhenNoDuel(t *testing.T) {
	m := testManager(t)

	if m.IsDuelThread("thread-1") {
		t.Error("expected false — no duel has been created yet")
	}
}

func TestManager_Peek(t *testing.T) {
	m := testManager(t)
	c, err := m.IssueChallenge("chan-1", "a", "b", wordchain.LanguageVI)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	got, ok := m.Peek(c.ID)
	if !ok {
		t.Fatal("expected Peek to find the pending challenge")
	}
	if got.OpponentID != "b" {
		t.Errorf("OpponentID = %q, want %q", got.OpponentID, "b")
	}

	if err := m.Decline(c.ID); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, ok := m.Peek(c.ID); ok {
		t.Error("expected Peek to find nothing after Decline")
	}
}

func TestManager_OnChallengeExpired_FiresOnRealTimeout(t *testing.T) {
	viDict, enDict := testDicts(t)
	m := NewManager(viDict, enDict, rand.New(rand.NewSource(0)), 30*time.Millisecond, time.Hour, time.Hour)

	fired := make(chan *Challenge, 1)
	m.OnChallengeExpired(func(c *Challenge) { fired <- c })

	c, err := m.IssueChallenge("chan-1", "a", "b", wordchain.LanguageVI)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	select {
	case got := <-fired:
		if got.ID != c.ID {
			t.Errorf("fired challenge ID = %q, want %q", got.ID, c.ID)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for OnChallengeExpired callback")
	}

	// Both players free again after the real timer fired.
	if _, err := m.IssueChallenge("chan-1", "a", "d", wordchain.LanguageVI); err != nil {
		t.Errorf("expected \"a\" to be free after real expiry, got: %v", err)
	}
}

func TestManager_OnChallengeExpired_DoesNotFireAfterDecline(t *testing.T) {
	viDict, enDict := testDicts(t)
	m := NewManager(viDict, enDict, rand.New(rand.NewSource(0)), 30*time.Millisecond, time.Hour, time.Hour)

	fired := make(chan *Challenge, 1)
	m.OnChallengeExpired(func(c *Challenge) { fired <- c })

	c, err := m.IssueChallenge("chan-1", "a", "b", wordchain.LanguageVI)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := m.Decline(c.ID); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	select {
	case got := <-fired:
		t.Fatalf("OnChallengeExpired must not fire after Decline, got %+v", got)
	case <-time.After(100 * time.Millisecond):
		// expected: no callback fires
	}
}

func TestManager_Accept(t *testing.T) {
	m := testManager(t)
	c, err := m.IssueChallenge("chan-1", "challenger", "opponent", wordchain.LanguageVI)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	d, err := m.Accept(c.ID, "thread-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if d.ThreadID != "thread-1" {
		t.Errorf("ThreadID = %q, want %q", d.ThreadID, "thread-1")
	}
	if d.CurrentTurn != "challenger" && d.CurrentTurn != "opponent" {
		t.Errorf("CurrentTurn = %q, want either %q or %q (first turn is a coin flip)", d.CurrentTurn, "challenger", "opponent")
	}
	if len(d.Chain) != 1 {
		t.Errorf("expected a single-word seeded chain, got %v", d.Chain)
	}
	if !m.IsDuelThread("thread-1") {
		t.Error("expected IsDuelThread(thread-1) to be true after Accept")
	}
}

func TestManager_Accept_NotFound(t *testing.T) {
	m := testManager(t)

	if _, err := m.Accept("no-such-id", "thread-1"); err != ErrChallengeNotFound {
		t.Errorf("err = %v, want ErrChallengeNotFound", err)
	}
}

func TestManager_Accept_SeedIsAlwaysChainable(t *testing.T) {
	// The user's exact requirement: the first word must itself be
	// chainable. "phì nhiêu" ends in "nhiêu", which nothing else starts
	// with in this fixture — it must never be picked as the seed.
	dir := t.TempDir()
	viPath := filepath.Join(dir, "vi.txt")
	if err := os.WriteFile(viPath, []byte("con mèo\nmèo béo\nbéo phì\nphì nhiêu\n"), 0o644); err != nil {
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

	for seed := int64(0); seed < 100; seed++ {
		m := NewManager(viDict, enDict, rand.New(rand.NewSource(seed)), time.Hour, time.Hour, time.Hour)
		c, err := m.IssueChallenge("chan-1", "a", "b", wordchain.LanguageVI)
		if err != nil {
			t.Fatalf("rng seed %d: unexpected error: %v", seed, err)
		}
		d, err := m.Accept(c.ID, "thread-1")
		if err != nil {
			t.Fatalf("rng seed %d: unexpected error: %v", seed, err)
		}
		if d.Chain[0] == "phì nhiêu" {
			t.Errorf("rng seed %d: seed word was the dead-end \"phì nhiêu\"", seed)
		}
	}
}

func TestManager_Accept_FirstTurnIsRandomized(t *testing.T) {
	viDict, enDict := testDicts(t)

	sawChallengerFirst, sawOpponentFirst := false, false
	for seed := int64(0); seed < 200; seed++ {
		m := NewManager(viDict, enDict, rand.New(rand.NewSource(seed)), time.Hour, time.Hour, time.Hour)
		c, err := m.IssueChallenge("chan-1", "challenger", "opponent", wordchain.LanguageVI)
		if err != nil {
			t.Fatalf("rng seed %d: unexpected error: %v", seed, err)
		}
		d, err := m.Accept(c.ID, "thread-1")
		if err != nil {
			t.Fatalf("rng seed %d: unexpected error: %v", seed, err)
		}
		switch d.CurrentTurn {
		case "challenger":
			sawChallengerFirst = true
		case "opponent":
			sawOpponentFirst = true
		default:
			t.Fatalf("rng seed %d: CurrentTurn = %q, want challenger or opponent", seed, d.CurrentTurn)
		}
		if sawChallengerFirst && sawOpponentFirst {
			return
		}
	}
	t.Errorf("expected both challenger and opponent to go first across 200 rng seeds, got challengerFirst=%v opponentFirst=%v", sawChallengerFirst, sawOpponentFirst)
}

func TestManager_Submit_AcceptedAdvancesTurn(t *testing.T) {
	m := testManager(t)
	c, err := m.IssueChallenge("chan-1", "challenger", "opponent", wordchain.LanguageEN)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	d, err := m.Accept(c.ID, "thread-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	result, isMove, ended, err := m.Submit("thread-1", d.CurrentTurn, "elephant")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !isMove {
		t.Fatal("expected isMove=true")
	}
	if !result.Accepted {
		t.Fatalf("expected accepted, got rejected: %s", result.Reason)
	}
	if ended != nil {
		t.Errorf("expected the duel to still be ongoing, got ended=%+v", ended)
	}
}

func TestManager_Submit_NoActiveDuel(t *testing.T) {
	m := testManager(t)

	_, _, _, err := m.Submit("no-such-thread", "someone", "word")
	if err != ErrDuelNotFound {
		t.Errorf("err = %v, want ErrDuelNotFound", err)
	}
}

func TestManager_Submit_WrongTurnIsIgnoredNotEnded(t *testing.T) {
	m := testManager(t)
	c, err := m.IssueChallenge("chan-1", "challenger", "opponent", wordchain.LanguageVI)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	d, err := m.Accept(c.ID, "thread-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	notCurrentTurn := d.Opponent(d.CurrentTurn)

	_, isMove, ended, err := m.Submit("thread-1", notCurrentTurn, "mèo béo") // not their turn
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if isMove {
		t.Error("expected isMove=false — it is not this player's turn")
	}
	if ended != nil {
		t.Errorf("expected duel to still be active, got ended=%+v", ended)
	}
	if !m.IsDuelThread("thread-1") {
		t.Error("duel must still be active after an ignored off-turn message")
	}
}

func TestManager_Submit_FirstTwoRejectionsAllowRetryThirdEndsDuel(t *testing.T) {
	m := testManager(t)
	c, err := m.IssueChallenge("chan-1", "challenger", "opponent", wordchain.LanguageEN)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	d, err := m.Accept(c.ID, "thread-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	loser := d.CurrentTurn
	winner := d.Opponent(loser)

	for i := 0; i < 2; i++ {
		result, isMove, ended, err := m.Submit("thread-1", loser, "zzz-not-a-word")
		if err != nil {
			t.Fatalf("attempt %d: unexpected error: %v", i, err)
		}
		if !isMove || result.Accepted {
			t.Fatalf("attempt %d: expected a rejected move, got isMove=%v result=%+v", i, isMove, result)
		}
		if ended != nil {
			t.Fatalf("attempt %d: expected the duel to still be ongoing (retries remain), got ended=%+v", i, ended)
		}
		if !m.IsDuelThread("thread-1") {
			t.Fatalf("attempt %d: duel must still be tracked while retries remain", i)
		}
	}

	result, isMove, ended, err := m.Submit("thread-1", loser, "zzz-not-a-word")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !isMove {
		t.Fatal("expected isMove=true")
	}
	if result.Accepted {
		t.Fatal("expected rejection")
	}
	if ended == nil {
		t.Fatal("expected the 3rd consecutive rejection to end the duel")
	}
	if ended.LoserID != loser {
		t.Errorf("LoserID = %q, want %q", ended.LoserID, loser)
	}
	if ended.WinnerID != winner {
		t.Errorf("WinnerID = %q, want %q", ended.WinnerID, winner)
	}
	if m.IsDuelThread("thread-1") {
		t.Error("expected the duel to be removed from tracking after ending")
	}
	// Both players should be free again.
	if _, err := m.IssueChallenge("chan-2", loser, "someone-else", wordchain.LanguageVI); err != nil {
		t.Errorf("expected the loser to be free after losing, got: %v", err)
	}
}

func TestManager_TimeoutTurn(t *testing.T) {
	m := testManager(t)
	c, err := m.IssueChallenge("chan-1", "challenger", "opponent", wordchain.LanguageVI)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	d, err := m.Accept(c.ID, "thread-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	result, err := m.TimeoutTurn("thread-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.LoserID != d.CurrentTurn {
		t.Errorf("LoserID = %q, want %q (it was their turn)", result.LoserID, d.CurrentTurn)
	}
	if result.Reason != "hết giờ" {
		t.Errorf("Reason = %q, want %q", result.Reason, "hết giờ")
	}
	if m.IsDuelThread("thread-1") {
		t.Error("expected the duel to be removed from tracking after timeout")
	}
}

func TestManager_TimeoutTurn_NotFound(t *testing.T) {
	m := testManager(t)

	if _, err := m.TimeoutTurn("no-such-thread"); err != ErrDuelNotFound {
		t.Errorf("err = %v, want ErrDuelNotFound", err)
	}
}

func TestManager_OnDuelTimeout_FiresOnRealTimeout(t *testing.T) {
	viDict, enDict := testDicts(t)
	m := NewManager(viDict, enDict, rand.New(rand.NewSource(0)), time.Hour, 30*time.Millisecond, time.Hour)

	fired := make(chan DuelResult, 1)
	m.OnDuelTimeout(func(r DuelResult) { fired <- r })

	c, err := m.IssueChallenge("chan-1", "challenger", "opponent", wordchain.LanguageVI)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	d, err := m.Accept(c.ID, "thread-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	select {
	case got := <-fired:
		if got.LoserID != d.CurrentTurn {
			t.Errorf("LoserID = %q, want %q", got.LoserID, d.CurrentTurn)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for OnDuelTimeout callback")
	}
}

func TestManager_OnDuelTimeout_DoesNotFireAfterAcceptedMove(t *testing.T) {
	viDict, enDict := testDicts(t)
	// Short turn timeout, but each accepted move should reset it.
	m := NewManager(viDict, enDict, rand.New(rand.NewSource(0)), time.Hour, 80*time.Millisecond, time.Hour)

	fired := make(chan DuelResult, 1)
	m.OnDuelTimeout(func(r DuelResult) { fired <- r })

	c, err := m.IssueChallenge("chan-1", "challenger", "opponent", wordchain.LanguageVI)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	d, err := m.Accept(c.ID, "thread-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Submit well within the 80ms window to prove the timer was reset,
	// not just slow to fire.
	time.Sleep(20 * time.Millisecond)
	if _, _, ended, err := m.Submit("thread-1", d.CurrentTurn, "mèo béo"); err != nil || ended != nil {
		t.Fatalf("setup: unexpected Submit outcome: ended=%+v err=%v", ended, err)
	}

	select {
	case got := <-fired:
		t.Fatalf("OnDuelTimeout must not fire right after a fresh accepted move, got %+v", got)
	case <-time.After(60 * time.Millisecond):
		// expected: no callback yet (the new 80ms timer for opponent hasn't elapsed)
	}
}

func TestManager_OnTurnWarning_FiresBeforeTimeout(t *testing.T) {
	viDict, enDict := testDicts(t)
	m := NewManager(viDict, enDict, rand.New(rand.NewSource(0)), time.Hour, 100*time.Millisecond, 40*time.Millisecond)

	warned := make(chan struct {
		threadID, userID string
	}, 1)
	m.OnTurnWarning(func(threadID, userID string) {
		warned <- struct{ threadID, userID string }{threadID, userID}
	})
	timedOut := make(chan DuelResult, 1)
	m.OnDuelTimeout(func(r DuelResult) { timedOut <- r })

	c, err := m.IssueChallenge("chan-1", "challenger", "opponent", wordchain.LanguageVI)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	d, err := m.Accept(c.ID, "thread-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	select {
	case got := <-warned:
		if got.threadID != "thread-1" {
			t.Errorf("threadID = %q, want %q", got.threadID, "thread-1")
		}
		if got.userID != d.CurrentTurn {
			t.Errorf("userID = %q, want %q (the current player)", got.userID, d.CurrentTurn)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for OnTurnWarning callback")
	}

	// The warning must fire strictly before the timeout, not instead of it.
	select {
	case <-timedOut:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for the turn to still time out after the warning")
	}
}

func TestManager_OnTurnWarning_SkippedWhenTurnTimeoutTooShort(t *testing.T) {
	// turnTimeout <= turnWarningThreshold: no meaningful "time remaining"
	// to warn about, so no warning timer should ever be armed.
	viDict, enDict := testDicts(t)
	m := NewManager(viDict, enDict, rand.New(rand.NewSource(0)), time.Hour, 30*time.Millisecond, 10*time.Second)

	warned := make(chan struct{}, 1)
	m.OnTurnWarning(func(threadID, userID string) { warned <- struct{}{} })

	c, err := m.IssueChallenge("chan-1", "challenger", "opponent", wordchain.LanguageVI)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := m.Accept(c.ID, "thread-1"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	select {
	case <-warned:
		t.Fatal("OnTurnWarning must not fire when turnTimeout <= turnWarningThreshold")
	case <-time.After(100 * time.Millisecond):
		// expected: no callback (the 30ms turn timeout has already
		// elapsed by now with no warning ever armed)
	}
}

func TestManager_OnTurnWarning_DoesNotFireAfterAcceptedMoveBeforeThreshold(t *testing.T) {
	// If the turn is won before the warning mark, the stale warning timer
	// (already scheduled at Accept time) must not fire. Timeline (t=0 at
	// Accept, turnTimeout=200ms, threshold=80ms so warnings fire 120ms
	// after they're armed): the OLD warning (armed at Accept) would fire
	// at t=120ms if left running. The move lands at t=60ms, well before
	// that, and arms a NEW warning that fires at t=60+120=180ms. The
	// observation window below (t=60ms..150ms) sits strictly after the
	// old deadline and strictly before the new one.
	viDict, enDict := testDicts(t)
	m := NewManager(viDict, enDict, rand.New(rand.NewSource(0)), time.Hour, 200*time.Millisecond, 80*time.Millisecond)

	warned := make(chan struct{}, 1)
	m.OnTurnWarning(func(threadID, userID string) { warned <- struct{}{} })

	c, err := m.IssueChallenge("chan-1", "challenger", "opponent", wordchain.LanguageEN)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	d, err := m.Accept(c.ID, "thread-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// The fixture chains apple->elephant->tiger; pick whichever move is
	// valid from whatever seed word actually got picked.
	next := "elephant"
	if d.Chain[0] == "elephant" {
		next = "tiger"
	}

	time.Sleep(60 * time.Millisecond)
	if result, _, ended, err := m.Submit("thread-1", d.CurrentTurn, next); err != nil || ended != nil || !result.Accepted {
		t.Fatalf("setup: unexpected Submit outcome: result=%+v ended=%+v err=%v", result, ended, err)
	}

	select {
	case <-warned:
		t.Fatal("stale warning timer from the first turn must not fire after the turn already advanced")
	case <-time.After(90 * time.Millisecond):
		// expected: neither the stale old-turn warning (due at t=120ms,
		// already passed) nor the legitimate new-turn warning (due at
		// t=180ms, not yet reached) has fired.
	}
}

func TestManager_Submit_RetryDoesNotResetTimer(t *testing.T) {
	// A wrong-but-retriable guess must not push the turn deadline back —
	// only an accepted move rearms the timer. Timeline (t=0 at Accept):
	// correct (untouched) deadline fires at t=150ms; a buggy rearm-on-
	// retry would instead fire at t=40ms(submit)+150ms=190ms. The two
	// select windows below straddle that 40ms gap.
	viDict, enDict := testDicts(t)
	m := NewManager(viDict, enDict, rand.New(rand.NewSource(0)), time.Hour, 150*time.Millisecond, time.Hour)

	fired := make(chan DuelResult, 1)
	m.OnDuelTimeout(func(r DuelResult) { fired <- r })

	c, err := m.IssueChallenge("chan-1", "challenger", "opponent", wordchain.LanguageVI)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	d, err := m.Accept(c.ID, "thread-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	time.Sleep(40 * time.Millisecond)
	result, isMove, ended, err := m.Submit("thread-1", d.CurrentTurn, "xyz abc") // wrong, but retriable (1st miss)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !isMove || result.Accepted || result.Ended {
		t.Fatalf("setup: expected a retriable rejection, got isMove=%v result=%+v ended=%+v", isMove, result, ended)
	}

	// Sanity: nothing fires immediately.
	select {
	case got := <-fired:
		t.Fatalf("fired too early: %+v", got)
	case <-time.After(60 * time.Millisecond): // t=~100ms
	}

	// The correct (untouched) deadline is t=150ms — must fire before
	// t=190ms, the deadline a buggy rearm would have produced instead.
	select {
	case got := <-fired:
		if got.LoserID != d.CurrentTurn {
			t.Errorf("LoserID = %q, want %q", got.LoserID, d.CurrentTurn)
		}
	case <-time.After(70 * time.Millisecond): // t=~170ms
		t.Fatal("expected the original turn timer to still fire by its untouched deadline — a retry must not reset it")
	}
}

func TestManager_FireTimeout_StaleSequenceIsNoOp(t *testing.T) {
	m := testManager(t)
	c, err := m.IssueChallenge("chan-1", "challenger", "opponent", wordchain.LanguageVI)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	d, err := m.Accept(c.ID, "thread-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	staleSeq := d.turnSeq // the sequence armed at Accept time

	// Advance the turn via an accepted move — this arms a NEW timer with a
	// bumped turnSeq, simulating "a move landed before the old timer's
	// fire acquired the lock."
	if _, _, ended, err := m.Submit("thread-1", d.CurrentTurn, "mèo béo"); err != nil || ended != nil {
		t.Fatalf("setup: unexpected Submit outcome: ended=%+v err=%v", ended, err)
	}

	fired := make(chan DuelResult, 1)
	m.OnDuelTimeout(func(r DuelResult) { fired <- r })

	// Simulate the stale timer's goroutine finally acquiring the lock,
	// using the OLD sequence number from before the move.
	m.fireTimeout("thread-1", staleSeq)

	select {
	case got := <-fired:
		t.Fatalf("stale timer fire must be a no-op, got callback fired with %+v", got)
	case <-time.After(50 * time.Millisecond):
		// expected: no callback
	}
	if !m.IsDuelThread("thread-1") {
		t.Error("duel must still be active — the stale fire must not have ended it")
	}
}
