# 1-on-1 Duel Mode — Design Spec

Date: 2026-09-06
Status: Approved

## Summary

A second, independent game mode for wordchain-bot: a strict, turn-based 1-on-1
word chain duel between two challenged players, played out in a dedicated
Discord thread. Complements the existing casual free-for-all mode; does not
replace or modify it.

## Goals

- Any player can challenge any other (human, non-bot) player to a duel.
- The opponent has 60 seconds to accept or decline.
- On acceptance, the bot creates a thread and the two players alternate
  turns, 30 seconds each, chaining words as strictly as possible — Vietnamese
  tone marks and any diacritics matter exactly (unlike casual mode).
- The duel ends the instant a player gives an unchainable word or times out;
  the other player wins. Result (winner, reason, full chain, word count) is
  posted in the thread.
- The thread is never archived, locked, or deleted by the bot after the duel
  ends — it remains as a normal, readable record.

## Non-goals (v1)

- Spectator interaction (reactions/votes from non-participants) — out of
  scope.
- Rematch / best-of-N series — a finished duel is final; a new duel is a new
  `/wordchain duel` command.
- Elo/ranking/leaderboard of duel results — no persistence beyond the
  thread's own message history.
- Multiple simultaneous duels or challenges per player — enforced as a
  constraint, not a feature to build around (see below).

## Architecture

A new, independent package, **not** touching `internal/wordchain` (casual
mode) at all:

```
internal/
├── duel/
│   ├── duel.go          # Duel struct, NewDuel, Submit (strict validation + turn logic)
│   ├── challenge.go      # Challenge struct, lifecycle (accept/decline/expire)
│   ├── manager.go        # Manager: tracks challenges + duels + per-player busy state
│   └── *_test.go
└── discord/
    └── duel.go           # /wordchain duel subcommand, button interaction handler,
                           # thread creation, in-thread message handler
```

**Why separate from `internal/wordchain`:** duel rules are genuinely
different (diacritic-sensitive Vietnamese matching, strict turn enforcement,
a per-turn 3-attempt limit instead of casual mode's whole-game
failed-attempts counter, per-turn timers) rather than a stricter variant of
the same rules. Threading a "strict mode" flag through the casual engine's
already-tuned `Submit`/`validateVIChain` would complicate code and tests
that currently work well, for a mode with different enough semantics (e.g.
no "same player twice" rule — turns are structurally enforced by whose
message is even considered — and attempts reset per-turn rather than
persisting for the whole game) that it doesn't actually share much logic
once written out.

**What IS reused:** `internal/dictionary.Dictionary` (see the one addition
below) and `internal/textnorm`'s pure helpers (`NormalizeSpacing`,
`Syllables`, `FirstRune`, `LastRune`). `wordchain.Language` (`"vi"`/`"en"`)
is reused as-is for the language type — a trivial shared value type, no
engine logic.

**Dictionary addition:** `Dictionary.Contains` is diacritic-insensitive
(built for casual mode). Duel mode needs an exact, diacritic-sensitive
membership check. `Dictionary.Load` gains a second index — `exact
map[string]struct{}`, keyed by `NormalizeSpacing(line)` (lowercase + trimmed,
diacritics preserved, no stripping) — and a new method `ContainsExact(word
string) bool`. Purely additive; `Contains`'s existing behavior and callers
are unchanged.

**Concurrency:** `duel.Manager` holds one `sync.Mutex` guarding all its
maps, matching `wordchain.Manager`'s pattern. Every timer callback
(`time.AfterFunc`) and every Discord interaction handler acquires this lock
and re-checks that the challenge/duel it targets is still the current,
unresolved one for that ID before mutating anything — a button click and a
timer firing at nearly the same moment must not both "win" and double-apply
an outcome.

## Components

### `duel.Manager`

```go
type Manager struct {
    mu           sync.Mutex
    challenges   map[string]*Challenge // keyed by challenge message ID
    duels        map[string]*Duel      // keyed by thread ID
    busyPlayers  map[string]string     // userID -> challenge message ID or thread ID they're tied up in
    dicts        map[wordchain.Language]*dictionary.Dictionary
    rng          *rand.Rand
}

func NewManager(viDict, enDict *dictionary.Dictionary, rng *rand.Rand) *Manager

// IssueChallenge validates (not self, not already busy either side) and
// registers a new pending Challenge. Returns ErrAlreadyBusy if either
// player already has a pending challenge or active duel.
func (m *Manager) IssueChallenge(challengeMsgID, channelID, challengerID, opponentID string, lang wordchain.Language) (*Challenge, error)

// Accept resolves a pending challenge (if still pending) into a new Duel
// seeded with a chainable random word, keyed by the given new threadID.
// Returns ErrChallengeNotFound if it already expired/was declined/doesn't exist.
func (m *Manager) Accept(challengeMsgID, threadID string) (*Duel, error)

// Decline resolves a pending challenge as declined. Returns
// ErrChallengeNotFound if it's no longer pending.
func (m *Manager) Decline(challengeMsgID string) error

// Expire resolves a pending challenge as expired (60s timeout fired).
// Returns ErrChallengeNotFound if it was already resolved by Accept/Decline
// (the timer callback must tolerate this — see Concurrency above).
func (m *Manager) Expire(challengeMsgID string) error

// Submit routes a word submission to the duel in threadID, but ONLY if
// userID is the player whose turn it currently is — otherwise it is
// silently ignored (SubmitResult zero value, ok=false) so spectator/off-turn
// chat in the thread is never treated as a move. Returns ErrDuelNotFound if
// no duel is active in threadID.
func (m *Manager) Submit(threadID, userID, raw string) (result SubmitResult, ok bool, err error)

// TimeoutTurn ends the duel in threadID with the current-turn player losing
// by timeout, if the duel is still active and it's still that player's turn
// (the 30s timer must tolerate a move having just been accepted in the
// interim). Returns the final DuelResult, or ErrDuelNotFound/no-op info if
// already resolved.
func (m *Manager) TimeoutTurn(threadID string) (*DuelResult, error)
```

