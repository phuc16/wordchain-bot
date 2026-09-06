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
	return NewManager(viDict, enDict, rand.New(rand.NewSource(0)), time.Hour, time.Hour) // long timeouts: these tests never wait for a real timer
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
	m := NewManager(viDict, enDict, rand.New(rand.NewSource(0)), 30*time.Millisecond, time.Hour)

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
	m := NewManager(viDict, enDict, rand.New(rand.NewSource(0)), 30*time.Millisecond, time.Hour)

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
