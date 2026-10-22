# Word Chain Discord Bot

[English](README.md) | **Tiếng Việt**

Bot Discord chơi trò nối từ (tiếng Việt và tiếng Anh).

## Tính năng

- `/wordchain start language:<vi|en>` — Bắt đầu ván nối từ mới trong kênh này.
- `/wordchain stop` — Kết thúc ván, hiển thị tóm tắt (số từ đã nối, số người chơi).
- `/wordchain reset` — Kết thúc ván hiện tại và bắt đầu ngay ván mới cùng
  ngôn ngữ (tương đương `stop` rồi `start` lại cùng `language`).
- Chơi tự do: khi ván đang diễn ra, chỉ cần nhắn tin bình thường trong kênh —
  bot sẽ thả ✅/❌ và giải thích lý do nếu từ không hợp lệ.
- Tự động reset khi bí từ: ngay khi một từ được chấp nhận, bot kiểm tra
  luôn — nếu không còn từ nào trong từ điển có thể nối tiếp (đã dùng hết
  hoặc không tồn tại), ván hiện tại kết thúc và một ván mới cùng ngôn ngữ
  bắt đầu ngay lập tức, kèm thông báo trong kênh. Áp dụng cho cả tiếng
  Việt và tiếng Anh, không cần chờ.
- Tự động reset khi mọi người bí (không tìm ra từ để nối): nếu có
  `MAX_FAILED_ATTEMPTS` (mặc định 10) lần thử liên tiếp đều bị từ chối kể
  từ từ đúng gần nhất — kể cả khi cùng một người thử lại nhiều lần — ván
  tự kết thúc và bắt đầu ván mới cùng ngôn ngữ. Mỗi lần bị từ chối (trước
  khi đạt ngưỡng), bot sẽ báo còn bao nhiêu lần thử nữa. Một từ được chấp
  nhận sẽ đặt lại bộ đếm về 0. Áp dụng cho cả tiếng Việt và tiếng Anh. Đặt
  `MAX_FAILED_ATTEMPTS=0` để tắt.
- Cho phép bot khác chơi: mặc định bot bỏ qua mọi tin nhắn do bot khác gửi.
  Đặt `ALLOWED_BOT_IDS` trong `.env` là danh sách ID bot (ngăn cách bằng dấu
  phẩy, ví dụ `ALLOWED_BOT_IDS=1249619368174948443,1333391121912430592`) để
  tin nhắn của các bot đó được tính là lượt chơi như người thường. ID không
  hợp lệ sẽ làm bot báo lỗi ngay khi khởi động. Bot không bao giờ phản ứng
  với tin nhắn của chính mình, kể cả khi ID của nó nằm trong danh sách, và
  thread đấu 1-1 vẫn chỉ nhận tin nhắn từ người thật.

## Chế độ đấu 1-1 (Duel)

- `/wordchain duel opponent:<user> language:<vi|en>` — thách đấu 1-1 với
  người chơi khác. Đối thủ có 60 giây để bấm "Chấp nhận" hoặc "Từ chối".
- Khi chấp nhận, bot tạo một thread riêng cho trận đấu. Bot chọn ngẫu
  nhiên một từ đầu tiên (luôn đảm bảo có thể nối tiếp được) và bốc thăm
  ngẫu nhiên ai đi trước, sau đó luân phiên.
- **Luật đấu 1-1 nghiêm ngặt hơn chế độ thường**: dấu tiếng Việt phải
  chính xác tuyệt đối (không bỏ qua dấu), mỗi người có 30 giây cho mỗi
  lượt. Mỗi lượt được thử tối đa 3 lần — nối sai chỉ trừ một lượt thử
  (đồng hồ 30 giây vẫn tiếp tục chạy, không được cộng thêm giờ), sai đến
  lần thứ 3 hoặc hết giờ là thua ngay lập tức. Bot nhắc một lần khi còn 10
  giây cho lượt đó.
- Trận đấu kết thúc với một thông báo trong thread: người thắng, lý do
  người thua, toàn bộ chuỗi từ, và tổng số từ. Thread không bị xoá hay
  khoá sau khi trận đấu kết thúc.
- Mỗi người chỉ có thể tham gia một thách đấu/trận đấu tại một thời điểm.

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

`TAG` ghim phiên bản (mặc định `latest`) — nên dùng tag cố định (ngày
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
│   ├── duel/             # Logic đấu 1-1 (lượt, đồng hồ, số lần thử), không phụ thuộc Discord
│   └── discord/          # Slash command + xử lý tin nhắn
└── data/                 # Từ điển VI/EN (mỗi dòng 1 từ)
```

## Giới hạn hiện tại

- Trạng thái ván chơi chỉ lưu trong bộ nhớ — restart bot sẽ làm mất ván
  đang diễn ra.
- Chưa có điểm số/leaderboard lâu dài.
- Chế độ thường là chơi tự do (ai cũng có thể nối bất cứ lúc nào); luật
  theo lượt nghiêm ngặt chỉ có ở chế độ đấu 1-1.
- Từ điển tiếng Việt (xem `data/SOURCES.md`) là tổng hợp nhiều từ điển gốc,
  không phải kho ngữ liệu đầy đủ — một số cụm từ ghép hợp lý về ngữ nghĩa
  nhưng không phải mục từ điển chuẩn (vd: "xát muối") có thể bị từ chối.
