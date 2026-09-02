package wordchain

import (
	"errors"
	"math/rand"
	"sync"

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
	summary := oldGame.Summary()

	dict := m.dicts[oldGame.Language]
	seed := dict.Random(m.rng)
	newGame := NewGame(channelID, oldGame.Language, seed)
	m.games[channelID] = newGame

	return summary, newGame, nil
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
func (m *Manager) Submit(channelID, userID, raw string) (SubmitResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	game, active := m.games[channelID]
	if !active {
		return SubmitResult{}, ErrNoActiveGame
	}

	dict := m.dicts[game.Language]
	return Submit(game, dict, userID, raw), nil
}
