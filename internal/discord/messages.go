package discord

import (
	"errors"
	"strings"

	"github.com/bwmarrin/discordgo"
	"github.com/rs/zerolog/log"

	"github.com/phuc16/wordchain-bot/internal/wordchain"
)

func (c *Client) onMessageCreate(s *discordgo.Session, m *discordgo.MessageCreate) {
	if c.authors.ignore(m.Author, selfID(s)) {
		return
	}
	if strings.TrimSpace(m.Content) == "" {
		return
	}
	if !c.manager.HasActiveGame(m.ChannelID) {
		return
	}

	result, autoReset, err := c.manager.Submit(m.ChannelID, m.Author.ID, m.Content)
	if err != nil {
		if !errors.Is(err, wordchain.ErrNoActiveGame) {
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

	// AutoResetTooManyFailures always accompanies a rejected result, so
	// this check must not be skipped on rejection — only AutoResetStuck
	// accompanies an accepted one.
	if autoReset != nil {
		c.notifyAutoReset(*autoReset)
	}
}
