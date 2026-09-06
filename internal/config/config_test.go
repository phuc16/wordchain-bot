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
	t.Setenv("MAX_FAILED_ATTEMPTS", "")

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
	if cfg.MaxFailedAttempts != 10 {
		t.Errorf("MaxFailedAttempts = %d, want 10", cfg.MaxFailedAttempts)
	}
}

func TestLoadFromEnv_MaxFailedAttemptsInvalid_FallsBackToDefault(t *testing.T) {
	t.Setenv("DISCORD_TOKEN", "test-token")
	t.Setenv("MAX_FAILED_ATTEMPTS", "not-a-number")

	cfg, err := LoadFromEnv()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.MaxFailedAttempts != 10 {
		t.Errorf("MaxFailedAttempts = %d, want 10 (fallback on invalid value)", cfg.MaxFailedAttempts)
	}
}

func TestLoadFromEnv_Overrides(t *testing.T) {
	t.Setenv("DISCORD_TOKEN", "test-token")
	t.Setenv("DISCORD_GUILD_ID", "guild-123")
	t.Setenv("LOG_LEVEL", "debug")
	t.Setenv("VI_WORDLIST_PATH", "/custom/vi.txt")
	t.Setenv("EN_WORDLIST_PATH", "/custom/en.txt")
	t.Setenv("MAX_FAILED_ATTEMPTS", "5")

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
	if cfg.MaxFailedAttempts != 5 {
		t.Errorf("MaxFailedAttempts = %d, want 5", cfg.MaxFailedAttempts)
	}
}
