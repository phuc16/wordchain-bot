# Word Chain Discord Bot Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Ship a standalone Go Discord bot (`wordchain-bot`) whose first feature is a free-for-all Vietnamese/English word-chain ("nối từ") game, playable via `/wordchain start|stop` and plain channel messages.

**Architecture:** A pure, discordgo-free game engine (`internal/wordchain`, `internal/dictionary`, `internal/textnorm`) holds all chain/validation logic and is unit-tested in isolation; a thin adapter (`internal/discord`) wires Discord events to that engine. State is in-memory only (a single `Manager` with `map[channelID]*Game` behind one `sync.Mutex`), matching the approved spec.

**Tech Stack:** Go 1.24+, `github.com/bwmarrin/discordgo`, `github.com/rs/zerolog`, `golang.org/x/text` (diacritic stripping). No database.

## Global Constraints

- Project layout follows sibling bots in this workspace: `cmd/<binary>/main.go`, `internal/<domain>/...`, `pkg/` only if something is meant to be imported externally (not needed here).
- Module path: `github.com/phuc16/wordchain-bot` (matches `VCG-super-bot` / `stream-notify-bot` convention).
- Logging: `github.com/rs/zerolog`, structured fields use underscore naming (e.g. `channel_id`, `user_id`, `vi_words`) per the user's global log-field convention.
- No persistence layer, no scoring/leaderboard system, no strict turn-order mode — all explicitly out of scope for v1 per the approved spec.
- Deployment target is Docker, run under supervisord in the user's `all-in-one` container — this plan builds and verifies the Docker image locally; it does not perform a remote deploy (not requested).
- All bot-facing reply text is in Vietnamese (the bot's own voice), regardless of which language a given game is played in.

---

### Task 1: Project scaffolding + config

**Files:**
- Create: `go.mod`
- Create: `.gitignore`
- Create: `.env.example`
- Create: `Makefile`
- Create: `Dockerfile`
- Create: `README.md`
- Create: `internal/config/config.go`
- Test: `internal/config/config_test.go`

**Interfaces:**
- Produces: `config.Config{DiscordToken, DiscordGuildID, LogLevel, VIWordlistPath, ENWordlistPath string}`, `config.LoadFromEnv() (Config, error)`.

- [ ] **Step 1: Initialize the Go module**

Run:
```bash
cd /Users/phucth/vibes/wordchain-bot
go mod init github.com/phuc16/wordchain-bot
```
Expected: creates `go.mod` with `module github.com/phuc16/wordchain-bot` and a `go 1.24` (or newer installed toolchain) directive.

- [ ] **Step 2: Add `.gitignore`**

```gitignore
bin/
*.log
.env
```

- [ ] **Step 3: Add `.env.example`**

```env
# Required
DISCORD_TOKEN=

# Optional — if set, slash commands register instantly to this guild instead
# of globally (global registration can take up to an hour to propagate).
DISCORD_GUILD_ID=

# Optional (defaults shown)
LOG_LEVEL=info
VI_WORDLIST_PATH=data/words_vi.txt
EN_WORDLIST_PATH=data/words_en.txt
```

- [ ] **Step 4: Write the failing config test**

```go
// internal/config/config_test.go
package config

import "testing"

func TestLoadFromEnv_MissingToken(t *testing.T) {
	t.Setenv("DISCORD_TOKEN", "")

	_, err := LoadFromEnv()
	if err == nil {
		t.Fatal("expected error when DISCORD_TOKEN is unset, got nil")
	}
}

func TestLoadFromEnv_Defaults(t *testing.T) {
	t.Setenv("DISCORD_TOKEN", "test-token")
	t.Setenv("DISCORD_GUILD_ID", "")
	t.Setenv("LOG_LEVEL", "")
	t.Setenv("VI_WORDLIST_PATH", "")
	t.Setenv("EN_WORDLIST_PATH", "")

	cfg, err := LoadFromEnv()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.DiscordToken != "test-token" {
		t.Errorf("DiscordToken = %q, want %q", cfg.DiscordToken, "test-token")
	}
	if cfg.LogLevel != "info" {
		t.Errorf("LogLevel = %q, want %q", cfg.LogLevel, "info")
	}
	if cfg.VIWordlistPath != "data/words_vi.txt" {
		t.Errorf("VIWordlistPath = %q, want %q", cfg.VIWordlistPath, "data/words_vi.txt")
	}
	if cfg.ENWordlistPath != "data/words_en.txt" {
		t.Errorf("ENWordlistPath = %q, want %q", cfg.ENWordlistPath, "data/words_en.txt")
	}
}

func TestLoadFromEnv_Overrides(t *testing.T) {
	t.Setenv("DISCORD_TOKEN", "test-token")
	t.Setenv("DISCORD_GUILD_ID", "guild-123")
	t.Setenv("LOG_LEVEL", "debug")
	t.Setenv("VI_WORDLIST_PATH", "/custom/vi.txt")
	t.Setenv("EN_WORDLIST_PATH", "/custom/en.txt")

	cfg, err := LoadFromEnv()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.DiscordGuildID != "guild-123" {
		t.Errorf("DiscordGuildID = %q, want %q", cfg.DiscordGuildID, "guild-123")
	}
	if cfg.LogLevel != "debug" {
		t.Errorf("LogLevel = %q, want %q", cfg.LogLevel, "debug")
	}
	if cfg.VIWordlistPath != "/custom/vi.txt" {
		t.Errorf("VIWordlistPath = %q, want %q", cfg.VIWordlistPath, "/custom/vi.txt")
	}
	if cfg.ENWordlistPath != "/custom/en.txt" {
		t.Errorf("ENWordlistPath = %q, want %q", cfg.ENWordlistPath, "/custom/en.txt")
	}
}
```

- [ ] **Step 5: Run the tests to verify they fail**

Run: `go test ./internal/config/... -v`
Expected: FAIL — `internal/config/config.go` doesn't exist yet (build error: `no Go files in ...` or `undefined: LoadFromEnv`).

- [ ] **Step 6: Write the implementation**

```go
// internal/config/config.go
package config

import (
	"fmt"
	"os"
)

// Config holds all runtime configuration for the bot, loaded from
// environment variables.
type Config struct {
	DiscordToken   string
	DiscordGuildID string
	LogLevel       string
	VIWordlistPath string
	ENWordlistPath string
}

// LoadFromEnv reads configuration from environment variables. DISCORD_TOKEN
// is required; all other fields fall back to sensible defaults.
func LoadFromEnv() (Config, error) {
	token := os.Getenv("DISCORD_TOKEN")
	if token == "" {
		return Config{}, fmt.Errorf("DISCORD_TOKEN is required")
	}

	return Config{
		DiscordToken:   token,
		DiscordGuildID: os.Getenv("DISCORD_GUILD_ID"),
		LogLevel:       envOrDefault("LOG_LEVEL", "info"),
		VIWordlistPath: envOrDefault("VI_WORDLIST_PATH", "data/words_vi.txt"),
		ENWordlistPath: envOrDefault("EN_WORDLIST_PATH", "data/words_en.txt"),
	}, nil
}

func envOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
```

- [ ] **Step 7: Run the tests to verify they pass**

Run: `go test ./internal/config/... -v`
Expected: `PASS` for `TestLoadFromEnv_MissingToken`, `TestLoadFromEnv_Defaults`, `TestLoadFromEnv_Overrides`.

- [ ] **Step 8: Add `Makefile`**

```makefile
.PHONY: build run test clean docker

build:
	go build -o bin/wordchain-bot ./cmd/bot

run: build
	./bin/wordchain-bot

test:
	go test ./...

clean:
	rm -rf bin/

docker:
	docker build -t wordchain-bot .
```

- [ ] **Step 9: Add `Dockerfile`**

```dockerfile
FROM golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /wordchain-bot ./cmd/bot

FROM gcr.io/distroless/static-debian12
COPY --from=build /wordchain-bot /wordchain-bot
COPY --from=build /src/data /data
ENTRYPOINT ["/wordchain-bot"]
```

- [ ] **Step 10: Add `README.md` skeleton**

```markdown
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
```

- [ ] **Step 11: Commit**

```bash
git add go.mod .gitignore .env.example Makefile Dockerfile README.md internal/config
git commit -m "feat: scaffold wordchain-bot project with config loading

Co-Authored-By: Claude Sonnet 5 <noreply@anthropic.com>"
```

---

### Task 2: Text normalization utilities

**Files:**
- Create: `internal/textnorm/textnorm.go`
- Test: `internal/textnorm/textnorm_test.go`

**Interfaces:**
- Consumes: nothing (pure, first logic package).
- Produces: `textnorm.NormalizeSpacing(s string) string`, `textnorm.StripDiacritics(s string) string`, `textnorm.ComparableKey(s string) string`, `textnorm.Syllables(s string) []string`, `textnorm.FirstRune(s string) (rune, bool)`, `textnorm.LastRune(s string) (rune, bool)`.

- [ ] **Step 1: Write the failing tests**

```go
// internal/textnorm/textnorm_test.go
package textnorm

import (
	"reflect"
	"testing"
)

func TestNormalizeSpacing(t *testing.T) {
	cases := map[string]string{
		"  Con   Mèo  ": "con mèo",
		"HELLO":         "hello",
		"":               "",
		"   ":            "",
	}
	for in, want := range cases {
		if got := NormalizeSpacing(in); got != want {
			t.Errorf("NormalizeSpacing(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestStripDiacritics(t *testing.T) {
	cases := map[string]string{
		"mèo":  "meo",
		"mẹ":   "me",
		"hello": "hello",
	}
	for in, want := range cases {
		if got := StripDiacritics(in); got != want {
			t.Errorf("StripDiacritics(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestComparableKey(t *testing.T) {
	if got, want := ComparableKey("  Con MÈO  "), "con meo"; got != want {
		t.Errorf("ComparableKey = %q, want %q", got, want)
	}
}

func TestSyllables(t *testing.T) {
	got := Syllables("con meo")
	want := []string{"con", "meo"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Syllables = %v, want %v", got, want)
	}
}

func TestFirstLastRune(t *testing.T) {
	first, ok := FirstRune("apple")
	if !ok || first != 'a' {
		t.Errorf("FirstRune = %q, %v, want 'a', true", first, ok)
	}
	last, ok := LastRune("apple")
	if !ok || last != 'e' {
		t.Errorf("LastRune = %q, %v, want 'e', true", last, ok)
	}
	if _, ok := FirstRune(""); ok {
		t.Error("FirstRune(\"\") should return ok=false")
	}
	if _, ok := LastRune(""); ok {
		t.Error("LastRune(\"\") should return ok=false")
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/textnorm/... -v`
Expected: FAIL — package `internal/textnorm` has no non-test Go files yet.

- [ ] **Step 3: Add the `golang.org/x/text` dependency and write the implementation**

```go
// internal/textnorm/textnorm.go
package textnorm

import (
	"strings"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// NormalizeSpacing lowercases s and collapses/trims whitespace. It does not
// touch diacritics — the result is still safe to use for display.
func NormalizeSpacing(s string) string {
	fields := strings.Fields(strings.ToLower(s))
	return strings.Join(fields, " ")
}

// StripDiacritics removes combining diacritical marks (e.g. Vietnamese tone
// marks) from s. Intended for comparison purposes only — never use the
// result for display or storage.
func StripDiacritics(s string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	result, _, err := transform.String(t, s)
	if err != nil {
		return s
	}
	return result
}

// ComparableKey produces the normalized form used for chain-matching and
// used-word lookups: lowercase, collapsed whitespace, diacritics stripped.
func ComparableKey(s string) string {
	return StripDiacritics(NormalizeSpacing(s))
}

// Syllables splits an already-normalized (whitespace-collapsed) string into
// syllables.
func Syllables(s string) []string {
	return strings.Fields(s)
}

// FirstRune returns the first rune of s and true, or (0, false) if s is empty.
func FirstRune(s string) (rune, bool) {
	for _, r := range s {
		return r, true
	}
	return 0, false
}

// LastRune returns the last rune of s and true, or (0, false) if s is empty.
func LastRune(s string) (rune, bool) {
	var last rune
	found := false
	for _, r := range s {
		last = r
		found = true
	}
	return last, found
}
```

Run:
```bash
go mod tidy
```
Expected: `go.mod`/`go.sum` gain a `golang.org/x/text` requirement.

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/textnorm/... -v`
Expected: `PASS` for all five tests.

- [ ] **Step 5: Commit**

```bash
git add go.mod go.sum internal/textnorm
git commit -m "feat: add text normalization utilities for word chain matching

Co-Authored-By: Claude Sonnet 5 <noreply@anthropic.com>"
```

---

### Task 3: Wordlist data files + dictionary package

**Files:**
- Create: `data/words_vi.txt`
- Create: `data/words_en.txt`
- Create: `internal/dictionary/dictionary.go`
- Test: `internal/dictionary/dictionary_test.go`

**Interfaces:**
- Consumes: `textnorm.ComparableKey(s string) string` (Task 2).
- Produces: `dictionary.Dictionary`, `dictionary.Load(path string) (*Dictionary, error)`, `(*Dictionary) Contains(word string) bool`, `(*Dictionary) Random(rng *rand.Rand) string`, `(*Dictionary) Size() int`.

- [ ] **Step 1: Download and filter the Vietnamese wordlist**

```bash
mkdir -p data
curl -fsSL https://raw.githubusercontent.com/duyet/vietnamese-wordlist/master/Viet74K.txt -o /tmp/viet74k.txt
awk 'NF==2 { print tolower($0) }' /tmp/viet74k.txt | sort -u > data/words_vi.txt
wc -l data/words_vi.txt
```
Expected: `data/words_vi.txt` exists and contains many thousands of lines, each exactly two space-separated lowercase syllables (e.g. `con mèo`). If `curl` fails because the sandbox has no network access, stop and flag this step for a human to run — do not substitute a hand-written list, since the game's dictionary check depends on this being a real, reasonably comprehensive wordlist.

- [ ] **Step 2: Download and filter the English wordlist**

```bash
curl -fsSL https://raw.githubusercontent.com/dwyl/english-words/master/words_alpha.txt -o /tmp/words_alpha.txt
grep -E '^[a-z]{2,}$' /tmp/words_alpha.txt | sort -u > data/words_en.txt
wc -l data/words_en.txt
```
Expected: `data/words_en.txt` exists and contains hundreds of thousands of lowercase alphabetic words, one per line. Same fallback note as Step 1 if network access is unavailable.

- [ ] **Step 3: Write the failing dictionary tests (using small fixture files, not the full real wordlists)**

```go
// internal/dictionary/dictionary_test.go
package dictionary

import (
	"math/rand"
	"os"
	"path/filepath"
	"testing"
)

func writeFixture(t *testing.T, lines ...string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "words.txt")
	content := ""
	for _, l := range lines {
		content += l + "\n"
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("failed to write fixture: %v", err)
	}
	return path
}

