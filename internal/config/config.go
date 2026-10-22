package config

import (
	"fmt"
	"os"
	"strconv"
)

// Config holds all runtime configuration for the bot, loaded from
// environment variables.
type Config struct {
	DiscordToken      string
	DiscordGuildID    string
	LogLevel          string
	VIWordlistPath    string
	ENWordlistPath    string
	MaxFailedAttempts int // 0 disables; consecutive rejections since the last accepted word before auto-reset
	AllowedBotIDs     []string
}

// LoadFromEnv reads configuration from environment variables. DISCORD_TOKEN
// is required; all other fields fall back to sensible defaults.
func LoadFromEnv() (Config, error) {
	token := os.Getenv("DISCORD_TOKEN")
	if token == "" {
		return Config{}, fmt.Errorf("DISCORD_TOKEN is required")
	}

	allowedBots, err := ParseIDList(os.Getenv("ALLOWED_BOT_IDS"))
	if err != nil {
		return Config{}, fmt.Errorf("ALLOWED_BOT_IDS: %w", err)
	}

	return Config{
		DiscordToken:      token,
		DiscordGuildID:    os.Getenv("DISCORD_GUILD_ID"),
		LogLevel:          envOrDefault("LOG_LEVEL", "info"),
		VIWordlistPath:    envOrDefault("VI_WORDLIST_PATH", "data/words_vi.txt"),
		ENWordlistPath:    envOrDefault("EN_WORDLIST_PATH", "data/words_en.txt"),
		MaxFailedAttempts: envIntOrDefault("MAX_FAILED_ATTEMPTS", 10),
		AllowedBotIDs:     allowedBots,
	}, nil
}

func envOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envIntOrDefault(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}
