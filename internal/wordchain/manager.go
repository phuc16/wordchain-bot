package wordchain

import (
	"errors"
	"math/rand"
	"sync"
	"time"

	"github.com/phuc16/wordchain-bot/internal/dictionary"
)

var (
	// ErrGameAlreadyActive is returned by StartGame when a game is already
	// running in the target channel.
	ErrGameAlreadyActive = errors.New("a game is already active in this channel")
	// ErrNoActiveGame is returned by StopGame/Submit when no game is
	// running in the target channel.
	ErrNoActiveGame = errors.New("no active game in this channel")
)

// Manager tracks all active games across channels. Safe for concurrent use.
type Manager struct {
	mu    sync.Mutex
	games map[string]*Game
	dicts map[Language]*dictionary.Dictionary
	rng   *rand.Rand
}

// NewManager creates a Manager backed by the given per-language dictionaries.
func NewManager(viDict, enDict *dictionary.Dictionary, rng *rand.Rand) *Manager {
	return &Manager{
		games: make(map[string]*Game),
		dicts: map[Language]*dictionary.Dictionary{
			LanguageVI: viDict,
			LanguageEN: enDict,
		},
		rng: rng,
	}
}

// StartGame starts a new game in channelID, seeded with a random word from
// the dictionary for lang. Returns ErrGameAlreadyActive if one is already
// running there.
func (m *Manager) StartGame(channelID string, lang Language) (*Game, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, active := m.games[channelID]; active {
		return nil, ErrGameAlreadyActive
	}

	dict, ok := m.dicts[lang]
	if !ok {
		return nil, errors.New("unsupported language")
	}

	seed := dict.Random(m.rng)
	game := NewGame(channelID, lang, seed)
	m.games[channelID] = game
	return game, nil
}

// StopGame ends the game in channelID and returns its final summary.
// Returns ErrNoActiveGame if none is running there.
func (m *Manager) StopGame(channelID string) (Summary, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	game, active := m.games[channelID]
	if !active {
		return Summary{}, ErrNoActiveGame
	}
	delete(m.games, channelID)
	return game.Summary(), nil
}

// ResetGame ends the game in channelID and immediately starts a new one in
// its place, seeded fresh in the same Language as the game that was just
// ended. Returns the ended game's final summary and the newly-started game.
// Returns ErrNoActiveGame if no game is running in channelID — reset
// requires an existing game to take its language from.
func (m *Manager) ResetGame(channelID string) (Summary, *Game, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	oldGame, active := m.games[channelID]
	if !active {
		return Summary{}, nil, ErrNoActiveGame
	}
	summary, newGame := m.resetLocked(channelID, oldGame)
	return summary, newGame, nil
}

// resetLocked replaces channelID's game with a freshly-seeded one in the
// same Language, returning the ended game's summary and the new game.
// Callers must hold m.mu.
func (m *Manager) resetLocked(channelID string, oldGame *Game) (Summary, *Game) {
	summary := oldGame.Summary()
	dict := m.dicts[oldGame.Language]
	seed := dict.Random(m.rng)
	newGame := NewGame(channelID, oldGame.Language, seed)
	m.games[channelID] = newGame
	return summary, newGame
}

// AutoResetReason identifies why a game was automatically reset without an
// explicit /wordchain reset command.
type AutoResetReason string

const (
	// AutoResetStuck: checked immediately after an accepted submission —
	// no dictionary word could still continue the resulting chain
	// (CanChain returned false). Applies to both languages.
	AutoResetStuck AutoResetReason = "stuck"
	// AutoResetForceEnd: idle past the Vietnamese-only force-end
	// threshold, regardless of whether a continuation is still possible.
	AutoResetForceEnd AutoResetReason = "force_end"
)

// AutoReset describes one channel's game that was automatically reset,
// either immediately on a dead-end submission (see Submit) or by
// CheckForceEndGames.
type AutoReset struct {
	ChannelID    string
	EndedSummary Summary
	NewGame      *Game
	Reason       AutoResetReason
}

// CheckForceEndGames is a Vietnamese-only fallback: any VI game idle for at
// least viForceEndAfter is reset unconditionally, regardless of CanChain —
// this is a hard ceiling independent of the immediate stuck-detection in
// Submit, for the case where a continuation technically exists but nobody
// has found it in a very long time. Never applies to English games.
// viForceEndAfter <= 0 disables this entirely. Returns one AutoReset per
// channel reset; callers are expected to notify each channel.
func (m *Manager) CheckForceEndGames(viForceEndAfter time.Duration) []AutoReset {
	m.mu.Lock()
	defer m.mu.Unlock()

	if viForceEndAfter <= 0 {
		return nil
	}

	var resets []AutoReset
	now := time.Now()
	for channelID, game := range m.games {
		if game.Language != LanguageVI {
			continue
		}
		if now.Sub(game.LastActivityAt) < viForceEndAfter {
			continue
		}
		summary, newGame := m.resetLocked(channelID, game)
		resets = append(resets, AutoReset{ChannelID: channelID, EndedSummary: summary, NewGame: newGame, Reason: AutoResetForceEnd})
	}
	return resets
}

// HasActiveGame reports whether channelID currently has a running game.
func (m *Manager) HasActiveGame(channelID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, active := m.games[channelID]
	return active
}

// Submit routes a word submission to the active game in channelID. Returns
// ErrNoActiveGame if none is running there.
//
// If the submission is accepted and the resulting chain is now a dead end
// (CanChain returns false — no dictionary word could continue it), the
// game is immediately reset in place rather than waiting for any later
// poll, and the returned *AutoReset describes what happened (nil
// otherwise, including on any rejected submission).
func (m *Manager) Submit(channelID, userID, raw string) (SubmitResult, *AutoReset, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	game, active := m.games[channelID]
	if !active {
		return SubmitResult{}, nil, ErrNoActiveGame
	}

	dict := m.dicts[game.Language]
	result := Submit(game, dict, userID, raw)

	if result.Accepted && !CanChain(game, dict) {
		summary, newGame := m.resetLocked(channelID, game)
		return result, &AutoReset{ChannelID: channelID, EndedSummary: summary, NewGame: newGame, Reason: AutoResetStuck}, nil
	}

	return result, nil, nil
}
