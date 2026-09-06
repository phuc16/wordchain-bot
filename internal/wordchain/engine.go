package wordchain

import (
	"fmt"
	"time"
	"unicode"

	"github.com/phuc16/wordchain-bot/internal/dictionary"
	"github.com/phuc16/wordchain-bot/internal/textnorm"
)

// RejectKind machine-readably classifies why a submission was rejected
// (empty/zero-value "" when Accepted). Distinct from Reason, which is the
// Vietnamese display text — Kind lets callers like Manager make policy
// decisions (e.g. whether a rejection should count toward a failed-
// attempts limit) without string-matching Reason.
type RejectKind string

const (
	RejectSamePlayer      RejectKind = "same_player"
	RejectChainMismatch   RejectKind = "chain_mismatch"
	RejectAlreadyUsed     RejectKind = "already_used"
	RejectNotInDictionary RejectKind = "not_in_dictionary"
	RejectInvalidLanguage RejectKind = "invalid_language"
)

// SubmitResult reports the outcome of a single word submission.
type SubmitResult struct {
	Accepted bool
	Reason   string     // Vietnamese, user-facing explanation when Accepted is false
	Kind     RejectKind // "" when Accepted
}

// Submit validates raw against g's current chain state and, if valid,
// mutates g to append it. dict must be the dictionary for g.Language.
// Callers are responsible for not calling Submit with empty/whitespace-only
// raw input.
func Submit(g *Game, dict *dictionary.Dictionary, userID, raw string) SubmitResult {
	trimmed := textnorm.NormalizeSpacing(raw)

	if g.LastPlayerID == userID {
		return SubmitResult{Accepted: false, Reason: "❌ Bạn vừa nối rồi, hãy đợi người khác nối tiếp.", Kind: RejectSamePlayer}
	}

	prev := g.Chain[len(g.Chain)-1]

	switch g.Language {
	case LanguageVI:
		if reason, ok := validateVIChain(prev, trimmed); !ok {
			return SubmitResult{Accepted: false, Reason: reason, Kind: RejectChainMismatch}
		}
	case LanguageEN:
		if reason, ok := validateENChain(prev, trimmed); !ok {
			return SubmitResult{Accepted: false, Reason: reason, Kind: RejectChainMismatch}
		}
	default:
		return SubmitResult{Accepted: false, Reason: "❌ Ngôn ngữ ván chơi không hợp lệ.", Kind: RejectInvalidLanguage}
	}

	key := textnorm.ComparableKey(trimmed)
	if _, used := g.used[key]; used {
		return SubmitResult{Accepted: false, Reason: "❌ Từ này đã được dùng trong ván này rồi.", Kind: RejectAlreadyUsed}
	}

	if !dict.Contains(trimmed) {
		return SubmitResult{Accepted: false, Reason: "❌ Không tìm thấy từ này trong từ điển.", Kind: RejectNotInDictionary}
	}

	g.Chain = append(g.Chain, trimmed)
	g.used[key] = struct{}{}
	g.LastPlayerID = userID
	g.Contributions[userID]++
	g.LastActivityAt = time.Now()

	return SubmitResult{Accepted: true}
}

func validateVIChain(prev, candidate string) (reason string, ok bool) {
	newSyllables := textnorm.Syllables(textnorm.ComparableKey(candidate))
	if len(newSyllables) != 2 {
		return "❌ Từ phải gồm đúng 2 âm tiết.", false
	}

	// Comparison is diacritic-insensitive, but the message shown to
	// players must display prev's real syllable (with correct diacritics)
	// — not the stripped comparison form, which isn't a real word.
	prevCompareSyllables := textnorm.Syllables(textnorm.ComparableKey(prev))
	expectedCompare := prevCompareSyllables[len(prevCompareSyllables)-1]
	if newSyllables[0] != expectedCompare {
		prevDisplaySyllables := textnorm.Syllables(textnorm.NormalizeSpacing(prev))
		expectedDisplay := prevDisplaySyllables[len(prevDisplaySyllables)-1]
		return fmt.Sprintf("❌ Từ phải bắt đầu bằng \"%s\".", expectedDisplay), false
	}

	return "", true
}

func validateENChain(prev, candidate string) (reason string, ok bool) {
	// English words are plain ASCII. Unlike Vietnamese mode, diacritics
	// must NOT be silently stripped for comparison here — a non-ASCII
	// submission is rejected outright, regardless of what it would strip
	// down to (e.g. "Tày" strips to "tay", a real English word, but "Tày"
	// itself is not English and must not be accepted).
	if !isASCII(candidate) {
		return "❌ Từ tiếng Anh không được chứa dấu.", false
	}

	prevLast, _ := textnorm.LastRune(textnorm.ComparableKey(prev))
	newFirst, _ := textnorm.FirstRune(textnorm.ComparableKey(candidate))
	if newFirst != prevLast {
		return fmt.Sprintf("❌ Từ phải bắt đầu bằng chữ \"%c\".", prevLast), false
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
