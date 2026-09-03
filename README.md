# Word Chain Discord Bot

Bot Discord chơi trò nối từ (tiếng Việt và tiếng Anh).

## Tính năng

- `/wordchain start language:<vi|en>` — Bắt đầu ván nối từ mới trong kênh này.
- `/wordchain stop` — Kết thúc ván, hiển thị tóm tắt (số từ đã nối, số người chơi).
- `/wordchain reset` — Kết thúc ván hiện tại và bắt đầu ngay ván mới cùng
  ngôn ngữ (tương đương `stop` rồi `start` lại cùng `language`).
- Chơi tự do: khi ván đang diễn ra, chỉ cần nhắn tin bình thường trong kênh —
  bot sẽ thả ✅/❌ và giải thích lý do nếu từ không hợp lệ.
- Tự động reset: nếu không có ai nối đúng trong `IDLE_TIMEOUT_MINUTES` phút
  (mặc định 5) **và** từ cuối cùng thực sự không thể nối tiếp được nữa
  (không còn từ nào trong từ điển hợp lệ và chưa dùng), ván hiện tại tự kết
  thúc và một ván mới cùng ngôn ngữ bắt đầu ngay, kèm thông báo trong kênh.
  Nếu từ cuối vẫn còn có thể nối được, ván sẽ không bị reset dù đã im lặng
  lâu. Đặt `IDLE_TIMEOUT_MINUTES=0` để tắt hoàn toàn.
- Riêng ván tiếng Việt còn có mốc dự phòng `VI_HARD_RESET_MINUTES` (mặc
  định 60): nếu quá lâu (mặc định 1 tiếng) mà không ai nối đúng, ván sẽ tự
  reset **dù từ cuối vẫn còn có thể nối được**. Không áp dụng cho ván
  tiếng Anh. Đặt `VI_HARD_RESET_MINUTES=0` để tắt.

## Luật chơi

- **Tiếng Việt**: mỗi từ gồm đúng 2 âm tiết; âm tiết đầu của từ mới phải
  trùng với âm tiết cuối của từ trước đó (vd: `con mèo` → `mèo béo`).
- **English**: chữ cái đầu của từ mới phải trùng với chữ cái cuối của từ
  trước đó (e.g. `apple` → `elephant`). Từ tiếng Anh không được chứa dấu —
  tiếng Việt có dấu (vd: `Tày`) luôn bị từ chối trong ván English, kể cả
  khi bỏ dấu trùng với một từ tiếng Anh có thật.
- Từ đã dùng trong ván không được dùng lại.
- Người chơi không được nối 2 lần liên tiếp — phải có người khác nối giữa
  chừng.
- Từ phải có trong từ điển đã nạp (`data/words_vi.txt` / `data/words_en.txt`).

## Setup

### Yêu cầu

- Go 1.23+
- Discord Bot Token (bật **Message Content Intent** trong Developer Portal)

### Cấu hình

```bash
cp .env.example .env
```

Điền `DISCORD_TOKEN` (bắt buộc). Điền `DISCORD_GUILD_ID` nếu muốn slash
command đăng ký ngay lập tức cho 1 server thay vì đợi global propagation
(có thể mất tới 1 giờ).

Xem toàn bộ biến môi trường trong `.env.example`.

### Chạy

**Development:**

```bash
go run ./cmd/bot
```

**Build binary:**

```bash
make build
./bin/wordchain-bot
```

**Docker:**

```bash
make docker
docker run --env-file .env wordchain-bot
```

**Docker Compose (deploy lên server):**

`docker-compose.prod.yml` deploy một image đã build sẵn từ registry — không
build tại chỗ, host chỉ cần Docker + file này + `.env`.

```bash
cp .env.example .env   # điền DISCORD_TOKEN (và DISCORD_GUILD_ID nếu cần)
docker compose -f docker-compose.prod.yml pull
docker compose -f docker-compose.prod.yml up -d
```

Để publish image mới từ máy dev:

```bash
docker build -t phuc16/wordchain-bot:latest .
docker push phuc16/wordchain-bot:latest
```

**Build từ máy Apple Silicon (arm64) để deploy lên server amd64:**

`docker buildx build --platform linux/amd64` chạy toàn bộ build (kể cả
`go mod download`) qua QEMU giả lập — việc này bị crash gần như chắc chắn
(Go runtime segfault khi resolve DNS trong môi trường giả lập, không phải
lỗi code). Dùng target Make riêng để tránh giả lập hoàn toàn: compile
native trên máy host (Go cross-compile không cần QEMU) rồi chỉ đóng gói
binary đã build sẵn vào image bằng `Dockerfile.crossbuild`:

```bash
make docker-push-amd64
# hoặc chỉ định image/tag khác:
make docker-push-amd64 IMAGE=phuc16/wordchain-bot TAG=20260902-abc1234
```

`IMAGE_TAG` ghim phiên bản (mặc định `latest`) — nên dùng tag cố định (ngày
hoặc git sha) ở production thay vì `latest`, vì không biết build nào đang
chạy và `pull` có thể âm thầm đổi code đang chạy khi restart.

## Cấu trúc project

```
.
├── cmd/bot/              # Entry point
├── internal/
│   ├── config/           # Cấu hình từ biến môi trường
│   ├── textnorm/         # Chuẩn hoá/so khớp chuỗi (bỏ dấu, tách âm tiết)
│   ├── dictionary/       # Nạp và tra cứu từ điển VI/EN
│   ├── wordchain/        # Logic game (state + luật chơi), không phụ thuộc Discord
│   └── discord/          # Slash command + xử lý tin nhắn
└── data/                 # Từ điển VI/EN (mỗi dòng 1 từ)
```

## Giới hạn hiện tại (v1)

- Trạng thái ván chơi chỉ lưu trong bộ nhớ — restart bot sẽ làm mất ván
  đang diễn ra.
- Chưa có điểm số/leaderboard lâu dài.
- Chưa hỗ trợ chế độ chơi theo lượt nghiêm ngặt (hiện tại là chơi tự do,
  ai cũng có thể nối bất cứ lúc nào).
- Từ điển tiếng Việt (xem `data/SOURCES.md`) là tổng hợp nhiều từ điển gốc,
  không phải kho ngữ liệu đầy đủ — một số cụm từ ghép hợp lý về ngữ nghĩa
  nhưng không phải mục từ điển chuẩn (vd: "xát muối") có thể bị từ chối.
