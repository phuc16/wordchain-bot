// internal/wordchain/engine.go
package wordchain

import (
	"fmt"

	"github.com/phuc16/wordchain-bot/internal/dictionary"
	"github.com/phuc16/wordchain-bot/internal/textnorm"
)

// SubmitResult reports the outcome of a single word submission.
type SubmitResult struct {
	Accepted bool
	Reason   string // Vietnamese, user-facing explanation when Accepted is false
}

// Submit validates raw against g's current chain state and, if valid,
// mutates g to append it. dict must be the dictionary for g.Language.
// Callers are responsible for not calling Submit with empty/whitespace-only
// raw input.
func Submit(g *Game, dict *dictionary.Dictionary, userID, raw string) SubmitResult {
	trimmed := textnorm.NormalizeSpacing(raw)

	if g.LastPlayerID != "" && g.LastPlayerID == userID {
		return SubmitResult{Accepted: false, Reason: "❌ Bạn vừa nối rồi, hãy đợi người khác nối tiếp."}
	}

	prev := g.Chain[len(g.Chain)-1]

	switch g.Language {
	case LanguageVI:
		if reason, ok := validateVIChain(prev, trimmed); !ok {
			return SubmitResult{Accepted: false, Reason: reason}
		}
	case LanguageEN:
		if reason, ok := validateENChain(prev, trimmed); !ok {
			return SubmitResult{Accepted: false, Reason: reason}
		}
	default:
		return SubmitResult{Accepted: false, Reason: "❌ Ngôn ngữ ván chơi không hợp lệ."}
	}

	key := textnorm.ComparableKey(trimmed)
	if _, used := g.used[key]; used {
		return SubmitResult{Accepted: false, Reason: "❌ Từ này đã được dùng trong ván này rồi."}
	}

	if !dict.Contains(trimmed) {
		return SubmitResult{Accepted: false, Reason: "❌ Không tìm thấy từ này trong từ điển."}
	}

	g.Chain = append(g.Chain, trimmed)
	g.used[key] = struct{}{}
	g.LastPlayerID = userID
	g.Contributions[userID]++

	return SubmitResult{Accepted: true}
}

func validateVIChain(prev, candidate string) (reason string, ok bool) {
	newSyllables := textnorm.Syllables(textnorm.ComparableKey(candidate))
	if len(newSyllables) != 2 {
		return "❌ Từ phải gồm đúng 2 âm tiết.", false
	}

	prevSyllables := textnorm.Syllables(textnorm.ComparableKey(prev))
	expected := prevSyllables[len(prevSyllables)-1]
	if newSyllables[0] != expected {
		return fmt.Sprintf("❌ Từ phải bắt đầu bằng \"%s\".", expected), false
	}

	return "", true
}

func validateENChain(prev, candidate string) (reason string, ok bool) {
	prevLast, _ := textnorm.LastRune(textnorm.ComparableKey(prev))
	newFirst, _ := textnorm.FirstRune(textnorm.ComparableKey(candidate))
	if newFirst != prevLast {
		return fmt.Sprintf("❌ Từ phải bắt đầu bằng chữ \"%c\".", prevLast), false
	}

	return "", true
}