func TestLoad_Success(t *testing.T) {
	path := writeFixture(t, "con mèo", "mèo béo", "", "  béo bụng  ")

	d, err := Load(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if d.Size() != 3 {
		t.Errorf("Size() = %d, want 3 (blank line must be skipped)", d.Size())
	}
}

func TestLoad_MissingFile(t *testing.T) {
	_, err := Load(filepath.Join(t.TempDir(), "does-not-exist.txt"))
	if err == nil {
		t.Fatal("expected error for missing file, got nil")
	}
}

func TestLoad_EmptyFile(t *testing.T) {
	path := writeFixture(t)

	_, err := Load(path)
	if err == nil {
		t.Fatal("expected error for empty wordlist, got nil")
	}
}

func TestContains(t *testing.T) {
	path := writeFixture(t, "con mèo", "mèo béo")
	d, err := Load(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	cases := map[string]bool{
		"con mèo": true,
		"CON MÈO": true,
		"con meo": true, // diacritic-insensitive per spec
		"con cho": false,
	}
	for word, want := range cases {
		if got := d.Contains(word); got != want {
			t.Errorf("Contains(%q) = %v, want %v", word, got, want)
		}
	}
}

func TestRandom(t *testing.T) {
	path := writeFixture(t, "con mèo", "mèo béo", "béo bụng")
	d, err := Load(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	rng := rand.New(rand.NewSource(1))
	word := d.Random(rng)
	if !d.Contains(word) {
		t.Errorf("Random() = %q, not present in dictionary", word)
	}
}

func TestLoad_RealWordlists(t *testing.T) {
	for _, path := range []string{"../../data/words_vi.txt", "../../data/words_en.txt"} {
		d, err := Load(path)
		if err != nil {
			t.Fatalf("Load(%q) failed: %v", path, err)
		}
		if d.Size() < 1000 {
			t.Errorf("Load(%q).Size() = %d, want >= 1000 (sanity check on real data)", path, d.Size())
		}
	}
}
```

- [ ] **Step 4: Run tests to verify they fail**

Run: `go test ./internal/dictionary/... -v`
Expected: FAIL — package `internal/dictionary` has no non-test Go files yet.

- [ ] **Step 5: Write the implementation**

```go
// internal/dictionary/dictionary.go
package dictionary

import (
	"bufio"
	"fmt"
	"math/rand"
	"os"
	"strings"

	"github.com/phuc16/wordchain-bot/internal/textnorm"
)

// Dictionary is a read-only, in-memory wordlist loaded once at startup.
// Lookups are diacritic-insensitive; entries preserve their original,
// display-form spelling for seeding/display purposes.
type Dictionary struct {
	entries []string
	lookup  map[string]struct{}
}

// Load reads path (one word/phrase per line, blank lines ignored) and
// returns a Dictionary. Returns an error if the file can't be read or
// contains no usable entries.
func Load(path string) (*Dictionary, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open wordlist %s: %w", path, err)
	}
	defer f.Close()

	d := &Dictionary{lookup: make(map[string]struct{})}

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		d.entries = append(d.entries, line)
		d.lookup[textnorm.ComparableKey(line)] = struct{}{}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read wordlist %s: %w", path, err)
	}
	if len(d.entries) == 0 {
		return nil, fmt.Errorf("wordlist %s is empty", path)
	}

	return d, nil
}

// Contains reports whether word (in any casing/diacritic form) exists in
// the dictionary.
func (d *Dictionary) Contains(word string) bool {
	_, ok := d.lookup[textnorm.ComparableKey(word)]
	return ok
}

// Random returns a random display-form entry from the dictionary.
func (d *Dictionary) Random(rng *rand.Rand) string {
	return d.entries[rng.Intn(len(d.entries))]
}

// Size returns the number of entries loaded.
func (d *Dictionary) Size() int {
	return len(d.entries)
}
```

- [ ] **Step 6: Run tests to verify they pass**

Run: `go test ./internal/dictionary/... -v`
Expected: `PASS` for all six tests, including `TestLoad_RealWordlists` against the files fetched in Steps 1–2.

- [ ] **Step 7: Commit**

```bash
git add data/words_vi.txt data/words_en.txt internal/dictionary
git commit -m "feat: add VI/EN wordlist data and dictionary loader

Co-Authored-By: Claude Sonnet 5 <noreply@anthropic.com>"
```

---

### Task 4: Game state + validation engine

**Files:**
- Create: `internal/wordchain/game.go`
- Create: `internal/wordchain/engine.go`
- Test: `internal/wordchain/engine_test.go`

**Interfaces:**
- Consumes: `textnorm.ComparableKey`, `textnorm.Syllables`, `textnorm.FirstRune`, `textnorm.LastRune` (Task 2); `dictionary.Dictionary` with `Contains(word string) bool` (Task 3).
- Produces: `wordchain.Language` (`LanguageVI`, `LanguageEN`), `wordchain.Game{ChannelID, Language, Chain []string, LastPlayerID string, Contributions map[string]int}`, `wordchain.NewGame(channelID string, lang Language, seedWord string) *Game`, `(*Game) Summary() Summary`, `wordchain.Summary{ChainLength int, Chain []string, Contributions map[string]int}`, `wordchain.SubmitResult{Accepted bool, Reason string}`, `wordchain.Submit(g *Game, dict *dictionary.Dictionary, userID, raw string) SubmitResult`.

- [ ] **Step 1: Write the failing engine tests**

```go
// internal/wordchain/engine_test.go
package wordchain

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/phuc16/wordchain-bot/internal/dictionary"
)

