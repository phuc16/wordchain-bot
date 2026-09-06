package discord

import (
	"fmt"

	"github.com/rs/zerolog/log"

	"github.com/phuc16/wordchain-bot/internal/wordchain"
)

// notifyAutoReset posts a channel message explaining an automatic reset
// (see wordchain.Manager.Submit — both AutoResetStuck and
// AutoResetTooManyFailures are detected synchronously there, so this is
// always called directly from the triggering onMessageCreate handler, no
// background polling involved) and announcing the new game's seed word.
func (c *Client) notifyAutoReset(reset wordchain.AutoReset) {
	var notice string
	switch reset.Reason {
	case wordchain.AutoResetTooManyFailures:
		notice = "⛔ Đã thử quá nhiều lần mà không ai nối được, ván nối từ đã được reset tự động!"
	default: // wordchain.AutoResetStuck
		notice = "⛔ Không còn từ nào để nối tiếp, ván nối từ đã được reset tự động!"
	}

	content := fmt.Sprintf(
		"%s\n%s\n\n🎮 Ván mới (%s) bắt đầu! Từ đầu tiên: **%s**",
		notice, formatSummary(reset.EndedSummary), langLabel(reset.NewGame.Language), reset.NewGame.Chain[0],
	)
	if _, err := c.session.ChannelMessageSend(reset.ChannelID, content); err != nil {
		log.Error().Err(err).Str("channel_id", reset.ChannelID).Msg("failed to send auto-reset notification")
	}
}
