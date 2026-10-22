# Word Chain Discord Bot

**English** | [Tiếng Việt](README.vi.md)

A Discord bot for playing word chain (Vietnamese and English).

## Features

- `/wordchain start language:<vi|en>`: start a new game in this channel.
- `/wordchain stop`: end the game and show a summary (words chained, players).
- `/wordchain reset`: end the current game and immediately start a new one in
  the same language (equivalent to `stop` then `start` with the same `language`).
- Free play: while a game is running, just type in the channel. The bot reacts
  with ✅/❌ and explains why if a word is rejected.
- Auto-reset on dead end: as soon as a word is accepted, the bot checks the
  dictionary. If no unused word can continue the chain, the game ends and a new
  one in the same language starts immediately, with an announcement in the
  channel. Works for both Vietnamese and English.
- Auto-reset when everyone is stuck: after `MAX_FAILED_ATTEMPTS` (default 10)
  consecutive rejected submissions since the last accepted word (even if the
  same person keeps retrying), the game ends and a new one in the same language
  starts. Each rejection below the threshold reports how many attempts are
  left, and an accepted word resets the counter to 0. Works for both languages.
  Set `MAX_FAILED_ATTEMPTS=0` to disable.
- Letting other bots play: by default the bot ignores every message sent by
  other bots. Set `ALLOWED_BOT_IDS` in `.env` to a comma-separated list of bot
  IDs (for example `ALLOWED_BOT_IDS=1249619368174948443,1333391121912430592`)
  and their messages count as normal moves. An invalid ID makes the bot fail
  at startup. The bot never reacts to its own messages, even if its own ID is
  in the list, and duel threads only accept messages from humans.

## Duel mode (1v1)

- `/wordchain duel opponent:<user> language:<vi|en>`: challenge another player
  to a 1v1 match. The opponent has 60 seconds to press "Accept" or "Decline".
- On accept, the bot creates a dedicated thread for the match. It picks a
  random first word (always one that can be continued) and randomly decides who
  goes first, then players alternate.
- **Duel rules are stricter than normal mode**: Vietnamese diacritics must be
  exact (no accent-insensitive matching) and each player has 30 seconds per
  turn. Each turn allows up to 3 attempts: a wrong word costs one attempt (the
  30-second clock keeps running and is not extended), and a third wrong attempt
  or a timeout loses the match immediately. The bot warns once when 10 seconds
  remain on a turn.
- The match ends with an announcement in the thread: the winner, why the loser
  lost, the full word chain, and the total word count. The thread is not
  deleted or locked afterwards.
- Each player can be in only one challenge or match at a time.

## Rules

- **Vietnamese**: each word has exactly 2 syllables; the first syllable of the
  new word must equal the last syllable of the previous word (for example
  `con mèo` → `mèo béo`).
- **English**: the first letter of the new word must equal the last letter of
  the previous word (for example `apple` → `elephant`). English words must not
  contain diacritics. Vietnamese words with diacritics (for example `Tày`) are
  always rejected in an English game, even if the accent-stripped form matches
  a real English word.
- A word already used in the game cannot be used again.
- A player cannot play twice in a row; someone else must play in between.
- The word must exist in the loaded dictionary (`data/words_vi.txt` /
  `data/words_en.txt`).

## Setup

### Requirements

- Go 1.23+
- A Discord bot token (enable **Message Content Intent** in the Developer
  Portal)

### Configure

```bash
cp .env.example .env
```

Set `DISCORD_TOKEN` (required). Set `DISCORD_GUILD_ID` if you want slash
commands registered instantly for one server instead of waiting for global
propagation (which can take up to an hour).

See `.env.example` for all environment variables.

### Run

**Development:**

```bash
go run ./cmd/bot
```

**Build a binary:**

```bash
make build
./bin/wordchain-bot
```

**Docker:**

```bash
make docker
docker run --env-file .env wordchain-bot
```

**Docker Compose (deploy to a server):**

`docker-compose.prod.yml` deploys a prebuilt image from a registry. It does not
build on the host, which only needs Docker, this file, and `.env`.

```bash
cp .env.example .env   # set DISCORD_TOKEN (and DISCORD_GUILD_ID if needed)
docker compose -f docker-compose.prod.yml pull
docker compose -f docker-compose.prod.yml up -d
```

To publish a new image from your dev machine:

```bash
docker build -t phuc16/wordchain-bot:latest .
docker push phuc16/wordchain-bot:latest
```

**Building on Apple Silicon (arm64) for an amd64 server:**

`docker buildx build --platform linux/amd64` runs the whole build (including
`go mod download`) under QEMU emulation, which almost always crashes (the Go
runtime segfaults resolving DNS under emulation; it is not a bug in this code).
Use the dedicated Make target to avoid emulation entirely: it compiles natively
on the host (Go cross-compiles without QEMU) and only packages the prebuilt
binary into an image with `Dockerfile.crossbuild`:

```bash
make docker-push-amd64
# or pick a different image/tag:
make docker-push-amd64 IMAGE=phuc16/wordchain-bot TAG=20260902-abc1234
```

`TAG` pins the version (default `latest`). Use a fixed tag (date or git sha) in
production instead of `latest`; otherwise you cannot tell which build is
running, and a `pull` can silently change the running code on restart.

## Project structure

```
.
├── cmd/bot/              # Entry point
├── internal/
│   ├── config/           # Configuration from environment variables
│   ├── textnorm/         # String normalization/matching (accent stripping, syllable splitting)
│   ├── dictionary/       # Loading and lookup of the VI/EN dictionaries
│   ├── wordchain/        # Game logic (state + rules), independent of Discord
│   ├── duel/             # 1v1 duel logic (turns, timers, attempts), independent of Discord
│   └── discord/          # Slash commands and message handling
└── data/                 # VI/EN dictionaries (one word per line)
```

## Current limitations

- Game state is kept in memory only; restarting the bot loses running games.
- No persistent scores or leaderboard.
- Normal mode is free play (anyone can play at any time); strict turn order
  exists only in duel mode.
- The Vietnamese dictionary (see `data/SOURCES.md`) merges several source
  dictionaries and is not a complete corpus. Some compounds that are
  semantically reasonable but not standard dictionary entries (for example
  "xát muối") may be rejected.