### `duel.Challenge`

```go
type Challenge struct {
    ChannelID     string
    ChallengerID  string
    OpponentID    string
    Language      wordchain.Language
    Timer         *time.Timer // 60s; stopped on Accept/Decline
}
```

### `duel.Duel`

```go
type Duel struct {
    ThreadID       string
    Language       wordchain.Language
    Chain          []string
    used           map[string]struct{} // exact (diacritic-sensitive) keys
    Players        [2]string           // [0] = challenger, [1] = opponent
    CurrentTurn    string              // userID
    Contributions  map[string]int      // userID -> words successfully played
    Timer          *time.Timer         // 30s per turn; reset on each accepted move
}

type SubmitResult struct {
    Accepted bool
    Reason   string // Vietnamese explanation when Accepted is false (the losing reason)
}

// DuelResult is returned when a duel ends, whatever the cause.
type DuelResult struct {
    ThreadID    string
    WinnerID    string
    LoserID     string
    Reason      string // e.g. "hết giờ", "nối sai (không có trong từ điển)", etc.
    Chain       []string
    WordCount   int
}
```

### `internal/discord/duel.go`

- Slash subcommand `/wordchain duel opponent:<user> language:<vi|en>`.
  Validates via `Manager.IssueChallenge`; on success posts a message with
  Accept/Decline buttons in the current channel and starts the 60s
  `time.AfterFunc`. On failure (busy, self-challenge, bot target), replies
  with the specific reason.
- Button interaction handler: verifies the clicker is the opponent (any
  other clicker gets a quiet no-op / ephemeral note); routes to
  `Manager.Accept` or `Manager.Decline`. On accept: creates a public thread
  off the challenge message, calls `Accept` with the new thread ID (a coin
  flip decides who goes first — not always the challenger), posts the seed
  word in the thread, starts the first 30s turn timer, edits the original
  challenge message to show acceptance + a link to the thread.
- Thread message handler (separate from casual mode's `onMessageCreate`,
  keyed by whether `m.ChannelID` is a duel thread): calls `Manager.Submit`;
  on accepted move, resets the 30s timer for the new current player and
  reacts ✅; on a rejected move that still has retries left this turn,
  reacts ❌ and replies with the reason + remaining-attempts count (the
  30s timer is left untouched — a wrong guess costs attempts, not time);
  on a losing move (3rd consecutive miss this turn), posts the
  `DuelResult` via a shared `postDuelResult` helper; on ignored (not-your-
  turn / no active duel), does nothing.
- Timer callbacks (60s expire, 30s timeout) call into `Manager` and, if a
  state change actually happened (not a stale/already-resolved fire), post
  the appropriate message via the discordgo session.

## Data Flow

1. `/wordchain duel opponent:@B language:vi` → `Manager.IssueChallenge` →
   channel message with buttons + 60s timer started.
