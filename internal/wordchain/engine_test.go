// internal/wordchain/engine_test.go
package wordchain

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/phuc16/wordchain-bot/internal/dictionary"
)

func fixtureDict(t *testing.T, lines ...string) *dictionary.Dictionary {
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

func TestSubmit_VI_ValidChain(t *testing.T) {
	dict := fixtureDict(t, "con mèo", "mèo béo")
	g := NewGame("chan-1", LanguageVI, "con mèo")

	result := Submit(g, dict, "user-a", "mèo béo")

	if !result.Accepted {
		t.Fatalf("expected accepted, got rejected: %s", result.Reason)
	}
	if len(g.Chain) != 2 || g.Chain[1] != "mèo béo" {
		t.Errorf("Chain = %v, want [\"con mèo\" \"mèo béo\"]", g.Chain)
	}
	if g.LastPlayerID != "user-a" {
		t.Errorf("LastPlayerID = %q, want %q", g.LastPlayerID, "user-a")
	}
	if g.Contributions["user-a"] != 1 {
		t.Errorf("Contributions[user-a] = %d, want 1", g.Contributions["user-a"])
	}
}

func TestSubmit_VI_WrongStartingSyllable(t *testing.T) {
	dict := fixtureDict(t, "con mèo", "béo bụng")
	g := NewGame("chan-1", LanguageVI, "con mèo")

	result := Submit(g, dict, "user-a", "béo bụng")

	if result.Accepted {
		t.Fatal("expected rejection for mismatched starting syllable")
	}
	if len(g.Chain) != 1 {
		t.Errorf("Chain should be unchanged on rejection, got %v", g.Chain)
	}
}

func TestSubmit_VI_WrongStartingSyllable_MessageShowsRealDiacritics(t *testing.T) {
	// Regression test: comparison is diacritic-insensitive, but the
	// rejection message must show the previous word's ACTUAL syllable
	// (with correct diacritics, e.g. "nhựa"), not the stripped comparison
	// form ("nhua") — matching a real word is what players expect to see.
	dict := fixtureDict(t, "vỏ nhựa", "con mèo")
	g := NewGame("chan-1", LanguageVI, "vỏ nhựa")

	result := Submit(g, dict, "user-a", "con mèo")

	want := "❌ Từ phải bắt đầu bằng \"nhựa\"."
	if result.Reason != want {
		t.Errorf("Reason = %q, want %q", result.Reason, want)
	}
}

func TestSubmit_VI_AlreadyUsed(t *testing.T) {
	dict := fixtureDict(t, "con mèo", "mèo béo")
	g := NewGame("chan-1", LanguageVI, "con mèo")

	first := Submit(g, dict, "user-a", "mèo béo")
	if !first.Accepted {
		t.Fatalf("setup: expected first submit accepted, got %s", first.Reason)
	}

	g.Chain = append(g.Chain, "béo bụng") // pretend chain continued elsewhere
	result := Submit(g, dict, "user-b", "mèo béo")

	if result.Accepted {
		t.Fatal("expected rejection for already-used word")
	}
}

func TestSubmit_SamePlayerTwiceInARow(t *testing.T) {
	dict := fixtureDict(t, "con mèo", "mèo béo")
	g := NewGame("chan-1", LanguageVI, "con mèo")

	first := Submit(g, dict, "user-a", "mèo béo")
	if !first.Accepted {
		t.Fatalf("setup: expected first submit accepted, got %s", first.Reason)
	}

	result := Submit(g, dict, "user-a", "béo bụng")

	if result.Accepted {
		t.Fatal("expected rejection: same player cannot go twice in a row")
	}
}

func TestSubmit_NotInDictionary(t *testing.T) {
	dict := fixtureDict(t, "con mèo")
	g := NewGame("chan-1", LanguageVI, "con mèo")

	result := Submit(g, dict, "user-a", "mèo hoang")

	if result.Accepted {
		t.Fatal("expected rejection: word not in dictionary")
	}
}

func TestSubmit_VI_DiacriticInsensitiveMatch(t *testing.T) {
	dict := fixtureDict(t, "con mèo", "mèo béo")
	g := NewGame("chan-1", LanguageVI, "con mèo")

	result := Submit(g, dict, "user-a", "meo beo") // no diacritics, still matches "mèo béo"

	if !result.Accepted {
		t.Fatalf("expected diacritic-insensitive match to be accepted, got: %s", result.Reason)
	}
	if g.Chain[1] != "meo beo" {
		t.Errorf("Chain should preserve the submitted display form, got %v", g.Chain)
	}
}

func TestSubmit_EN_ValidChain(t *testing.T) {
	dict := fixtureDict(t, "apple", "elephant")
	g := NewGame("chan-1", LanguageEN, "apple")

	result := Submit(g, dict, "user-a", "elephant")

	if !result.Accepted {
		t.Fatalf("expected accepted, got rejected: %s", result.Reason)
	}
}

func TestSubmit_EN_WrongStartingLetter(t *testing.T) {
	dict := fixtureDict(t, "apple", "banana")
	g := NewGame("chan-1", LanguageEN, "apple")

	result := Submit(g, dict, "user-a", "banana")

	if result.Accepted {
		t.Fatal("expected rejection for mismatched starting letter")
	}
}

func TestSubmit_EN_RejectsDiacritics(t *testing.T) {
	// Regression test: reported live — "Tày" (a Vietnamese proper noun) was
	// accepted in an English game because stripping its diacritic produces
	// "tay", a real English dictionary word. Even though "Tày" would
	// otherwise chain-match (starts with the letter the previous word ends
	// in) and "tay" is in the dictionary, English submissions must be
	// rejected outright if they contain any non-ASCII character.
	dict := fixtureDict(t, "elephant", "tay")
	g := NewGame("chan-1", LanguageEN, "elephant") // ends in "t"

	result := Submit(g, dict, "user-a", "Tày")

	if result.Accepted {
		t.Fatal(`expected rejection: "Tày" contains a diacritic and must not be accepted as English`)
	}
	if len(g.Chain) != 1 {
		t.Errorf("Chain should be unchanged on rejection, got %v", g.Chain)
	}
}

func TestSubmit_RejectionReasons(t *testing.T) {
	t.Run("same player", func(t *testing.T) {
		dict := fixtureDict(t, "con mèo", "mèo béo")
		g := NewGame("chan-1", LanguageVI, "con mèo")

		first := Submit(g, dict, "user-a", "mèo béo")
		if !first.Accepted {
			t.Fatalf("setup: expected first submit accepted, got %s", first.Reason)
		}

		result := Submit(g, dict, "user-a", "béo bụng")

		want := "❌ Bạn vừa nối rồi, hãy đợi người khác nối tiếp."
		if result.Reason != want {
			t.Errorf("Reason = %q, want %q", result.Reason, want)
		}
		if result.Kind != RejectSamePlayer {
			t.Errorf("Kind = %q, want %q", result.Kind, RejectSamePlayer)
		}
	})

	t.Run("wrong syllable", func(t *testing.T) {
		dict := fixtureDict(t, "con mèo", "béo bụng")
		g := NewGame("chan-1", LanguageVI, "con mèo")

		result := Submit(g, dict, "user-a", "béo bụng")

		want := "❌ Từ phải bắt đầu bằng \"mèo\"."
		if result.Reason != want {
			t.Errorf("Reason = %q, want %q", result.Reason, want)
		}
		if result.Kind != RejectChainMismatch {
			t.Errorf("Kind = %q, want %q", result.Kind, RejectChainMismatch)
		}
	})

	t.Run("already used", func(t *testing.T) {
		dict := fixtureDict(t, "con mèo", "mèo béo", "béo mèo")
		g := NewGame("chan-1", LanguageVI, "con mèo")

		first := Submit(g, dict, "user-a", "mèo béo")
		if !first.Accepted {
			t.Fatalf("setup: expected first submit accepted, got %s", first.Reason)
		}
		second := Submit(g, dict, "user-b", "béo mèo")
		if !second.Accepted {
			t.Fatalf("setup: expected second submit accepted, got %s", second.Reason)
		}

		// "mèo béo" is syllable-valid here (prev "béo mèo" ends in "meo",
		// which matches "mèo béo"'s starting syllable) but was already used.
		result := Submit(g, dict, "user-a", "mèo béo")

		want := "❌ Từ này đã được dùng trong ván này rồi."
		if result.Reason != want {
			t.Errorf("Reason = %q, want %q", result.Reason, want)
		}
		if result.Kind != RejectAlreadyUsed {
			t.Errorf("Kind = %q, want %q", result.Kind, RejectAlreadyUsed)
		}
	})

	t.Run("not in dictionary", func(t *testing.T) {
		dict := fixtureDict(t, "con mèo")
		g := NewGame("chan-1", LanguageVI, "con mèo")

		result := Submit(g, dict, "user-a", "mèo hoang")

		want := "❌ Không tìm thấy từ này trong từ điển."
		if result.Reason != want {
			t.Errorf("Reason = %q, want %q", result.Reason, want)
		}
		if result.Kind != RejectNotInDictionary {
			t.Errorf("Kind = %q, want %q", result.Kind, RejectNotInDictionary)
		}
	})
}

func TestSubmit_Accepted_KindIsEmpty(t *testing.T) {
	dict := fixtureDict(t, "con mèo", "mèo béo")
	g := NewGame("chan-1", LanguageVI, "con mèo")

	result := Submit(g, dict, "user-a", "mèo béo")

	if !result.Accepted {
		t.Fatalf("expected accepted, got rejected: %s", result.Reason)
	}
	if result.Kind != "" {
		t.Errorf("Kind = %q, want empty on acceptance", result.Kind)
	}
}

func TestSubmit_RulePrecedence_SamePlayerBeforeOtherRules(t *testing.T) {
	dict := fixtureDict(t, "con mèo", "mèo béo")
	g := NewGame("chan-1", LanguageVI, "con mèo")

	first := Submit(g, dict, "user-a", "mèo béo")
	if !first.Accepted {
		t.Fatalf("setup: expected first submit accepted, got %s", first.Reason)
	}

	// user-a submits again, immediately after their own turn: the word is
	// already used AND has the wrong starting syllable (prev chain word is
	// now "mèo béo", whose last syllable is "béo", but the candidate starts
	// with "mèo"). The same-player rule must win since it's checked first.
	result := Submit(g, dict, "user-a", "mèo béo")

	if result.Accepted {
		t.Fatal("expected rejection")
	}
	want := "❌ Bạn vừa nối rồi, hãy đợi người khác nối tiếp."
	if result.Reason != want {
		t.Errorf("Reason = %q, want %q (same-player rule should take precedence)", result.Reason, want)
	}
}

func TestGame_Summary(t *testing.T) {
	dict := fixtureDict(t, "con mèo", "mèo béo", "béo bụng")
	g := NewGame("chan-1", LanguageVI, "con mèo")
	Submit(g, dict, "user-a", "mèo béo")
	Submit(g, dict, "user-b", "béo bụng")

	summary := g.Summary()

	if summary.ChainLength != 3 {
		t.Errorf("ChainLength = %d, want 3", summary.ChainLength)
	}
	if summary.Contributions["user-a"] != 1 || summary.Contributions["user-b"] != 1 {
		t.Errorf("Contributions = %v, want each contributor at 1", summary.Contributions)
	}
}

func TestNewGame_SetsInitialActivity(t *testing.T) {
	before := time.Now()
	g := NewGame("chan-1", LanguageVI, "con mèo")
	after := time.Now()

	if g.LastActivityAt.Before(before) || g.LastActivityAt.After(after) {
		t.Errorf("LastActivityAt = %v, want between %v and %v", g.LastActivityAt, before, after)
	}
}

func TestSubmit_AcceptedUpdatesLastActivity(t *testing.T) {
	dict := fixtureDict(t, "con mèo", "mèo béo")
	g := NewGame("chan-1", LanguageVI, "con mèo")
	g.LastActivityAt = time.Now().Add(-10 * time.Minute) // simulate an idle game

	result := Submit(g, dict, "user-a", "mèo béo")
	if !result.Accepted {
		t.Fatalf("setup: expected accepted, got rejected: %s", result.Reason)
	}

	if time.Since(g.LastActivityAt) > time.Second {
		t.Errorf("LastActivityAt = %v, want it refreshed to ~now on accepted submission", g.LastActivityAt)
	}
}

func TestSubmit_RejectedDoesNotUpdateLastActivity(t *testing.T) {
	dict := fixtureDict(t, "con mèo")
	g := NewGame("chan-1", LanguageVI, "con mèo")
	stale := time.Now().Add(-10 * time.Minute)
	g.LastActivityAt = stale

	result := Submit(g, dict, "user-a", "mèo hoang") // not in dictionary
	if result.Accepted {
		t.Fatal("setup: expected rejection")
	}

	if !g.LastActivityAt.Equal(stale) {
		t.Errorf("LastActivityAt changed on a rejected submission, want unchanged at %v, got %v", stale, g.LastActivityAt)
	}
}
