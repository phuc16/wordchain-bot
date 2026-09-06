package duel

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/phuc16/wordchain-bot/internal/dictionary"
	"github.com/phuc16/wordchain-bot/internal/wordchain"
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

func TestNewDuel(t *testing.T) {
	d := NewDuel("thread-1", wordchain.LanguageVI, "challenger", "opponent", "con mèo")

	if len(d.Chain) != 1 || d.Chain[0] != "con mèo" {
		t.Errorf("Chain = %v, want [\"con mèo\"]", d.Chain)
	}
	if d.CurrentTurn != "challenger" {
		t.Errorf("CurrentTurn = %q, want %q (challenger goes first)", d.CurrentTurn, "challenger")
	}
	if d.Players != [2]string{"challenger", "opponent"} {
		t.Errorf("Players = %v, want [challenger opponent]", d.Players)
	}
}

func TestDuel_Opponent(t *testing.T) {
	d := NewDuel("thread-1", wordchain.LanguageVI, "challenger", "opponent", "con mèo")

	if got := d.Opponent("challenger"); got != "opponent" {
		t.Errorf("Opponent(challenger) = %q, want %q", got, "opponent")
	}
	if got := d.Opponent("opponent"); got != "challenger" {
		t.Errorf("Opponent(opponent) = %q, want %q", got, "challenger")
	}
}

func TestSubmit_WrongTurnIsIgnored(t *testing.T) {
	dict := fixtureDict(t, "con mèo", "mèo béo")
	d := NewDuel("thread-1", wordchain.LanguageVI, "challenger", "opponent", "con mèo")

	result, isMove := Submit(d, dict, "opponent", "mèo béo") // not opponent's turn yet

	if isMove {
		t.Fatal("expected isMove=false — it's not opponent's turn")
	}
	if result.Accepted {
		t.Error("expected zero-value result when ignored")
	}
	if len(d.Chain) != 1 {
		t.Errorf("Chain should be unchanged, got %v", d.Chain)
	}
}

func TestSubmit_VI_AcceptedAdvancesTurn(t *testing.T) {
	dict := fixtureDict(t, "con mèo", "mèo béo")
	d := NewDuel("thread-1", wordchain.LanguageVI, "challenger", "opponent", "con mèo")

	result, isMove := Submit(d, dict, "challenger", "mèo béo")

	if !isMove {
		t.Fatal("expected isMove=true")
	}
	if !result.Accepted {
		t.Fatalf("expected accepted, got rejected: %s", result.Reason)
	}
	if len(d.Chain) != 2 || d.Chain[1] != "mèo béo" {
		t.Errorf("Chain = %v, want [\"con mèo\" \"mèo béo\"]", d.Chain)
	}
	if d.CurrentTurn != "opponent" {
		t.Errorf("CurrentTurn = %q, want %q", d.CurrentTurn, "opponent")
	}
	if d.Contributions["challenger"] != 1 {
		t.Errorf("Contributions[challenger] = %d, want 1", d.Contributions["challenger"])
	}
}

func TestSubmit_VI_DiacriticsMustMatchExactly(t *testing.T) {
	// The user's exact requirement: strict mode checks Vietnamese accents.
	// "về" (huyền tone) must NOT be satisfied by a submission missing or
	// using the wrong diacritic.
	dict := fixtureDict(t, "ra về", "ve vãn")
	d := NewDuel("thread-1", wordchain.LanguageVI, "challenger", "opponent", "ra về")

	result, isMove := Submit(d, dict, "challenger", "ve vãn") // "ve", not "về"

	if !isMove {
		t.Fatal("expected isMove=true (it is challenger's turn)")
	}
	if result.Accepted {
		t.Fatal(`expected rejection: "về" (huyền) must not be satisfied by "ve" (no tone)`)
	}
	if len(d.Chain) != 1 {
		t.Errorf("Chain should be unchanged on rejection, got %v", d.Chain)
	}
}

func TestSubmit_VI_WrongSyllableCount(t *testing.T) {
	dict := fixtureDict(t, "con mèo", "mèo")
	d := NewDuel("thread-1", wordchain.LanguageVI, "challenger", "opponent", "con mèo")

	result, isMove := Submit(d, dict, "challenger", "mèo")

	if !isMove {
		t.Fatal("expected isMove=true")
	}
	if result.Accepted {
		t.Fatal("expected rejection: must be exactly 2 syllables")
	}
}