2. B clicks Accept → button handler creates thread → `Manager.Accept` →
   `Duel` created, seeded with a random chainable word (reusing the same
   retry-until-chainable approach as casual mode's `newSeededGame`, adapted
   to the duel's exact/diacritic-sensitive dictionary check) → a coin flip
   picks who goes first, 30s timer started.
3. The current player posts a word in the thread → thread handler →
   `Manager.Submit` → if accepted: chain grows, turn flips, timer resets;
   if rejected and retries remain this turn: reason + remaining-attempts
   count posted, timer left untouched, same player may try again; if
   rejected on the 3rd consecutive miss: `DuelResult` (this player loses)
   posted, duel removed from `Manager`.
4. Repeat step 3, alternating on each accepted move, until someone loses
   (3 consecutive wrong words on one turn) or a 30s timer fires with no
   valid move from the current player (timeout loss).
5. Thread is left exactly as it is — no archive/lock/delete call.

## Validation Order (per submission, strict)

1. Sender must be `Duel.CurrentTurn` — otherwise silently ignored (not a
   loss, not even a reply; just not their turn).
2. Vietnamese: exactly 2 syllables, first syllable must equal the last
   syllable of the previous word **exactly, diacritics included**. English:
   first letter must equal the last letter of the previous word (already
   effectively diacritic-free since English dictionary entries are ASCII).
3. Not already used in this duel (exact-form key).
4. Must exist in the dictionary via `ContainsExact` (exact diacritics).

A failure at 2–4 costs one of the current player's 3 attempts for this
turn; the 30s clock keeps running unaffected (a wrong guess costs
attempts, not time). The 3rd consecutive failure on one turn ends the duel
immediately — that player loses. An accepted word resets the attempt
counter to 0 for the next player's turn.

## Error Handling

- **Self-challenge or challenging a bot** → rejected immediately, no
  challenge posted.
- **Either player already busy** (pending challenge or active duel) →
  rejected immediately with a message naming which player is busy.
- **Race between Accept/Decline and the 60s expire timer** → whichever
  resolves first under the mutex wins; the other is a no-op (checked via
  `ErrChallengeNotFound`).
- **Race between a move being submitted and the 30s timeout firing** →
  same pattern; `Manager.Submit` and `Manager.TimeoutTurn` both re-check
  the duel is still active and it's still the relevant player's turn under
  the same lock.
- **Thread creation fails** (permissions, rate limit) → log the error,
  reply in the origin channel that the duel could not start, clear the
  challenge's busy state for both players so they aren't stuck unable to
  start a new one.
- **Bot restart mid-duel** → accepted data loss for v1, consistent with
  casual mode: in-memory only, no persistence. The thread remains but the
  bot no longer processes messages in it as duel moves.

## Testing

- `internal/dictionary`: `ContainsExact` — exact match true, diacritic
  variant false, case-insensitive true (matches existing `Contains`
  case-insensitivity, just not diacritic-insensitivity).
- `internal/duel`: table-driven tests for `Duel`'s turn/validation logic —
  correct-turn acceptance, wrong-turn silent ignore, exactly-2-syllable
  Vietnamese diacritic-sensitive matching (a candidate starting with `"ve"`
  or `"vẻ"` must be rejected as a chain mismatch when the required syllable
  is `"về"` — only an exact diacritic match is accepted), English
  letter-chain, already-used rejection, not-in-dictionary rejection, turn
  alternation after an accepted move, contribution counts.
- `Manager`: challenge issuance busy-state rejection (self, bot, already
  busy either side), Accept/Decline/Expire mutual exclusion (only one can
  resolve a given challenge), Submit routing + turn enforcement, TimeoutTurn
  ending the duel with the correct loser, races between Submit and
  TimeoutTurn resolved consistently (a move landing in the same instant a
  timeout would have fired is not double-processed).
- `internal/discord`: no automated tests (discordgo/threads/buttons aren't
  practically unit-testable, consistent with the rest of this project) —
  verified via manual smoke test: issue a real duel between two test
  accounts, accept it, play a short match to a win, a loss-by-bad-word, and
  a loss-by-timeout, confirm the thread is left open and untouched
  afterward.

## Turn Warning

10 seconds before a turn's 30s clock runs out, the bot posts a single
reminder in the thread ("⏰ <@player> còn 10 giây để nối từ!") naming
whoever's turn it is. This is a one-shot warning, not a live-updating
countdown — chosen to avoid the API load of editing a message every
second over a 30s window. Implemented as a second `time.AfterFunc` per
turn (`Duel.warningTimer`, `Manager.turnWarningThreshold`), guarded by the
same `turnSeq` staleness check as the main turn timer so a superseded
warning (turn already won) never fires. `Manager.turnWarningThreshold` is
configurable (10s in production); a `turnTimeout` at or below the
threshold skips arming a warning entirely.

## Open Questions / Future Work (explicitly deferred)

- Rematch button on the result message.
- Duel history/leaderboard.
- A live-updating countdown display was considered and rejected in favor
  of the one-shot warning above (see "Turn Warning").

## Implementation-Time Deviations

- `Duel` gained an unexported `timer *time.Timer` field (not in this
  design's original struct sketch) so `Manager` can stop/rearm the
  per-turn timer directly on the duel it belongs to. Purely additive,
  no public API change.
- A concurrency hazard was found during implementation review: a turn
  timer firing at nearly the same instant as a valid `Submit` could race
  for the manager's lock and, if the timer's stale fire lost then won
  the race, wrongly end the duel against the player who had just started
  their new turn. Fixed by adding `Duel.turnSeq int`, incremented each
  time a turn timer is (re)armed; the timer's fire handler checks the
  sequence under the lock and no-ops if it's stale. No design-level
  change — this is an internal correctness fix within `Manager`.
- The final whole-branch review noted two small UX deltas from the
  spec's exact wording, both judged acceptable rather than fixed: (1) a
  losing move now gets a ❌ reaction before the result message posts
  (the spec's text implied no reaction on a loss) — kept because it
  gives the losing player immediate feedback rather than a silent pause
  before the result arrives; (2) the "already busy" rejection message is
  generic ("một trong hai người…") rather than naming which specific
  player is busy — kept because naming the busy player risks leaking
  who's mid-duel-with-whom to an unrelated challenger, which the generic
  wording avoids.
