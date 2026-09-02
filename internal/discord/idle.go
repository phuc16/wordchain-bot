package discord

import (
	"fmt"
	"time"

	"github.com/rs/zerolog/log"
)

// idleCheckInterval is how often the idle checker scans for expired games.
// Independent of idleAfter — this just bounds how late an auto-reset can
// fire (up to idleCheckInterval after the threshold is actually crossed).
const idleCheckInterval = 30 * time.Second

// runIdleChecker periodically scans for games with no accepted submission
// for idleAfter and auto-resets them, posting a notification in each
// affected channel. Runs until stop is closed. No-op if idleAfter <= 0.
func (c *Client) runIdleChecker(idleAfter time.Duration, stop <-chan struct{}) {
	if idleAfter <= 0 {
		return
	}

	ticker := time.NewTicker(idleCheckInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			c.checkIdleGames(idleAfter)
		case <-stop:
			return
		}
	}
}

func (c *Client) checkIdleGames(idleAfter time.Duration) {
	resets := c.manager.CheckIdleGames(idleAfter)
	for _, reset := range resets {
		content := fmt.Sprintf(
			"⏰ Không có ai nối từ đúng trong %s, ván nối từ đã được reset tự động!\n%s\n\n🎮 Ván mới (%s) bắt đầu! Từ đầu tiên: **%s**",
			formatMinutes(idleAfter), formatSummary(reset.EndedSummary), langLabel(reset.NewGame.Language), reset.NewGame.Chain[0],
		)
		if _, err := c.session.ChannelMessageSend(reset.ChannelID, content); err != nil {
			log.Error().Err(err).Str("channel_id", reset.ChannelID).Msg("failed to send idle-reset notification")
		}
	}
}

func formatMinutes(d time.Duration) string {
	return fmt.Sprintf("%d phút", int(d.Minutes()))
}
