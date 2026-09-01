# Word Chain Discord Bot

Bot Discord chơi trò nối từ (tiếng Việt và tiếng Anh).

## Setup

See `.env.example` for required/optional configuration. Copy it to `.env`
and fill in `DISCORD_TOKEN` at minimum.

```bash
cp .env.example .env
go run ./cmd/bot
```

## Commands

| Command | Description |
|---|---|
| `/wordchain start language:<vi\|en>` | Bắt đầu ván nối từ mới trong kênh này |
| `/wordchain stop` | Kết thúc ván nối từ, hiển thị tóm tắt |

## Known limitations (v1)

- Game state is in-memory only — restarting the bot ends any active games.
- No persistent scores/leaderboard.