func fixtureDict(t *testing.T, lines ...string) *dictionary.Dictionary {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "words.txt")
	content := ""
	for _, l := range lines {
		content += l + "\n"
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("failed to write fixture: %v", err)
	}
	d, err := dictionary.Load(path)
	if err != nil {
		t.Fatalf("failed to load fixture dictionary: %v", err)
	}
	return d
}

func TestSubmit_VI_ValidChain(t *testing.T) {
	dict := fixtureDict(t, "con mèo", "mèo béo")
	g := NewGame("chan-1", LanguageVI, "con mèo")

	result := Submit(g, dict, "user-a", "mèo béo")

	if !result.Accepted {
		t.Fatalf("expected accepted, got rejected: %s", result.Reason)
	}
	if len(g.Chain) != 2 || g.Chain[1] != "mèo béo" {
		t.Errorf("Chain = %v, want [\"con mèo\" \"mèo béo\"]", g.Chain)
	}
	if g.LastPlayerID != "user-a" {
		t.Errorf("LastPlayerID = %q, want %q", g.LastPlayerID, "user-a")
	}
	if g.Contributions["user-a"] != 1 {
		t.Errorf("Contributions[user-a] = %d, want 1", g.Contributions["user-a"])
	}
}

func TestSubmit_VI_WrongStartingSyllable(t *testing.T) {
	dict := fixtureDict(t, "con mèo", "béo bụng")
	g := NewGame("chan-1", LanguageVI, "con mèo")

	result := Submit(g, dict, "user-a", "béo bụng")

	if result.Accepted {
		t.Fatal("expected rejection for mismatched starting syllable")
	}
	if len(g.Chain) != 1 {
		t.Errorf("Chain should be unchanged on rejection, got %v", g.Chain)
	}
}

