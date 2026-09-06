package duel

import (
	"fmt"
	"time"
	"unicode"

	"github.com/phuc16/wordchain-bot/internal/dictionary"
	"github.com/phuc16/wordchain-bot/internal/textnorm"
	"github.com/phuc16/wordchain-bot/internal/wordchain"
)

// maxAttemptsPerTurn caps how many wrong words a player may submit on
// their own turn before losing outright — the 30s clock keeps running
// across retries; only the attempt count resets it.
const maxAttemptsPerTurn = 3

// SubmitResult reports the outcome of one duel move attempt. When Accepted
// is false and Ended is also false, the submitting player still has
// retries left this turn (Reason is annotated with the count remaining).
// When Accepted is false and Ended is true, the player has exhausted all
// maxAttemptsPerTurn retries and Reason is also the reason they LOSE.
type SubmitResult struct {
	Accepted bool
	Reason   string
	Ended    bool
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

	timer         *time.Timer // the current turn's timer; managed by *Manager
	warningTimer  *time.Timer // fires turnWarningThreshold before the deadline, if armed; managed by *Manager
	turnSeq       int         // incremented each time a turn timer is (re)armed; lets a stale timer fire recognize a move already advanced the turn and no-op instead of wrongly ending the duel
	wrongAttempts int         // consecutive rejected submissions by CurrentTurn this turn; reset to 0 whenever a move is accepted (i.e. the turn changes)
}

// NewDuel creates a Duel seeded with seedWord. firstPlayerID (which must be
// challengerID or opponentID) goes first — chosen by the caller, e.g. a
// coin flip in Manager.Accept.
func NewDuel(threadID string, lang wordchain.Language, challengerID, opponentID, seedWord, firstPlayerID string) *Duel {
	return &Duel{
		ThreadID:      threadID,
		Language:      lang,
		Chain:         []string{textnorm.NormalizeSpacing(seedWord)},
		used:          map[string]struct{}{textnorm.NormalizeSpacing(seedWord): {}},
		Players:       [2]string{challengerID, opponentID},
		CurrentTurn:   firstPlayerID,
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
// valid; dict must be the dictionary for d.Language. A rejected word does
// not end the duel outright: the player gets up to maxAttemptsPerTurn
// tries on their turn (result.Ended is false and Reason is annotated with
// the count remaining) before result.Ended becomes true and they lose.
func Submit(d *Duel, dict *dictionary.Dictionary, userID, raw string) (result SubmitResult, isMove bool) {
	if userID != d.CurrentTurn {
		return SubmitResult{}, false
	}

	trimmed := textnorm.NormalizeSpacing(raw)
	prev := d.Chain[len(d.Chain)-1]

	reason, ok := "", true
	switch d.Language {
	case wordchain.LanguageVI:
		reason, ok = validateVIChainExact(prev, trimmed)
	case wordchain.LanguageEN:
		reason, ok = validateENChainExact(prev, trimmed)
	default:
		reason, ok = "ngôn ngữ ván đấu không hợp lệ", false
	}
	if ok {
		if _, used := d.used[trimmed]; used {
			reason, ok = "từ này đã được dùng trong trận này rồi", false
		}
	}
	if ok && !dict.ContainsExact(trimmed) {
		reason, ok = "không tìm thấy từ này trong từ điển", false
	}

	if !ok {
		d.wrongAttempts++
		if d.wrongAttempts >= maxAttemptsPerTurn {
			return SubmitResult{Accepted: false, Reason: reason, Ended: true}, true
		}
		remaining := maxAttemptsPerTurn - d.wrongAttempts
		return SubmitResult{Accepted: false, Reason: fmt.Sprintf("%s (còn %d lần thử)", reason, remaining)}, true
	}

	d.Chain = append(d.Chain, trimmed)
	d.used[trimmed] = struct{}{}
	d.Contributions[userID]++
	d.wrongAttempts = 0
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
