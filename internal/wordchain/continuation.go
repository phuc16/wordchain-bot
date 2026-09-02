package wordchain

import (
	"github.com/phuc16/wordchain-bot/internal/dictionary"
	"github.com/phuc16/wordchain-bot/internal/textnorm"
)

// CanChain reports whether at least one dictionary entry could still
// validly continue g's current chain from its last word — matching
// g.Language's chain rule and not already used in this game. dict must be
// the dictionary for g.Language.
func CanChain(g *Game, dict *dictionary.Dictionary) bool {
	last := g.Chain[len(g.Chain)-1]

	switch g.Language {
	case LanguageVI:
		syllables := textnorm.Syllables(textnorm.ComparableKey(last))
		if len(syllables) == 0 {
			return false
		}
		required := syllables[len(syllables)-1]
		return dict.HasContinuationBySyllable(required, g.used)
	case LanguageEN:
		r, ok := textnorm.LastRune(textnorm.ComparableKey(last))
		if !ok {
			return false
		}
		return dict.HasContinuationByLetter(r, g.used)
	default:
		return false
	}
}
