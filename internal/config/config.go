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
