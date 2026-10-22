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
	"github.com/phuc16/wordchain-bot/internal/duel"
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
	manager := wordchain.NewManager(viDict, enDict, rng, cfg.MaxFailedAttempts)

	duelRng := rand.New(rand.NewSource(time.Now().UnixNano()))
	duelManager := duel.NewManager(viDict, enDict, duelRng, 60*time.Second, 30*time.Second, 10*time.Second)

	client, err := discord.NewClient(cfg.DiscordToken, cfg.DiscordGuildID, cfg.AllowedBotIDs, manager, duelManager)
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
