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
	t.Setenv("IDLE_TIMEOUT_MINUTES", "")
	t.Setenv("VI_HARD_RESET_MINUTES", "")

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
	if cfg.IdleTimeoutMinutes != 5 {
		t.Errorf("IdleTimeoutMinutes = %d, want 5", cfg.IdleTimeoutMinutes)
	}
	if cfg.VIHardResetMinutes != 60 {
		t.Errorf("VIHardResetMinutes = %d, want 60", cfg.VIHardResetMinutes)
	}
}

func TestLoadFromEnv_IdleTimeoutInvalid_FallsBackToDefault(t *testing.T) {
	t.Setenv("DISCORD_TOKEN", "test-token")
	t.Setenv("IDLE_TIMEOUT_MINUTES", "not-a-number")

	cfg, err := LoadFromEnv()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.IdleTimeoutMinutes != 5 {
		t.Errorf("IdleTimeoutMinutes = %d, want 5 (fallback on invalid value)", cfg.IdleTimeoutMinutes)
	}
}

func TestLoadFromEnv_Overrides(t *testing.T) {
	t.Setenv("DISCORD_TOKEN", "test-token")
	t.Setenv("DISCORD_GUILD_ID", "guild-123")
	t.Setenv("LOG_LEVEL", "debug")
	t.Setenv("VI_WORDLIST_PATH", "/custom/vi.txt")
	t.Setenv("EN_WORDLIST_PATH", "/custom/en.txt")
	t.Setenv("IDLE_TIMEOUT_MINUTES", "10")
	t.Setenv("VI_HARD_RESET_MINUTES", "120")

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
	if cfg.IdleTimeoutMinutes != 10 {
		t.Errorf("IdleTimeoutMinutes = %d, want 10", cfg.IdleTimeoutMinutes)
	}
	if cfg.VIHardResetMinutes != 120 {
		t.Errorf("VIHardResetMinutes = %d, want 120", cfg.VIHardResetMinutes)
	}
}
