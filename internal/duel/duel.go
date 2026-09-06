package duel

import (
	"fmt"
	"time"
	"unicode"

	"github.com/phuc16/wordchain-bot/internal/dictionary"
	"github.com/phuc16/wordchain-bot/internal/textnorm"
	"github.com/phuc16/wordchain-bot/internal/wordchain"
)

// SubmitResult reports the outcome of one duel move attempt. When Accepted
// is false, Reason is also the reason the submitting player LOSES — duel
// mode has no retry/countdown like casual mode; the first invalid word
// ends the duel immediately.
type SubmitResult struct {
	Accepted bool
	Reason   string
}

// Duel holds all state for one active 1-on-1 duel.
type Duel struct {
	ThreadID      string
	Language      wordchain.Language
	Chain         []string
	used          map[string]struct{} // exact (diacritic-sensitive) keys
	Players       [2]string           // [0] challenger, [1] opponent
	CurrentTurn   string              // userID
	Contributions map[string]int      // userID -> words successfully played

	timer   *time.Timer // the current turn's timer; managed by *Manager
	turnSeq int         // incremented each time a turn timer is (re)armed; lets a stale timer fire recognize a move already advanced the turn and no-op instead of wrongly ending the duel
}

// NewDuel creates a Duel seeded with seedWord, with challengerID going first.
func NewDuel(threadID string, lang wordchain.Language, challengerID, opponentID, seedWord string) *Duel {
	return &Duel{
		ThreadID:      threadID,
		Language:      lang,
		Chain:         []string{textnorm.NormalizeSpacing(seedWord)},
		used:          map[string]struct{}{textnorm.NormalizeSpacing(seedWord): {}},
		Players:       [2]string{challengerID, opponentID},
		CurrentTurn:   challengerID,
		Contributions: make(map[string]int),
	}
}

// Opponent returns whichever of d.Players is NOT userID. Callers must only
// pass a userID that is actually one of the two players.
func (d *Duel) Opponent(userID string) string {
	if d.Players[0] == userID {
		return d.Players[1]
	}
	return d.Players[0]
}

// DuelResult is the final outcome of a duel, however it ended.
type DuelResult struct {
	ThreadID  string
	WinnerID  string
	LoserID   string
	Reason    string
	Chain     []string
	WordCount int
}

// Result builds the final DuelResult with loserID losing for reason (the
// winner is inferred as d's other player).
func (d *Duel) Result(loserID, reason string) DuelResult {
	return DuelResult{
		ThreadID:  d.ThreadID,
		WinnerID:  d.Opponent(loserID),
		LoserID:   loserID,
		Reason:    reason,
		Chain:     append([]string(nil), d.Chain...),
		WordCount: len(d.Chain),
	}
}

// Submit validates raw as a move in d. If userID is not d.CurrentTurn,
// isMove is false and the message is not a move at all (silently ignored —
// e.g. spectator chat, or the other player posting out of turn). If
// isMove is true, result.Accepted tells the caller whether the move was
// valid; dict must be the dictionary for d.Language.
func Submit(d *Duel, dict *dictionary.Dictionary, userID, raw string) (result SubmitResult, isMove bool) {
	if userID != d.CurrentTurn {
		return SubmitResult{}, false
	}

	trimmed := textnorm.NormalizeSpacing(raw)
	prev := d.Chain[len(d.Chain)-1]

	switch d.Language {
	case wordchain.LanguageVI:
		if reason, ok := validateVIChainExact(prev, trimmed); !ok {
			return SubmitResult{Accepted: false, Reason: reason}, true
		}
	case wordchain.LanguageEN:
		if reason, ok := validateENChainExact(prev, trimmed); !ok {
			return SubmitResult{Accepted: false, Reason: reason}, true
		}
	default:
		return SubmitResult{Accepted: false, Reason: "ngôn ngữ ván đấu không hợp lệ"}, true
	}

	if _, used := d.used[trimmed]; used {
		return SubmitResult{Accepted: false, Reason: "từ này đã được dùng trong trận này rồi"}, true
	}

	if !dict.ContainsExact(trimmed) {
		return SubmitResult{Accepted: false, Reason: "không tìm thấy từ này trong từ điển"}, true
	}

	d.Chain = append(d.Chain, trimmed)
	d.used[trimmed] = struct{}{}
	d.Contributions[userID]++
	d.CurrentTurn = d.Opponent(userID)

	return SubmitResult{Accepted: true}, true
}

func validateVIChainExact(prev, candidate string) (reason string, ok bool) {
	newSyllables := textnorm.Syllables(candidate)
	if len(newSyllables) != 2 {
		return "từ phải gồm đúng 2 âm tiết", false
	}

	prevSyllables := textnorm.Syllables(prev)
	expected := prevSyllables[len(prevSyllables)-1]
	if newSyllables[0] != expected {
		return fmt.Sprintf("từ phải bắt đầu bằng \"%s\" (chính xác cả dấu)", expected), false
	}

	return "", true
}

func validateENChainExact(prev, candidate string) (reason string, ok bool) {
	if !isASCII(candidate) {
		return "từ tiếng Anh không được chứa dấu", false
	}

	prevLast, _ := textnorm.LastRune(prev)
	newFirst, _ := textnorm.FirstRune(candidate)
	if newFirst != prevLast {
		return fmt.Sprintf("từ phải bắt đầu bằng chữ \"%c\"", prevLast), false
	}

	return "", true
}

func isASCII(s string) bool {
	for _, r := range s {
		if r > unicode.MaxASCII {
			return false
		}
	}
	return true
}
