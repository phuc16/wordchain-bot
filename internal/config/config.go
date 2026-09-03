package config

import (
	"fmt"
	"os"
	"strconv"
)

// Config holds all runtime configuration for the bot, loaded from
// environment variables.
type Config struct {
	DiscordToken       string
	DiscordGuildID     string
	LogLevel           string
	VIWordlistPath     string
	ENWordlistPath     string
	IdleTimeoutMinutes int // 0 disables auto-reset
	VIHardResetMinutes int // 0 disables; Vietnamese-only fallback, ignores CanChain
}

// LoadFromEnv reads configuration from environment variables. DISCORD_TOKEN
// is required; all other fields fall back to sensible defaults.
func LoadFromEnv() (Config, error) {
	token := os.Getenv("DISCORD_TOKEN")
	if token == "" {
		return Config{}, fmt.Errorf("DISCORD_TOKEN is required")
	}

	return Config{
		DiscordToken:       token,
		DiscordGuildID:     os.Getenv("DISCORD_GUILD_ID"),
		LogLevel:           envOrDefault("LOG_LEVEL", "info"),
		VIWordlistPath:     envOrDefault("VI_WORDLIST_PATH", "data/words_vi.txt"),
		ENWordlistPath:     envOrDefault("EN_WORDLIST_PATH", "data/words_en.txt"),
		IdleTimeoutMinutes: envIntOrDefault("IDLE_TIMEOUT_MINUTES", 5),
		VIHardResetMinutes: envIntOrDefault("VI_HARD_RESET_MINUTES", 60),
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