func TestSubmit_VI_AlreadyUsed(t *testing.T) {
	dict := fixtureDict(t, "con mèo", "mèo béo", "béo mèo")
	d := NewDuel("thread-1", wordchain.LanguageVI, "challenger", "opponent", "con mèo")

	first, _ := Submit(d, dict, "challenger", "mèo béo")
	if !first.Accepted {
		t.Fatalf("setup: expected accepted, got rejected: %s", first.Reason)
	}
	second, _ := Submit(d, dict, "opponent", "béo mèo")
	if !second.Accepted {
		t.Fatalf("setup: expected accepted, got rejected: %s", second.Reason)
	}

	result, isMove := Submit(d, dict, "challenger", "mèo béo") // already used

	if !isMove {
		t.Fatal("expected isMove=true")
	}
	if result.Accepted {
		t.Fatal("expected rejection: word already used in this duel")
	}
}

func TestSubmit_VI_NotInDictionary(t *testing.T) {
	dict := fixtureDict(t, "con mèo")
	d := NewDuel("thread-1", wordchain.LanguageVI, "challenger", "opponent", "con mèo")

	result, isMove := Submit(d, dict, "challenger", "mèo hoang")

	if !isMove {
		t.Fatal("expected isMove=true")
	}
	if result.Accepted {
		t.Fatal("expected rejection: not in dictionary")
	}
}

func TestSubmit_EN_ValidChain(t *testing.T) {
	dict := fixtureDict(t, "apple", "elephant")
	d := NewDuel("thread-1", wordchain.LanguageEN, "challenger", "opponent", "apple")

	result, isMove := Submit(d, dict, "challenger", "elephant")

	if !isMove {
		t.Fatal("expected isMove=true")
	}
	if !result.Accepted {
		t.Fatalf("expected accepted, got rejected: %s", result.Reason)
	}
}

func TestSubmit_EN_WrongStartingLetter(t *testing.T) {
	dict := fixtureDict(t, "apple", "banana")
	d := NewDuel("thread-1", wordchain.LanguageEN, "challenger", "opponent", "apple")

	result, isMove := Submit(d, dict, "challenger", "banana")

	if !isMove {
		t.Fatal("expected isMove=true")
	}
	if result.Accepted {
		t.Fatal("expected rejection: wrong starting letter")
	}
}

func TestSubmit_EN_RejectsDiacritics(t *testing.T) {
	dict := fixtureDict(t, "elephant", "tay")
	d := NewDuel("thread-1", wordchain.LanguageEN, "challenger", "opponent", "elephant")

	result, isMove := Submit(d, dict, "challenger", "Tày")

	if !isMove {
		t.Fatal("expected isMove=true")
	}
	if result.Accepted {
		t.Fatal(`expected rejection: "Tày" contains a diacritic and must not be accepted as English`)
	}
}

func TestDuel_Result(t *testing.T) {
	dict := fixtureDict(t, "con mèo", "mèo béo")
	d := NewDuel("thread-1", wordchain.LanguageVI, "challenger", "opponent", "con mèo")
	Submit(d, dict, "challenger", "mèo béo")

	result := d.Result("opponent", "hết giờ")

	if result.ThreadID != "thread-1" {
		t.Errorf("ThreadID = %q, want %q", result.ThreadID, "thread-1")
	}
	if result.WinnerID != "challenger" {
		t.Errorf("WinnerID = %q, want %q", result.WinnerID, "challenger")
	}
	if result.LoserID != "opponent" {
		t.Errorf("LoserID = %q, want %q", result.LoserID, "opponent")
	}
	if result.Reason != "hết giờ" {
		t.Errorf("Reason = %q, want %q", result.Reason, "hết giờ")
	}
	if result.WordCount != 2 {
		t.Errorf("WordCount = %d, want 2", result.WordCount)
	}
	if len(result.Chain) != 2 || result.Chain[0] != "con mèo" || result.Chain[1] != "mèo béo" {
		t.Errorf("Chain = %v, want [\"con mèo\" \"mèo béo\"]", result.Chain)
	}
}
