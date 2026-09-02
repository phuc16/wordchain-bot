// internal/wordchain/engine_test.go
package wordchain

import (
	"os"
	"path/filepath"
	"testing"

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

func TestSubmit_VI_DiacriticsMatter(t *testing.T) {
	// Regression test: "về" (return) and "ve" (cicada) are different
	// Vietnamese words distinguished only by tone mark. Comparisons must
	// be diacritic-sensitive, or unrelated words falsely chain/match.
	dict := fixtureDict(t, "con mèo", "mèo béo")
	g := NewGame("chan-1", LanguageVI, "con mèo")

	result := Submit(g, dict, "user-a", "meo beo") // no diacritics — must NOT match "mèo béo"

	if result.Accepted {
		t.Fatal("expected rejection: \"meo beo\" has no diacritics and must not match \"mèo béo\"")
	}
}

func TestSubmit_VI_ToneMarkDistinguishesChain(t *testing.T) {
	// Exact reported bug: "về" (huyền tone, return) chained by "ve" (no
	// tone, cicada) as if they were the same syllable. They must not be.
	dict := fixtureDict(t, "ra vẻ", "ve vãn")
	g := NewGame("chan-1", LanguageVI, "ra về") // seeded directly, bypassing dictionary check

	result := Submit(g, dict, "user-a", "ve vãn")

	if result.Accepted {
		t.Fatal(`expected rejection: "về" (huyền) must not chain-match "ve" (no tone)`)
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
	})

	t.Run("wrong syllable", func(t *testing.T) {
		dict := fixtureDict(t, "con mèo", "béo bụng")
		g := NewGame("chan-1", LanguageVI, "con mèo")

		result := Submit(g, dict, "user-a", "béo bụng")

		want := "❌ Từ phải bắt đầu bằng \"mèo\"."
		if result.Reason != want {
			t.Errorf("Reason = %q, want %q", result.Reason, want)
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
	})

	t.Run("not in dictionary", func(t *testing.T) {
		dict := fixtureDict(t, "con mèo")
		g := NewGame("chan-1", LanguageVI, "con mèo")

		result := Submit(g, dict, "user-a", "mèo hoang")

		want := "❌ Không tìm thấy từ này trong từ điển."
		if result.Reason != want {
			t.Errorf("Reason = %q, want %q", result.Reason, want)
		}
	})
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
