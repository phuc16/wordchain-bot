# Word Chain Discord Bot — Design Spec

Date: 2026-09-01
Status: Approved

## Summary

A new Discord bot, `wordchain-bot`, whose first feature is a "nối từ" (word chain)
game supporting Vietnamese (2-syllable compound-word chaining) and English
(letter chaining). Built in Go with `discordgo`, following the same
`cmd/internal/pkg` project layout as the other bots in this workspace
(`VCG-super-bot`, `discord-hook`, `stream-notify-bot`), and deployed the same
way (Docker image run under supervisord in the `all-in-one` container).

This is a new, standalone project — not a feature added to `VCG-super-bot`.

## Goals

- Play a word-chain game in any Discord text channel, in Vietnamese or English.
- Casual, low-friction play: once a game is running, players just type normal
  messages — no slash command needed per word.
- Keep v1 lean: no persistent storage, no scoring/leaderboard system, no
  multi-language mixed games. Those are explicitly out of scope for v1.

## Non-goals (v1)

- Persisting game state or history across bot restarts.
- Point/score systems or cross-session leaderboards.
- Strict turn-order enforcement / player join lists.
- Prefix/fuzzy dictionary search (e.g. autocomplete, "did you mean").

## Architecture

```
wordchain-bot/
├── cmd/bot/main.go           # wiring: load config, load dictionaries, start discordgo session
├── internal/
│   ├── config/                # env vars (DISCORD_TOKEN, LOG_LEVEL, ...)
│   ├── dictionary/             # loads/holds VI + EN wordlists, exposes lookup + random-word
│   ├── wordchain/               # pure game engine — no discordgo import at all
│   │   ├── game.go             # Game struct: language, chain, usedWords, lastPlayerID, contributions
│   │   ├── manager.go          # map[channelID]*Game guarded by sync.Mutex
│   │   └── engine.go           # validation rules (syllable/letter match, no-repeat, no-same-player-twice)
│   └── discord/                # adapter: slash commands + MessageCreate handler, calls into wordchain
├── data/
│   ├── words_vi.txt            # 2-syllable Vietnamese compound words
│   └── words_en.txt            # English word list
├── Dockerfile, Makefile, go.mod, README.md
```

**Why this split:** the game rules (what counts as a valid next word) are the
part with real logic and edge cases, worth unit-testing in isolation without a
live Discord session. `internal/discord` stays a thin adapter: parse event →
call engine → format reply. This mirrors the `internal/<domain>` isolation
pattern already used across the sibling bots.

**Concurrency model:** a single `Manager` in `internal/wordchain` holds
`map[channelID]*Game` behind a `sync.Mutex`. Each incoming message or slash
command locks, mutates, unlocks. No goroutine-per-game — unnecessary at this
scale (one Discord gateway connection, sequential-ish message volume).

**Memory footprint:** dictionaries are loaded once at startup into
`map[string]struct{}` for O(1) exact lookup (no trie needed — no prefix
search is required, only exact-match validation and random-word seeding).
Estimated footprint: ~10–40 MB total for both wordlists combined, negligible
next to other services in the `all-in-one` container. Per-channel game state
is a handful of KB even with many concurrent games.

## Commands

| Command | Description |
|---|---|
| `/wordchain start language:<vi\|en>` | Starts a game in the current channel. Fails if one is already active. Seeds a random word from the chosen dictionary and posts it. |
| `/wordchain stop` | Ends the active game in the current channel. Posts a summary: final chain length, chain preview, per-player contribution counts. Clears channel state. |
| `/wordchain reset` | Added 2026-09-02. Ends the active game and immediately starts a new one in the same channel, in the same `Language` the ended game was using — atomically, under the same lock as `StartGame`/`StopGame`, so no other channel activity can interleave between the stop and the start. Posts the ended game's summary followed by the new game's seed word. Fails (`ErrNoActiveGame`) if no game is running, since there's no language to carry forward. |

## Game Rules

Once a game is active in a channel, every non-bot message in that channel is
treated as a word submission (unless it's empty / embeds-or-attachment-only
with no text). Submissions are normalized (trim, lowercase, collapse
whitespace; diacritics are stripped only for comparison, never for storage or
display) and validated in this order:

1. **Same player twice in a row** → rejected. The player who submitted the
   previous word cannot submit the next one; someone else must go in between.
2. **Chain match**:
   - Vietnamese: the first syllable of the submission must equal the last
     syllable of the previous chain word (e.g. `con mèo` → `mèo béo`).
   - English: the first letter of the submission must equal the last letter
     of the previous chain word.
3. **Already used** in this game's chain → rejected.
4. **Dictionary membership** — the submission must be a real word/compound in
   the loaded wordlist for the game's language → rejected if not found.

On success: append to chain, mark used, update `lastPlayerID`, increment that
player's contribution count, react ✅.

