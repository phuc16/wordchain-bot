package discord

import (
	"fmt"
	"time"

	"github.com/rs/zerolog/log"

	"github.com/phuc16/wordchain-bot/internal/wordchain"
)

// idleCheckInterval is how often the idle checker scans for expired games.
// Independent of idleAfter/viHardResetAfter — this just bounds how late an
// auto-reset can fire (up to idleCheckInterval after a threshold is
// actually crossed).
const idleCheckInterval = 30 * time.Second

// runIdleChecker periodically scans for idle games and auto-resets them
// (see wordchain.Manager.CheckIdleGames for the two reset conditions),
// posting a notification in each affected channel. Runs until stop is
// closed. No-op if both thresholds are disabled (<= 0).
func (c *Client) runIdleChecker(idleAfter, viHardResetAfter time.Duration, stop <-chan struct{}) {
	if idleAfter <= 0 && viHardResetAfter <= 0 {
		return
	}

	ticker := time.NewTicker(idleCheckInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			c.checkIdleGames(idleAfter, viHardResetAfter)
		case <-stop:
			return
		}
	}
}

func (c *Client) checkIdleGames(idleAfter, viHardResetAfter time.Duration) {
	resets := c.manager.CheckIdleGames(idleAfter, viHardResetAfter)
	for _, reset := range resets {
		var notice string
		switch reset.Reason {
		case wordchain.IdleResetHardTimeout:
			notice = fmt.Sprintf("⏰ Đã quá %s mà chưa có từ đúng nào, ván nối từ đã được reset tự động!", formatDuration(viHardResetAfter))
		default: // wordchain.IdleResetStuck
			notice = fmt.Sprintf("⏰ Không có ai nối từ đúng trong %s và không còn từ nào để nối tiếp, ván nối từ đã được reset tự động!", formatDuration(idleAfter))
		}

		content := fmt.Sprintf(
			"%s\n%s\n\n🎮 Ván mới (%s) bắt đầu! Từ đầu tiên: **%s**",
			notice, formatSummary(reset.EndedSummary), langLabel(reset.NewGame.Language), reset.NewGame.Chain[0],
		)
		if _, err := c.session.ChannelMessageSend(reset.ChannelID, content); err != nil {
			log.Error().Err(err).Str("channel_id", reset.ChannelID).Msg("failed to send idle-reset notification")
		}
	}
}

// formatDuration renders a duration as whole hours when it divides evenly
// into 60+ minutes (e.g. "1 giờ", "2 giờ"), otherwise as minutes (e.g.
// "5 phút").
func formatDuration(d time.Duration) string {
	minutes := int(d.Minutes())
	if minutes >= 60 && minutes%60 == 0 {
		return fmt.Sprintf("%d giờ", minutes/60)
	}
	return fmt.Sprintf("%d phút", minutes)
}
