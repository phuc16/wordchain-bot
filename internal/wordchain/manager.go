package wordchain

import (
	"errors"
	"fmt"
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
	mu                sync.Mutex
	games             map[string]*Game
	dicts             map[Language]*dictionary.Dictionary
	rng               *rand.Rand
	maxFailedAttempts int // 0 disables the failed-attempts auto-reset
}

// NewManager creates a Manager backed by the given per-language
// dictionaries. maxFailedAttempts <= 0 disables the failed-attempts
// auto-reset entirely (see Submit).
func NewManager(viDict, enDict *dictionary.Dictionary, rng *rand.Rand, maxFailedAttempts int) *Manager {
	return &Manager{
		games: make(map[string]*Game),
		dicts: map[Language]*dictionary.Dictionary{
			LanguageVI: viDict,
			LanguageEN: enDict,
		},
		rng:               rng,
		maxFailedAttempts: maxFailedAttempts,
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

	if _, ok := m.dicts[lang]; !ok {
		return nil, errors.New("unsupported language")
	}

	game := m.newSeededGame(channelID, lang)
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
	newGame := m.newSeededGame(channelID, oldGame.Language)
	m.games[channelID] = newGame
	return summary, newGame
}

// maxSeedAttempts bounds how many times newSeededGame will re-roll a
// candidate seed word before giving up and accepting a possibly-dead-end
// one. Vanishingly unlikely to be exhausted against any real dictionary of
// reasonable size — this only exists to guarantee termination against a
// pathological (e.g. single-entry) dictionary.
const maxSeedAttempts = 50

// newSeededGame picks a random dictionary entry for lang and builds a
// fresh Game from it, retrying if the candidate would itself be a dead end
// (CanChain false — no other dictionary entry could continue it). A game
// must never start already stuck: the first word is exactly as important
// to check as every accepted word after it. Falls back to the last
// candidate if none proved chainable within maxSeedAttempts.
func (m *Manager) newSeededGame(channelID string, lang Language) *Game {
	dict := m.dicts[lang]
	var game *Game
	for attempt := 0; attempt < maxSeedAttempts; attempt++ {
		seed := dict.Random(m.rng)
		game = NewGame(channelID, lang, seed)
		if CanChain(game, dict) {
			return game
		}
	}
	return game
}

// AutoResetReason identifies why a game was automatically reset without an
// explicit /wordchain reset command.
type AutoResetReason string

const (
	// AutoResetStuck: checked immediately after an accepted submission —
	// no dictionary word could still continue the resulting chain
	// (CanChain returned false). Applies to both languages.
	AutoResetStuck AutoResetReason = "stuck"
	// AutoResetTooManyFailures: Game.FailedAttempts reached
	// Manager.maxFailedAttempts — enough consecutive rejected submissions
	// since the last accepted word that the group is presumed unable to
	// find a valid continuation. Applies to both languages.
	AutoResetTooManyFailures AutoResetReason = "too_many_failures"
)

// AutoReset describes one channel's game that Submit automatically reset.
type AutoReset struct {
	ChannelID    string
	EndedSummary Summary
	NewGame      *Game
	Reason       AutoResetReason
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
// Two conditions immediately reset the game in place (atomically, in this
// same call) rather than waiting for any later poll, and are reported via
// the returned *AutoReset (nil otherwise):
//
//   - AutoResetStuck: the submission is accepted and the resulting chain
//     is now a dead end — CanChain returns false, meaning no dictionary
//     word could continue it.
//   - AutoResetTooManyFailures: the submission is rejected for a reason
//     other than RejectSamePlayer, and Game.FailedAttempts, which counts
//     consecutive such rejections since the last accepted word, reaches
//     Manager.maxFailedAttempts. maxFailedAttempts <= 0 disables this
//     check. An accepted word resets the counter to 0. Below the
//     threshold, the rejection's Reason text is annotated with the
//     number of attempts remaining before a reset would occur.
//     RejectSamePlayer never touches the counter — it isn't a wrong
//     word, just the same player trying again before someone else's
//     turn, so it doesn't count down toward the auto-reset.
func (m *Manager) Submit(channelID, userID, raw string) (SubmitResult, *AutoReset, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	game, active := m.games[channelID]
	if !active {
		return SubmitResult{}, nil, ErrNoActiveGame
	}

	dict := m.dicts[game.Language]
	result := Submit(game, dict, userID, raw)

	if result.Accepted {
		game.FailedAttempts = 0
		if !CanChain(game, dict) {
			summary, newGame := m.resetLocked(channelID, game)
			return result, &AutoReset{ChannelID: channelID, EndedSummary: summary, NewGame: newGame, Reason: AutoResetStuck}, nil
		}
		return result, nil, nil
	}

	if result.Kind == RejectSamePlayer {
		return result, nil, nil
	}

	if m.maxFailedAttempts <= 0 {
		return result, nil, nil
	}

	game.FailedAttempts++
	if game.FailedAttempts >= m.maxFailedAttempts {
		summary, newGame := m.resetLocked(channelID, game)
		return result, &AutoReset{ChannelID: channelID, EndedSummary: summary, NewGame: newGame, Reason: AutoResetTooManyFailures}, nil
	}

	remaining := m.maxFailedAttempts - game.FailedAttempts
	result.Reason = fmt.Sprintf("%s (còn %d lần thử trước khi ván tự động reset)", result.Reason, remaining)
	return result, nil, nil
}