On failure: react ❌ and reply with the specific reason (e.g. "❌ Từ đã dùng
rồi", "❌ Phải bắt đầu bằng \"mèo\"", "❌ Không tìm thấy trong từ điển", "❌ Đợi
người khác nối trước đã") — this teaches players the rule instead of leaving
them guessing. A rejected word does **not** break or reset the chain; the
previous word remains the one to chain from.

## Data Flow

1. Discord gateway → `discord.onMessageCreate(session, msg)`.
2. Adapter checks `manager.HasActiveGame(channelID)`; no-op if none.
3. Adapter normalizes text, calls `wordchain.Engine.Submit(game, userID, text)`
   → returns `(ok bool, reason string)`.
4. Adapter reacts ✅/❌ and, on failure, replies with the reason.
5. Slash commands (`/wordchain start|stop`) go through the same `Manager`,
   guarded by the same per-channel mutex, so a racing message and
   `/wordchain stop` can't corrupt state.

## Error Handling

- **Dictionary load failure at startup** → log fatal, exit. Fail fast rather
  than run with a broken/empty wordlist.
- **Empty / non-text messages** → ignored, not treated as a submission attempt.
- **Concurrent `/wordchain start`** → mutex serializes; second caller is told
  a game is already active.
- **Bot restart mid-game** → accepted data loss for v1 (in-memory only, no
  persistence). The channel's game silently disappears; subsequent messages
  are ignored until `/wordchain start` is run again. This limitation will be
  documented in the README.
- **Discord API errors** (rate limits, missing permissions) on reacting/
  replying → logged, handler continues without crashing.

## Testing

- `internal/wordchain`: table-driven unit tests — valid chain continuation
  (VI syllable + EN letter), rejected repeat word, rejected same-player-twice,
  rejected non-dictionary word, rejected wrong-starting-syllable/letter,
  case/diacritic-insensitive matching, stop-game summary correctness (chain
  length, per-player counts).
- `internal/dictionary`: load success/failure, lookup, random-word seeding
  (deterministic via injected rand source for tests).
- `internal/discord`: thin adapter, covered lightly with discordgo struct
  fixtures where feasible; primarily verified via manual smoke testing since
  discordgo isn't easily mockable end-to-end.
- Manual smoke test before merge: run the bot against a real Discord test
  server, play a short VI game and a short EN game end-to-end, including at
  least one rejected submission of each rule type.

## Immediate Dead-End Auto-Reset (added 2026-09-02, revised 2026-09-04)

`Game.LastActivityAt` (a `time.Time`) is set on `NewGame` and refreshed on
every *accepted* submission — rejected submissions do not count as
activity (still used by the force-end fallback below).

**2026-09-04 revision:** dead-end detection is no longer a periodic poll.
`Manager.Submit` now checks `CanChain(game, dict)`
(`internal/wordchain/continuation.go`) immediately after accepting a word:
if the resulting chain has no valid, unused continuation left in the
dictionary, the game is reset in place atomically, in the same
lock-guarded call that accepted the word — before the caller even gets a
response. This replaced the original design (a 5-minute-idle threshold
plus a periodic `CanChain` poll), which is no longer needed: a dead end is
now caught the instant it happens, for both languages, rather than up to
`IDLE_TIMEOUT_MINUTES` + a poll interval later. `Submit` returns an
additional `*AutoReset` (nil unless this fired).

`CanChain` is backed by two `Dictionary` indices built once at `Load` time
— `bySyllablePrefix` (first syllable → matching entries' comparable keys,
for Vietnamese) and `byFirstLetter` (first rune → matching entries, for
English) — so each check is a lookup into a small candidate list rather
than a scan of the full wordlist (~370k entries for English), then a
linear check of that list against the game's `used` set to see if any
candidate is still unused. Verified against the real wordlists: single-
digit microseconds per call — negligible next to Discord's own network
round-trip for posting the reaction/reply.

`internal/discord/messages.go`'s `onMessageCreate` checks the returned
`*AutoReset` after handling the normal accept/reject reaction and, if
non-nil, immediately posts the reset notification via
`Client.notifyAutoReset` (`internal/discord/autoreset.go`) — no polling
goroutine involved for this path at all.

## Vietnamese Dictionary Update (added 2026-09-02)

`data/words_vi.txt` was widened from a single source to two, merged and
deduplicated: the existing [Hồ Ngọc Đức dictionary](http://www.informatik.uni-leipzig.de/~duc/software/misc/wordlist.html)
(via `duyet/vietnamese-wordlist`'s `Viet74K.txt` mirror) plus Vietnamese
Wiktionary (via `undertheseanlp/dictionary`'s aggregation), both filtered to
2-syllable letters-only entries with the same strict regex established for
the original Task 3 cleanup. Net effect: 48,448 → 50,769 entries (+2,321,
+4.8%). A third available source (`tudientv`) was excluded — its own
provenance is listed as unknown authorship, which doesn't meet a
"trustable source" bar. Full attribution and license notes: `data/SOURCES.md`.

This does not, and cannot, make the dictionary complete: both merged
sources are headword dictionaries, and compositional Vietnamese phrases
that aren't lexicalized as standalone entries (e.g. "xát muối") won't
appear in any dictionary-based source. See Open Questions below.

## English Mode Requires Pure ASCII (added 2026-09-02)

Diacritic-insensitive comparison (`ComparableKey`, restored by the
2026-09-02 revert above) is intentionally **language-scoped**, not global:
it applies to Vietnamese matching, but English mode additionally rejects
any submission containing a non-ASCII character before chain-matching or
dictionary lookup even run (`validateENChain` in `internal/wordchain/engine.go`,
via an `isASCII` guard). This closes the specific reported case where
`"Tày"` (a Vietnamese proper noun) was accepted in an English game because
stripping its diacritic produces `"tay"`, a real — if obscure — English
dictionary word. Vietnamese mode is unaffected: `"ra về"` still chains to
`"ve vãn"` exactly as before.

## Failed-Attempts Auto-Reset (added 2026-09-03, replaced 2026-09-06)

**2026-09-03 version (now removed):** a Vietnamese-only 60-minute
unconditional timer (`VI_HARD_RESET_MINUTES`/`CheckForceEndGames`),
independent of `CanChain`, polled every 30s by a background goroutine.
Live use showed this fired on its own schedule regardless of whether
anyone was actually trying, and felt like unwanted spam during ordinary
lulls in activity (lunch breaks, overnight gaps) rather than tracking
genuine "nobody can solve this" situations.

**2026-09-06 replacement:** an attempt-based signal instead of a wall-clock
one. `Game.FailedAttempts int` counts consecutive *rejected* submissions
since the last accepted word — every rejection reason counts, including
`RejectSamePlayer` (a deliberate choice: a single impatient player
repeatedly failing is still evidence nobody has the next word). An
accepted word resets the counter to 0.

`Manager.Submit` checks this after handling a rejection: if
`Game.FailedAttempts >= Manager.maxFailedAttempts` (set via `NewManager`,
`<= 0` disables the whole feature), the game resets in place — same
`resetLocked` machinery as the dead-end path — with reason
`AutoResetTooManyFailures`. Below the threshold, the rejection's `Reason`
text is annotated with the number of attempts remaining (e.g. `"... (còn 2
lần thử trước khi ván tự động reset)"`), so players see the countdown
building rather than being surprised by a sudden reset. Applies to both
languages identically — no language-scoping this time.

This removed the last background poller in `internal/discord` entirely:
both dead-end (`AutoResetStuck`) and too-many-failures
(`AutoResetTooManyFailures`) resets are now detected synchronously inside
the same `Submit` call that triggered them, so `Client.Open`/`Close` no
longer start or stop any goroutine, and `Client.notifyAutoReset`
(`internal/discord/autoreset.go`, replacing `forceend.go`) is called
directly from `onMessageCreate` rather than from a ticker.

Configurable via `MAX_FAILED_ATTEMPTS` (default 10; `0` disables).

## Two Bugs Fixed From Live Play (2026-09-06)

**Missing too-many-failures notification.** `internal/discord/messages.go`'s
`onMessageCreate` sent the rejection reply and then `return`ed inside the
`if !result.Accepted` branch — but `AutoResetTooManyFailures` always
accompanies a *rejected* result (only `AutoResetStuck` accompanies an
accepted one), so the `if autoReset != nil` check right after it was
unreachable dead code for that path. Players saw the countdown tick down
in rejection replies but never got a channel message when the reset
actually fired. Fixed by removing the early `return`, so both branches now
fall through to the `autoReset` check unconditionally.

**Seed word could itself be a dead end.** `StartGame` and `resetLocked`
called `dict.Random(m.rng)` directly with no check that the picked word
could actually be continued — against a small or unlucky dictionary
region, a game could start (or reset into) a word with zero valid
continuations, making it unsolvable from message one. Fixed with
`Manager.newSeededGame(channelID, lang)`: picks a random candidate,
constructs the `Game`, and checks `CanChain` on it — retrying (up to
`maxSeedAttempts = 50`) until a chainable seed is found, falling back to
the last candidate only if the dictionary is pathologically small (e.g.
the single-entry fixtures used in some tests). Verified against the real
dictionaries: 1000 VI + 1000 EN game starts across different RNG seeds,
100% chainable, ~17µs/game total overhead — negligible.

## Open Questions / Future Work (explicitly deferred)

- Persisting game state across restarts (e.g. JSON snapshot on SIGTERM).
- Point/score system and leaderboards.
- Strict turn-order mode as an alternative to free-for-all.
- Handling compositional phrases the dictionary sources don't lexicalize as
  standalone headwords (e.g. "xát muối") — no static dictionary merge fully
  solves this; would need either per-syllable validation instead of whole-
  phrase lookup, or a moderator-driven live wordlist patch command.