func TestSubmit_VI_AlreadyUsed(t *testing.T) {
	dict := fixtureDict(t, "con mèo", "mèo béo")
	g := NewGame("chan-1", LanguageVI, "con mèo")

	first := Submit(g, dict, "user-a", "mèo béo")
	if !first.Accepted {
		t.Fatalf("setup: expected first submit accepted, got %s", first.Reason)
	}

	g.Chain = append(g.Chain, "béo bụng") // pretend chain continued elsewhere
	result := Submit(g, dict, "user-b", "mèo béo")

	if result.Accepted {
		t.Fatal("expected rejection for already-used word")
	}
}

func TestSubmit_SamePlayerTwiceInARow(t *testing.T) {
	dict := fixtureDict(t, "con mèo", "mèo béo")
	g := NewGame("chan-1", LanguageVI, "con mèo")

	first := Submit(g, dict, "user-a", "mèo béo")
	if !first.Accepted {
		t.Fatalf("setup: expected first submit accepted, got %s", first.Reason)
	}

	result := Submit(g, dict, "user-a", "béo bụng")

	if result.Accepted {
		t.Fatal("expected rejection: same player cannot go twice in a row")
	}
}

func TestSubmit_NotInDictionary(t *testing.T) {
	dict := fixtureDict(t, "con mèo")
	g := NewGame("chan-1", LanguageVI, "con mèo")

	result := Submit(g, dict, "user-a", "mèo hoang")

	if result.Accepted {
		t.Fatal("expected rejection: word not in dictionary")
	}
}

func TestSubmit_VI_DiacriticInsensitiveMatch(t *testing.T) {
	dict := fixtureDict(t, "con mèo", "mèo béo")
	g := NewGame("chan-1", LanguageVI, "con mèo")

	result := Submit(g, dict, "user-a", "meo beo") // no diacritics, still matches "mèo béo"

	if !result.Accepted {
		t.Fatalf("expected diacritic-insensitive match to be accepted, got: %s", result.Reason)
	}
	if g.Chain[1] != "meo beo" {
		t.Errorf("Chain should preserve the submitted display form, got %v", g.Chain)
	}
}

func TestSubmit_EN_ValidChain(t *testing.T) {
	dict := fixtureDict(t, "apple", "elephant")
	g := NewGame("chan-1", LanguageEN, "apple")

	result := Submit(g, dict, "user-a", "elephant")

	if !result.Accepted {
		t.Fatalf("expected accepted, got rejected: %s", result.Reason)
	}
}

func TestSubmit_EN_WrongStartingLetter(t *testing.T) {
	dict := fixtureDict(t, "apple", "banana")
	g := NewGame("chan-1", LanguageEN, "apple")

	result := Submit(g, dict, "user-a", "banana")

	if result.Accepted {
		t.Fatal("expected rejection for mismatched starting letter")
	}
}

