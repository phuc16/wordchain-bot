package duel

import (
	"errors"
	"fmt"
	"math/rand"
	"sync"
	"time"

	"github.com/phuc16/wordchain-bot/internal/dictionary"
	"github.com/phuc16/wordchain-bot/internal/textnorm"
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

	dicts                map[wordchain.Language]*dictionary.Dictionary
	rng                  *rand.Rand
	challengeTimeout     time.Duration
	turnTimeout          time.Duration
	turnWarningThreshold time.Duration
	nextChallengeID      int

	onChallengeExpired func(*Challenge)
	onDuelTimeout      func(DuelResult)
	onTurnWarning      func(threadID, userID string)
}

// NewManager creates a Manager backed by the given per-language
// dictionaries. challengeTimeout is how long an opponent has to
// accept/decline; turnTimeout is how long each player has per turn once a
// duel starts (60s and 30s respectively in production; tests may use
// shorter or longer durations as needed). turnWarningThreshold is how much
// time must remain in a turn for a single "time's running out" reminder to
// fire (10s in production, i.e. at the 20s mark of a 30s turn); a
// turnTimeout at or below this threshold skips the warning entirely — see
// armTurnTimerLocked.
func NewManager(viDict, enDict *dictionary.Dictionary, rng *rand.Rand, challengeTimeout, turnTimeout, turnWarningThreshold time.Duration) *Manager {
	return &Manager{
		challenges:  make(map[string]*Challenge),
		duels:       make(map[string]*Duel),
		busyPlayers: make(map[string]string),
		dicts: map[wordchain.Language]*dictionary.Dictionary{
			wordchain.LanguageVI: viDict,
			wordchain.LanguageEN: enDict,
		},
		rng:                  rng,
		challengeTimeout:     challengeTimeout,
		turnTimeout:          turnTimeout,
		turnWarningThreshold: turnWarningThreshold,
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

// OnTurnWarning registers the callback invoked once per turn, turnWarningThreshold
// before that turn's deadline, as a reminder that time is running out (real
// timer firing only — never for a turn that ends, one way or another,
// before reaching the threshold). Only one callback is kept; call again to
// replace it.
func (m *Manager) OnTurnWarning(fn func(threadID, userID string)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.onTurnWarning = fn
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

// maxSeedAttempts bounds retries when picking a chainable seed word,
// mirroring wordchain.Manager's approach for casual mode.
const maxSeedAttempts = 50

// Accept resolves a pending challenge into a new Duel in threadID, seeded
// with a word confirmed chainable under duel mode's exact/diacritic-
// sensitive rules. The first turn is a coin flip between the two players
// (not always the challenger). Starts the first turn timer.
func (m *Manager) Accept(id, threadID string) (*Duel, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	c, ok := m.challenges[id]
	if !ok {
		return nil, ErrChallengeNotFound
	}
	c.timer.Stop()
	delete(m.challenges, id)

	dict := m.dicts[c.Language]
	seed := newSeededWord(dict, c.Language, m.rng)
	first := c.ChallengerID
	if m.rng.Intn(2) == 1 {
		first = c.OpponentID
	}
	d := NewDuel(threadID, c.Language, c.ChallengerID, c.OpponentID, seed, first)

	m.duels[threadID] = d
	m.busyPlayers[c.ChallengerID] = threadID
	m.busyPlayers[c.OpponentID] = threadID

	m.armTurnTimerLocked(d)

	return d, nil
}

// armTurnTimerLocked (re)starts d's turn timer, plus a one-shot warning
// timer at turnWarningThreshold before the deadline (skipped if
// m.turnTimeout is too short for that to be meaningful). Callers must
// hold m.mu and must have already stopped any previous timer(s) on d.
func (m *Manager) armTurnTimerLocked(d *Duel) {
	d.turnSeq++
	seq := d.turnSeq
	threadID := d.ThreadID
	d.timer = time.AfterFunc(m.turnTimeout, func() { m.fireTimeout(threadID, seq) })

	d.warningTimer = nil
	if m.turnTimeout > m.turnWarningThreshold {
		d.warningTimer = time.AfterFunc(m.turnTimeout-m.turnWarningThreshold, func() { m.fireWarning(threadID, seq) })
	}
}

// fireWarning delivers the "time's running out" reminder for the turn
// identified by (threadID, seq), unless it's stale — the duel has since
// ended, or a move already advanced the turn (arming a new seq) before
// this fire acquired the lock.
func (m *Manager) fireWarning(threadID string, seq int) {
	m.mu.Lock()
	d, ok := m.duels[threadID]
	if !ok || d.turnSeq != seq {
		m.mu.Unlock()
		return
	}
	userID := d.CurrentTurn
	cb := m.onTurnWarning
	m.mu.Unlock()

	if cb != nil {
		cb(threadID, userID)
	}
}

func (m *Manager) fireTimeout(threadID string, seq int) {
	m.mu.Lock()
	d, ok := m.duels[threadID]
	if !ok || d.turnSeq != seq {
		// Stale fire: the duel already ended, or a move already advanced
		// the turn (and armed a new timer) before this fire acquired the
		// lock. Ignore it.
		m.mu.Unlock()
		return
	}
	result := d.Result(d.CurrentTurn, "hết giờ")
	m.endDuelLocked(d)
	cb := m.onDuelTimeout
	m.mu.Unlock()

	if cb != nil {
		cb(result)
	}
}

// TimeoutTurn ends the duel in threadID with the current-turn player
// losing by timeout. Exposed directly for testing; production code
// reaches this via the internal turn timer (see armTurnTimerLocked/fireTimeout).
func (m *Manager) TimeoutTurn(threadID string) (*DuelResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	d, ok := m.duels[threadID]
	if !ok {
		return nil, ErrDuelNotFound
	}
	result := d.Result(d.CurrentTurn, "hết giờ")
	m.endDuelLocked(d)
	return &result, nil
}

// endDuelLocked removes d from tracking and frees both players. Callers
// must hold m.mu and must have already stopped d.timer if relevant (a
// rejected Submit stops it explicitly; TimeoutTurn's timer has already
// fired so there is nothing to stop).
func (m *Manager) endDuelLocked(d *Duel) {
	delete(m.duels, d.ThreadID)
	delete(m.busyPlayers, d.Players[0])
	delete(m.busyPlayers, d.Players[1])
}

// Submit routes a word submission to the duel in threadID.
//
//   - err is ErrDuelNotFound if no active duel exists in threadID.
//   - isMove is false if there IS an active duel but it isn't userID's
//     turn — the message is not a move at all (e.g. spectator chat, or
//     the other player posting early); result and ended are zero/nil.
//   - If isMove is true, result.Accepted is false, and result.Ended is
//     true, userID has exhausted all retries this turn and the duel just
//     ended with them losing — ended is the non-nil final DuelResult.
//   - If isMove is true, result.Accepted is false, and result.Ended is
//     false, the word was rejected but userID still has retries left —
//     ended is nil and the turn timer is left untouched (it keeps
//     counting down toward the same deadline; a retry doesn't buy more
//     time).
//   - If isMove is true and result.Accepted is true, the duel continues —
//     ended is nil and the turn timer has been reset for the new current
//     player.
func (m *Manager) Submit(threadID, userID, raw string) (result SubmitResult, isMove bool, ended *DuelResult, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	d, active := m.duels[threadID]
	if !active {
		return SubmitResult{}, false, nil, ErrDuelNotFound
	}

	dict := m.dicts[d.Language]
	result, isMove = Submit(d, dict, userID, raw)
	if !isMove {
		return result, false, nil, nil
	}

	if result.Accepted {
		d.timer.Stop()
		if d.warningTimer != nil {
			d.warningTimer.Stop()
		}
		m.armTurnTimerLocked(d)
		return result, true, nil, nil
	}

	if !result.Ended {
		// Retry allowed: the existing timer (and warning timer, if any)
		// keeps counting down toward the same deadline, untouched.
		return result, true, nil, nil
	}

	d.timer.Stop()
	if d.warningTimer != nil {
		d.warningTimer.Stop()
	}
	r := d.Result(userID, result.Reason)
	m.endDuelLocked(d)
	return result, true, &r, nil
}

// newSeededWord picks a random dictionary entry for lang and returns it
// once confirmed chainable under duel mode's exact rules (excluding
// itself as its own continuation) — a duel must never start already
// stuck. Falls back to the last candidate if none proved chainable within
// maxSeedAttempts (should not happen against any real dictionary).
func newSeededWord(dict *dictionary.Dictionary, lang wordchain.Language, rng *rand.Rand) string {
	var candidate string
	for attempt := 0; attempt < maxSeedAttempts; attempt++ {
		candidate = dict.Random(rng)
		if canChainExact(dict, candidate, lang) {
			return candidate
		}
	}
	return candidate
}

// canChainExact reports whether some OTHER dictionary entry could validly
// continue from lastWord under duel mode's exact/diacritic-sensitive
// rules (used only for seed selection — duel mode has no post-seed
// dead-end check; a stuck player simply loses on their turn). lastWord is
// already an exact-form dictionary entry (e.g. from dict.Random), so
// NormalizeSpacing here is a no-op in practice, but keeps the function
// robust if ever called with un-normalized input.
func canChainExact(dict *dictionary.Dictionary, lastWord string, lang wordchain.Language) bool {
	exclude := map[string]struct{}{textnorm.NormalizeSpacing(lastWord): {}}
	switch lang {
	case wordchain.LanguageVI:
		syllables := textnorm.Syllables(lastWord)
		if len(syllables) == 0 {
			return false
		}
		return dict.HasExactContinuationBySyllable(syllables[len(syllables)-1], exclude)
	case wordchain.LanguageEN:
		r, ok := textnorm.LastRune(lastWord)
		if !ok {
			return false
		}
		return dict.HasExactContinuationByLetter(r, exclude)
	default:
		return false
	}
}
