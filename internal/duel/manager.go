package duel

import (
	"errors"
	"fmt"
	"math/rand"
	"sync"
	"time"

	"github.com/phuc16/wordchain-bot/internal/dictionary"
	"github.com/phuc16/wordchain-bot/internal/wordchain"
)

var (
	// ErrAlreadyBusy is returned by IssueChallenge when either player
	// already has a pending challenge or an active duel.
	ErrAlreadyBusy = errors.New("a player is already in a pending challenge or active duel")
	// ErrSelfChallenge is returned by IssueChallenge when challengerID == opponentID.
	ErrSelfChallenge = errors.New("cannot challenge yourself")
	// ErrChallengeNotFound is returned by Expire/Decline/Accept when id
	// does not refer to a currently-pending challenge (already
	// accepted/declined/expired, or never existed).
	ErrChallengeNotFound = errors.New("no such pending challenge")
	// ErrDuelNotFound is returned by Submit/TimeoutTurn when no active
	// duel exists in the given thread.
	ErrDuelNotFound = errors.New("no active duel in this thread")
)

// Challenge is a pending 1-on-1 duel invitation awaiting the opponent's response.
type Challenge struct {
	ID           string
	ChannelID    string
	ChallengerID string
	OpponentID   string
	Language     wordchain.Language

	timer *time.Timer
}

// Manager tracks pending challenges and active duels. Safe for concurrent use.
type Manager struct {
	mu          sync.Mutex
	challenges  map[string]*Challenge // keyed by Challenge.ID
	duels       map[string]*Duel      // keyed by ThreadID
	busyPlayers map[string]string     // userID -> Challenge.ID or ThreadID they're tied up in

	dicts            map[wordchain.Language]*dictionary.Dictionary
	rng              *rand.Rand
	challengeTimeout time.Duration
	turnTimeout      time.Duration
	nextChallengeID  int

	onChallengeExpired func(*Challenge)
	onDuelTimeout      func(DuelResult)
}

// NewManager creates a Manager backed by the given per-language
// dictionaries. challengeTimeout is how long an opponent has to
// accept/decline; turnTimeout is how long each player has per turn once a
// duel starts (60s and 30s respectively in production; tests may use
// shorter or longer durations as needed).
func NewManager(viDict, enDict *dictionary.Dictionary, rng *rand.Rand, challengeTimeout, turnTimeout time.Duration) *Manager {
	return &Manager{
		challenges:  make(map[string]*Challenge),
		duels:       make(map[string]*Duel),
		busyPlayers: make(map[string]string),
		dicts: map[wordchain.Language]*dictionary.Dictionary{
			wordchain.LanguageVI: viDict,
			wordchain.LanguageEN: enDict,
		},
		rng:              rng,
		challengeTimeout: challengeTimeout,
		turnTimeout:      turnTimeout,
	}
}

// OnChallengeExpired registers the callback invoked when a challenge's
// accept window elapses with no response (real time.AfterFunc firing —
// NOT called for Decline, Accept, or the direct Expire method being
// called manually). Only one callback is kept; call again to replace it.
func (m *Manager) OnChallengeExpired(fn func(*Challenge)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.onChallengeExpired = fn
}

// OnDuelTimeout registers the callback invoked when a player's turn timer
// elapses with no valid move (real timer firing, not a direct TimeoutTurn
// call). Only one callback is kept; call again to replace it.
func (m *Manager) OnDuelTimeout(fn func(DuelResult)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.onDuelTimeout = fn
}

// IssueChallenge validates and registers a new pending Challenge, starting
// its accept-window timer.
func (m *Manager) IssueChallenge(channelID, challengerID, opponentID string, lang wordchain.Language) (*Challenge, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if challengerID == opponentID {
		return nil, ErrSelfChallenge
	}
	if _, busy := m.busyPlayers[challengerID]; busy {
		return nil, ErrAlreadyBusy
	}
	if _, busy := m.busyPlayers[opponentID]; busy {
		return nil, ErrAlreadyBusy
	}

	m.nextChallengeID++
	id := fmt.Sprintf("c%d", m.nextChallengeID)

	c := &Challenge{
		ID:           id,
		ChannelID:    channelID,
		ChallengerID: challengerID,
		OpponentID:   opponentID,
		Language:     lang,
	}
	c.timer = time.AfterFunc(m.challengeTimeout, func() { m.fireExpire(id) })

	m.challenges[id] = c
	m.busyPlayers[challengerID] = id
	m.busyPlayers[opponentID] = id

	return c, nil
}

// Expire resolves a pending challenge as expired. Exposed directly so
// tests (and the real 60s timer, via fireExpire) share one code path.
func (m *Manager) Expire(id string) (*Challenge, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.resolveChallengeLocked(id)
}

// Decline resolves a pending challenge as declined by the opponent.
func (m *Manager) Decline(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, err := m.resolveChallengeLocked(id)
	return err
}

// resolveChallengeLocked removes challenge id from tracking and frees both
// players, if it's still pending. Callers must hold m.mu.
func (m *Manager) resolveChallengeLocked(id string) (*Challenge, error) {
	c, ok := m.challenges[id]
	if !ok {
		return nil, ErrChallengeNotFound
	}
	c.timer.Stop()
	delete(m.challenges, id)
	delete(m.busyPlayers, c.ChallengerID)
	delete(m.busyPlayers, c.OpponentID)
	return c, nil
}

func (m *Manager) fireExpire(id string) {
	c, err := m.Expire(id)

	m.mu.Lock()
	cb := m.onChallengeExpired
	m.mu.Unlock()

	if err == nil && cb != nil {
		cb(c)
	}
}

// IsDuelThread reports whether threadID currently has an active duel.
func (m *Manager) IsDuelThread(threadID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.duels[threadID]
	return ok
}

// Peek returns the pending challenge id, if any, without mutating
// anything — used by the Discord layer to verify a button-clicker is
// actually the challenge's OpponentID before calling Accept/Decline.
func (m *Manager) Peek(id string) (*Challenge, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.challenges[id]
	return c, ok
}