func TestGame_Summary(t *testing.T) {
	dict := fixtureDict(t, "con mèo", "mèo béo", "béo bụng")
	g := NewGame("chan-1", LanguageVI, "con mèo")
	Submit(g, dict, "user-a", "mèo béo")
	Submit(g, dict, "user-b", "béo bụng")

	summary := g.Summary()

	if summary.ChainLength != 3 {
		t.Errorf("ChainLength = %d, want 3", summary.ChainLength)
	}
	if summary.Contributions["user-a"] != 1 || summary.Contributions["user-b"] != 1 {
		t.Errorf("Contributions = %v, want each contributor at 1", summary.Contributions)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/wordchain/... -v`
Expected: FAIL — package `internal/wordchain` has no non-test Go files yet.

- [ ] **Step 3: Write `game.go`**

```go
// internal/wordchain/game.go
package wordchain

import "github.com/phuc16/wordchain-bot/internal/textnorm"

// Language identifies which chaining ruleset and dictionary a game uses.
type Language string

const (
	LanguageVI Language = "vi"
	LanguageEN Language = "en"
)

// Game holds all state for one active word-chain game in one channel.
type Game struct {
	ChannelID     string
	Language      Language
	Chain         []string
	used          map[string]struct{}
	LastPlayerID  string
	Contributions map[string]int
}

// NewGame creates a new game seeded with the given first word.
func NewGame(channelID string, lang Language, seedWord string) *Game {
	return &Game{
		ChannelID:     channelID,
		Language:      lang,
		Chain:         []string{seedWord},
		used:          map[string]struct{}{textnorm.ComparableKey(seedWord): {}},
		Contributions: make(map[string]int),
	}
}

// Summary is an immutable snapshot of a game's final state, returned when
// the game ends.
type Summary struct {
	ChainLength   int
	Chain         []string
	Contributions map[string]int
}

// Summary returns a snapshot of the game's current state.
func (g *Game) Summary() Summary {
	contributions := make(map[string]int, len(g.Contributions))
	for k, v := range g.Contributions {
		contributions[k] = v
	}
	return Summary{
		ChainLength:   len(g.Chain),
		Chain:         append([]string(nil), g.Chain...),
		Contributions: contributions,
	}
}
```

- [ ] **Step 4: Write `engine.go`**

```go
// internal/wordchain/engine.go
package wordchain

import (
	"fmt"

	"github.com/phuc16/wordchain-bot/internal/dictionary"
	"github.com/phuc16/wordchain-bot/internal/textnorm"
)

// SubmitResult reports the outcome of a single word submission.
type SubmitResult struct {
	Accepted bool
	Reason   string // Vietnamese, user-facing explanation when Accepted is false
}

// Submit validates raw against g's current chain state and, if valid,
// mutates g to append it. dict must be the dictionary for g.Language.
// Callers are responsible for not calling Submit with empty/whitespace-only
// raw input.
func Submit(g *Game, dict *dictionary.Dictionary, userID, raw string) SubmitResult {
	trimmed := textnorm.NormalizeSpacing(raw)

	if g.LastPlayerID != "" && g.LastPlayerID == userID {
		return SubmitResult{Accepted: false, Reason: "❌ Bạn vừa nối rồi, hãy đợi người khác nối tiếp."}
	}

	prev := g.Chain[len(g.Chain)-1]

	switch g.Language {
	case LanguageVI:
		if reason, ok := validateVIChain(prev, trimmed); !ok {
			return SubmitResult{Accepted: false, Reason: reason}
		}
	case LanguageEN:
		if reason, ok := validateENChain(prev, trimmed); !ok {
			return SubmitResult{Accepted: false, Reason: reason}
		}
	default:
		return SubmitResult{Accepted: false, Reason: "❌ Ngôn ngữ ván chơi không hợp lệ."}
	}

	key := textnorm.ComparableKey(trimmed)
	if _, used := g.used[key]; used {
		return SubmitResult{Accepted: false, Reason: "❌ Từ này đã được dùng trong ván này rồi."}
	}

	if !dict.Contains(trimmed) {
		return SubmitResult{Accepted: false, Reason: "❌ Không tìm thấy từ này trong từ điển."}
	}

	g.Chain = append(g.Chain, trimmed)
	g.used[key] = struct{}{}
	g.LastPlayerID = userID
	g.Contributions[userID]++

	return SubmitResult{Accepted: true}
}

func validateVIChain(prev, candidate string) (reason string, ok bool) {
	newSyllables := textnorm.Syllables(textnorm.ComparableKey(candidate))
	if len(newSyllables) != 2 {
		return "❌ Từ phải gồm đúng 2 âm tiết.", false
	}

	prevSyllables := textnorm.Syllables(textnorm.ComparableKey(prev))
	expected := prevSyllables[len(prevSyllables)-1]
	if newSyllables[0] != expected {
		return fmt.Sprintf("❌ Từ phải bắt đầu bằng \"%s\".", expected), false
	}

	return "", true
}

func validateENChain(prev, candidate string) (reason string, ok bool) {
	prevLast, _ := textnorm.LastRune(textnorm.ComparableKey(prev))
	newFirst, _ := textnorm.FirstRune(textnorm.ComparableKey(candidate))
	if newFirst != prevLast {
		return fmt.Sprintf("❌ Từ phải bắt đầu bằng chữ \"%c\".", prevLast), false
	}

	return "", true
}
```

- [ ] **Step 5: Run tests to verify they pass**

Run: `go test ./internal/wordchain/... -v`
Expected: `PASS` for all nine tests.

- [ ] **Step 6: Commit**

```bash
git add internal/wordchain/game.go internal/wordchain/engine.go internal/wordchain/engine_test.go
git commit -m "feat: add word chain game state and validation engine

Co-Authored-By: Claude Sonnet 5 <noreply@anthropic.com>"
```

---

### Task 5: Per-channel game manager

**Files:**
- Create: `internal/wordchain/manager.go`
- Test: `internal/wordchain/manager_test.go`

**Interfaces:**
- Consumes: `dictionary.Dictionary` (Task 3); `Game`, `NewGame`, `Submit`, `SubmitResult`, `Summary`, `Language` (Task 4).
- Produces: `wordchain.ErrGameAlreadyActive`, `wordchain.ErrNoActiveGame`, `wordchain.Manager`, `wordchain.NewManager(viDict, enDict *dictionary.Dictionary, rng *rand.Rand) *Manager`, `(*Manager) StartGame(channelID string, lang Language) (*Game, error)`, `(*Manager) StopGame(channelID string) (Summary, error)`, `(*Manager) HasActiveGame(channelID string) bool`, `(*Manager) Submit(channelID, userID, raw string) (SubmitResult, error)`.

- [ ] **Step 1: Write the failing manager tests**

```go
// internal/wordchain/manager_test.go
package wordchain

import (
	"math/rand"
	"os"
	"path/filepath"
	"testing"

	"github.com/phuc16/wordchain-bot/internal/dictionary"
)

func testManager(t *testing.T) *Manager {
	t.Helper()
	dir := t.TempDir()

	viPath := filepath.Join(dir, "vi.txt")
	if err := os.WriteFile(viPath, []byte("con mèo\nmèo béo\n"), 0o644); err != nil {
		t.Fatalf("failed to write vi fixture: %v", err)
	}
	enPath := filepath.Join(dir, "en.txt")
	if err := os.WriteFile(enPath, []byte("apple\nelephant\n"), 0o644); err != nil {
		t.Fatalf("failed to write en fixture: %v", err)
	}

	viDict, err := dictionary.Load(viPath)
	if err != nil {
		t.Fatalf("failed to load vi dict: %v", err)
	}
	enDict, err := dictionary.Load(enPath)
	if err != nil {
		t.Fatalf("failed to load en dict: %v", err)
	}

	return NewManager(viDict, enDict, rand.New(rand.NewSource(1)))
}

func TestManager_StartGame(t *testing.T) {
	m := testManager(t)

	game, err := m.StartGame("chan-1", LanguageVI)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(game.Chain) != 1 {
		t.Errorf("expected seeded chain of length 1, got %v", game.Chain)
	}
	if !m.HasActiveGame("chan-1") {
		t.Error("expected HasActiveGame to be true after StartGame")
	}
}

func TestManager_StartGame_AlreadyActive(t *testing.T) {
	m := testManager(t)
	if _, err := m.StartGame("chan-1", LanguageVI); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	_, err := m.StartGame("chan-1", LanguageVI)
	if err != ErrGameAlreadyActive {
		t.Errorf("err = %v, want ErrGameAlreadyActive", err)
	}
}

func TestManager_StopGame(t *testing.T) {
	m := testManager(t)
	if _, err := m.StartGame("chan-1", LanguageVI); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	summary, err := m.StopGame("chan-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if summary.ChainLength != 1 {
		t.Errorf("ChainLength = %d, want 1", summary.ChainLength)
	}
	if m.HasActiveGame("chan-1") {
		t.Error("expected HasActiveGame to be false after StopGame")
	}
}

func TestManager_StopGame_NoActiveGame(t *testing.T) {
	m := testManager(t)

	_, err := m.StopGame("chan-1")
	if err != ErrNoActiveGame {
		t.Errorf("err = %v, want ErrNoActiveGame", err)
	}
}

func TestManager_Submit_NoActiveGame(t *testing.T) {
	m := testManager(t)

	_, err := m.Submit("chan-1", "user-a", "mèo béo")
	if err != ErrNoActiveGame {
		t.Errorf("err = %v, want ErrNoActiveGame", err)
	}
}

func TestManager_Submit_RoutesToCorrectDictionary(t *testing.T) {
	m := testManager(t)
	if _, err := m.StartGame("chan-1", LanguageEN); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	result, err := m.Submit("chan-1", "user-a", "elephant")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.Accepted {
		t.Errorf("expected accepted, got rejected: %s", result.Reason)
	}
}

func TestManager_ChannelsAreIndependent(t *testing.T) {
	m := testManager(t)
	if _, err := m.StartGame("chan-1", LanguageVI); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if m.HasActiveGame("chan-2") {
		t.Error("expected chan-2 to have no active game")
	}
	if _, err := m.StartGame("chan-2", LanguageEN); err != nil {
		t.Fatalf("unexpected error starting game in chan-2: %v", err)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/wordchain/... -run TestManager -v`
Expected: FAIL — `Manager`, `NewManager`, `ErrGameAlreadyActive`, `ErrNoActiveGame` are undefined.

- [ ] **Step 3: Write the implementation**

```go
// internal/wordchain/manager.go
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
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/wordchain/... -v`
Expected: `PASS` for every test in the package (Task 4's engine tests plus this task's manager tests).

- [ ] **Step 5: Commit**

```bash
git add internal/wordchain/manager.go internal/wordchain/manager_test.go
git commit -m "feat: add per-channel game manager

Co-Authored-By: Claude Sonnet 5 <noreply@anthropic.com>"
```

---

### Task 6: Discord client, slash commands, and main wiring

**Files:**
- Create: `internal/discord/client.go`
- Create: `internal/discord/commands.go`
- Create: `cmd/bot/main.go`

**Interfaces:**
- Consumes: `wordchain.Manager` with `StartGame`, `StopGame`, `Language`, `LanguageVI`, `LanguageEN`, `ErrGameAlreadyActive` (Tasks 4–5); `dictionary.Load`, `(*Dictionary) Size()` (Task 3); `config.LoadFromEnv` (Task 1).
- Produces: `discord.Client`, `discord.NewClient(token, guildID string, manager *wordchain.Manager) (*Client, error)`, `(*Client) Open() error`, `(*Client) Close() error`. `cmd/bot/main.go` is the binary entrypoint — nothing downstream consumes it.

This task has no unit tests of its own (discordgo sessions aren't practically unit-testable without a live gateway); it's verified by a successful build and by the manual smoke test in Task 8.

- [ ] **Step 1: Add the `discordgo` and `zerolog` dependencies**

Run:
```bash
go get github.com/bwmarrin/discordgo@v0.29.0
go get github.com/rs/zerolog@latest
```
Expected: `go.mod` gains both requirements.

- [ ] **Step 2: Write `internal/discord/commands.go`**

```go
// internal/discord/commands.go
package discord

import (
	"fmt"

	"github.com/bwmarrin/discordgo"

	"github.com/phuc16/wordchain-bot/internal/wordchain"
)

var wordchainCommand = &discordgo.ApplicationCommand{
	Name:        "wordchain",
	Description: "Trò chơi nối từ",
	Options: []*discordgo.ApplicationCommandOption{
		{
			Type:        discordgo.ApplicationCommandOptionSubCommand,
			Name:        "start",
			Description: "Bắt đầu ván nối từ mới trong kênh này",
			Options: []*discordgo.ApplicationCommandOption{
				{
					Type:        discordgo.ApplicationCommandOptionString,
					Name:        "language",
					Description: "Ngôn ngữ: vi hoặc en",
					Required:    true,
					Choices: []*discordgo.ApplicationCommandOptionChoice{
						{Name: "Tiếng Việt", Value: string(wordchain.LanguageVI)},
						{Name: "English", Value: string(wordchain.LanguageEN)},
					},
				},
			},
		},
		{
			Type:        discordgo.ApplicationCommandOptionSubCommand,
			Name:        "stop",
			Description: "Kết thúc ván nối từ trong kênh này",
		},
	},
}

func (c *Client) onInteractionCreate(s *discordgo.Session, i *discordgo.InteractionCreate) {
	if i.Type != discordgo.InteractionApplicationCommand {
		return
	}
	data := i.ApplicationCommandData()
	if data.Name != "wordchain" || len(data.Options) == 0 {
		return
	}

	switch data.Options[0].Name {
	case "start":
		c.handleStart(s, i, data.Options[0])
	case "stop":
		c.handleStop(s, i)
	}
}

func (c *Client) handleStart(s *discordgo.Session, i *discordgo.InteractionCreate, sub *discordgo.ApplicationCommandInteractionDataOption) {
	lang := wordchain.Language(sub.Options[0].StringValue())

	game, err := c.manager.StartGame(i.ChannelID, lang)
	if err != nil {
		respond(s, i, "❌ "+startErrorMessage(err))
		return
	}

	respond(s, i, fmt.Sprintf("🎮 Ván nối từ (%s) bắt đầu! Từ đầu tiên: **%s**", langLabel(lang), game.Chain[0]))
}

func (c *Client) handleStop(s *discordgo.Session, i *discordgo.InteractionCreate) {
	summary, err := c.manager.StopGame(i.ChannelID)
	if err != nil {
		respond(s, i, "❌ Không có ván nào đang diễn ra trong kênh này.")
		return
	}

	respond(s, i, fmt.Sprintf(
		"🏁 Ván nối từ kết thúc!\nSố từ đã nối: **%d**\nSố người chơi: **%d**",
		summary.ChainLength, len(summary.Contributions),
	))
}

func respond(s *discordgo.Session, i *discordgo.InteractionCreate, content string) {
	_ = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{Content: content},
	})
}

func startErrorMessage(err error) string {
	if err == wordchain.ErrGameAlreadyActive {
		return "Đã có ván nối từ đang diễn ra trong kênh này."
	}
	return err.Error()
}

func langLabel(lang wordchain.Language) string {
	if lang == wordchain.LanguageEN {
		return "English"
	}
	return "Tiếng Việt"
}
```

- [ ] **Step 3: Write `internal/discord/client.go`**

```go
// internal/discord/client.go
package discord

import (
	"fmt"

	"github.com/bwmarrin/discordgo"

	"github.com/phuc16/wordchain-bot/internal/wordchain"
)

// Client wraps a discordgo session and wires it to a wordchain.Manager.
type Client struct {
	session *discordgo.Session
	guildID string
	manager *wordchain.Manager
	command *discordgo.ApplicationCommand
}

// NewClient creates a Client and registers its event handlers. It does not
// open the connection or register slash commands yet — call Open for that.
func NewClient(token, guildID string, manager *wordchain.Manager) (*Client, error) {
	session, err := discordgo.New("Bot " + token)
	if err != nil {
		return nil, fmt.Errorf("create discordgo session: %w", err)
	}
	session.Identify.Intents = discordgo.IntentsGuildMessages | discordgo.IntentMessageContent

	c := &Client{session: session, guildID: guildID, manager: manager}
	session.AddHandler(c.onInteractionCreate)
	session.AddHandler(c.onMessageCreate)

	return c, nil
}

// Open connects to Discord and registers the /wordchain command. If guildID
// is empty, the command is registered globally (propagation can take up to
// an hour); otherwise it's registered to that guild instantly.
func (c *Client) Open() error {
	if err := c.session.Open(); err != nil {
		return fmt.Errorf("open discord session: %w", err)
	}

	cmd, err := c.session.ApplicationCommandCreate(c.session.State.User.ID, c.guildID, wordchainCommand)
	if err != nil {
		return fmt.Errorf("register wordchain command: %w", err)
	}
	c.command = cmd

	return nil
}

// Close deregisters the /wordchain command and closes the session.
func (c *Client) Close() error {
	if c.command != nil {
		_ = c.session.ApplicationCommandDelete(c.session.State.User.ID, c.guildID, c.command.ID)
	}
	return c.session.Close()
}
```

- [ ] **Step 4: Write `cmd/bot/main.go`**

```go
// cmd/bot/main.go
package main

import (
	"math/rand"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"

	"github.com/phuc16/wordchain-bot/internal/config"
	"github.com/phuc16/wordchain-bot/internal/dictionary"
	"github.com/phuc16/wordchain-bot/internal/discord"
	"github.com/phuc16/wordchain-bot/internal/wordchain"
)

func main() {
	cfg, err := config.LoadFromEnv()
	if err != nil {
		log.Fatal().Err(err).Msg("failed to load config")
	}

	if level, err := zerolog.ParseLevel(cfg.LogLevel); err == nil {
		zerolog.SetGlobalLevel(level)
	} else {
		zerolog.SetGlobalLevel(zerolog.InfoLevel)
	}

	viDict, err := dictionary.Load(cfg.VIWordlistPath)
	if err != nil {
		log.Fatal().Err(err).Str("path", cfg.VIWordlistPath).Msg("failed to load vi wordlist")
	}
	enDict, err := dictionary.Load(cfg.ENWordlistPath)
	if err != nil {
		log.Fatal().Err(err).Str("path", cfg.ENWordlistPath).Msg("failed to load en wordlist")
	}
	log.Info().Int("vi_words", viDict.Size()).Int("en_words", enDict.Size()).Msg("dictionaries loaded")

	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	manager := wordchain.NewManager(viDict, enDict, rng)

	client, err := discord.NewClient(cfg.DiscordToken, cfg.DiscordGuildID, manager)
	if err != nil {
		log.Fatal().Err(err).Msg("failed to create discord client")
	}

	if err := client.Open(); err != nil {
		log.Fatal().Err(err).Msg("failed to open discord session")
	}
	defer client.Close()

	log.Info().Msg("wordchain-bot is running")

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop

	log.Info().Msg("shutting down")
}
```

- [ ] **Step 5: Verify it builds**

Run: `go build ./...`
Expected: builds with no errors.

- [ ] **Step 6: Commit**

```bash
git add go.mod go.sum internal/discord cmd/bot
git commit -m "feat: wire discord client, slash commands, and main entrypoint

Co-Authored-By: Claude Sonnet 5 <noreply@anthropic.com>"
```

---

### Task 7: Message-based word submission handler

**Files:**
- Create: `internal/discord/messages.go`

**Interfaces:**
- Consumes: `(*wordchain.Manager) HasActiveGame`, `(*wordchain.Manager) Submit`, `wordchain.ErrNoActiveGame`, `wordchain.SubmitResult` (Tasks 4–5); `(*Client)` fields from Task 6 (`session`/`manager` via the `Client` receiver already wired in `client.go`).
- Produces: nothing consumed by later tasks — this is the last piece of the message pipeline.

This task also has no automated tests (discordgo `MessageCreate` events aren't practically fabricatable without a live gateway); verified via Task 8's manual smoke test.

- [ ] **Step 1: Write `internal/discord/messages.go`**

```go
// internal/discord/messages.go
package discord

import (
	"strings"

	"github.com/bwmarrin/discordgo"
	"github.com/rs/zerolog/log"

	"github.com/phuc16/wordchain-bot/internal/wordchain"
)

func (c *Client) onMessageCreate(s *discordgo.Session, m *discordgo.MessageCreate) {
	if m.Author.Bot {
		return
	}
	if strings.TrimSpace(m.Content) == "" {
		return
	}
	if !c.manager.HasActiveGame(m.ChannelID) {
		return
	}

	result, err := c.manager.Submit(m.ChannelID, m.Author.ID, m.Content)
	if err != nil {
		if err != wordchain.ErrNoActiveGame {
			log.Error().Err(err).Str("channel_id", m.ChannelID).Msg("submit failed")
		}
		return
	}

	emoji := "✅"
	if !result.Accepted {
		emoji = "❌"
	}
	if err := s.MessageReactionAdd(m.ChannelID, m.ID, emoji); err != nil {
		log.Error().Err(err).Str("channel_id", m.ChannelID).Msg("failed to add reaction")
	}

	if !result.Accepted {
		if _, err := s.ChannelMessageSendReply(m.ChannelID, result.Reason, m.Reference()); err != nil {
			log.Error().Err(err).Str("channel_id", m.ChannelID).Msg("failed to send reply")
		}
	}
}
```

- [ ] **Step 2: Verify it builds**

Run: `go build ./...`
Expected: builds with no errors. `onMessageCreate` is already registered as a handler in `internal/discord/client.go` (Task 6, Step 3), so no wiring changes are needed here.

- [ ] **Step 3: Run the full test suite**

Run: `go test ./...`
Expected: `ok` for every package (`internal/config`, `internal/textnorm`, `internal/dictionary`, `internal/wordchain`; `internal/discord` and `cmd/bot` have no test files, which is expected and not a failure).

- [ ] **Step 4: Commit**

```bash
git add internal/discord/messages.go
git commit -m "feat: handle plain-message word submissions in active games

Co-Authored-By: Claude Sonnet 5 <noreply@anthropic.com>"
```

---

### Task 8: Docker build verification, README finish, manual smoke test

**Files:**
- Modify: `README.md`

**Interfaces:**
- Consumes: everything from Tasks 1–7 (this is an end-to-end verification task, not new library code).
- Produces: nothing — terminal task.

- [ ] **Step 1: Verify the full test suite passes one more time**

Run: `go test ./...`
Expected: `ok` for all packages with test files, as in Task 7.

- [ ] **Step 2: Verify the Docker image builds**

Run:
```bash
docker build -t wordchain-bot .
```
Expected: image builds successfully, final stage is `gcr.io/distroless/static-debian12` with `/wordchain-bot` and `/data` present.

- [ ] **Step 3: Expand `README.md` with full setup + command docs**

```markdown
# Word Chain Discord Bot

Bot Discord chơi trò nối từ (tiếng Việt và tiếng Anh).

## Tính năng

- `/wordchain start language:<vi|en>` — Bắt đầu ván nối từ mới trong kênh này.
- `/wordchain stop` — Kết thúc ván, hiển thị tóm tắt (số từ đã nối, số người chơi).
- Chơi tự do: khi ván đang diễn ra, chỉ cần nhắn tin bình thường trong kênh —
  bot sẽ thả ✅/❌ và giải thích lý do nếu từ không hợp lệ.

## Luật chơi

- **Tiếng Việt**: mỗi từ gồm đúng 2 âm tiết; âm tiết đầu của từ mới phải
  trùng với âm tiết cuối của từ trước đó (vd: `con mèo` → `mèo béo`).
- **English**: chữ cái đầu của từ mới phải trùng với chữ cái cuối của từ
  trước đó (e.g. `apple` → `elephant`).
- Từ đã dùng trong ván không được dùng lại.
- Người chơi không được nối 2 lần liên tiếp — phải có người khác nối giữa
  chừng.
- Từ phải có trong từ điển đã nạp (`data/words_vi.txt` / `data/words_en.txt`).

## Setup

### Yêu cầu

- Go 1.24+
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
```

- [ ] **Step 4: Commit the README update**

```bash
git add README.md
git commit -m "docs: finish wordchain-bot README with setup and rules

Co-Authored-By: Claude Sonnet 5 <noreply@anthropic.com>"
```

- [ ] **Step 5: Manual smoke test (requires a real Discord bot token + test server)**

Not automatable — perform this by hand before considering the feature done:

1. Create/reuse a Discord application, enable **Message Content Intent**,
   invite the bot to a test server with `bot` + `applications.commands`
   scopes and `Send Messages`, `Read Message History`, `Add Reactions`
   permissions.
2. Set `DISCORD_TOKEN` and `DISCORD_GUILD_ID` in `.env`, run `go run ./cmd/bot`.
3. In the test server: `/wordchain start language:vi` → confirm a seed word
   posts. Type a valid continuation → confirm ✅ reaction. Type an
   already-used word → confirm ❌ + Vietnamese explanation. Type a word with
   the wrong starting syllable → confirm ❌ + explanation naming the
   expected syllable. Submit twice in a row as the same user → confirm the
   second is rejected. `/wordchain stop` → confirm summary shows correct
   chain length and player count.
4. Repeat steps 2–3 with `/wordchain start language:en` using English words.
5. `/wordchain start` again while a game is active → confirm rejection
   message about an already-active game.

---

## Self-Review Notes

- **Spec coverage:** `/wordchain start|stop` (Task 6), free-for-all message
  submission (Task 7), VI 2-syllable + EN letter chaining (Task 4), no-repeat
  + no-same-player-twice (Task 4), dictionary validation (Tasks 3–4),
  in-memory-only state (Tasks 4–5, no DB anywhere), chain-length + per-player
  summary on stop (Tasks 4, 6), bundled static wordlists (Task 3), Vietnamese
  bot-voice reply text (Tasks 4, 6), Docker/Makefile matching sibling bots
  (Task 1), manual smoke test covering every rejection reason (Task 8). No
  spec requirement was left without a task.
- **Placeholder scan:** no TBD/TODO markers; every step has complete,
  runnable code or exact shell commands.
- **Type consistency:** `SubmitResult`, `Summary`, `Game`, `Manager`, and
  `Dictionary` signatures are identical everywhere they're declared (Tasks
  4–5) and consumed (Tasks 6–7).
