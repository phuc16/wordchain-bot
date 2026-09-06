package wordchain

import (
	"time"

	"github.com/phuc16/wordchain-bot/internal/textnorm"
)

// Language identifies which chaining ruleset and dictionary a game uses.
type Language string

const (
	LanguageVI Language = "vi"
	LanguageEN Language = "en"
)

// Game holds all state for one active word-chain game in one channel.
type Game struct {
	ChannelID      string
	Language       Language
	Chain          []string
	used           map[string]struct{}
	LastPlayerID   string
	Contributions  map[string]int
	LastActivityAt time.Time // updated on each accepted submission
	// FailedAttempts counts consecutive rejected submissions since the
	// last accepted word (reset to 0 on acceptance). Maintained by
	// Manager.Submit, not by the pure Submit function — it reflects a
	// policy decision (when to give up on a stuck game), not chain-
	// validation logic.
	FailedAttempts int
}

// NewGame creates a new game seeded with the given first word.
func NewGame(channelID string, lang Language, seedWord string) *Game {
	return &Game{
		ChannelID:      channelID,
		Language:       lang,
		Chain:          []string{seedWord},
		used:           map[string]struct{}{textnorm.ComparableKey(seedWord): {}},
		Contributions:  make(map[string]int),
		LastActivityAt: time.Now(),
	}
}

// Summary is an immutable snapshot of a game's final state, returned when
// the game ends.
type Summary struct {
	ChainLength   int
	Chain         []string
	Contributions map[string]int
}

// Summary returns a snapshot of the game's current state.
func (g *Game) Summary() Summary {
	contributions := make(map[string]int, len(g.Contributions))
	for k, v := range g.Contributions {
		contributions[k] = v
	}
	return Summary{
		ChainLength:   len(g.Chain),
		Chain:         append([]string(nil), g.Chain...),
		Contributions: contributions,
	}
}
