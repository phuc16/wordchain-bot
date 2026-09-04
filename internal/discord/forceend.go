package discord

import (
	"fmt"
	"time"

	"github.com/rs/zerolog/log"

	"github.com/phuc16/wordchain-bot/internal/wordchain"
)

// forceEndCheckInterval is how often the background checker scans for
// Vietnamese games past the force-end threshold. Independent of
// viForceEndAfter — this just bounds how late a force-end reset can fire
// after the threshold is actually crossed. Dead-end resets (AutoResetStuck)
// don't need this poll at all — they're detected immediately in Submit.
const forceEndCheckInterval = 30 * time.Second

// runForceEndChecker periodically scans for Vietnamese games idle past
// viForceEndAfter and force-resets them regardless of chainability (see
// wordchain.Manager.CheckForceEndGames), posting a notification in each
// affected channel. Runs until stop is closed. No-op if viForceEndAfter <= 0.
func (c *Client) runForceEndChecker(viForceEndAfter time.Duration, stop <-chan struct{}) {
	if viForceEndAfter <= 0 {
		return
	}

	ticker := time.NewTicker(forceEndCheckInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			for _, reset := range c.manager.CheckForceEndGames(viForceEndAfter) {
				c.notifyAutoReset(reset, viForceEndAfter)
			}
		case <-stop:
			return
		}
	}
}

// notifyAutoReset posts a channel message explaining an automatic reset
// (either an immediate dead-end reset from Submit, or a periodic
// force-end reset from runForceEndChecker) and announcing the new game's
// seed word. viForceEndAfter is only used to phrase the AutoResetForceEnd
// message and may be zero for AutoResetStuck.
func (c *Client) notifyAutoReset(reset wordchain.AutoReset, viForceEndAfter time.Duration) {
	var notice string
	switch reset.Reason {
	case wordchain.AutoResetForceEnd:
		notice = fmt.Sprintf("⏰ Đã quá %s mà chưa có từ đúng nào, ván nối từ đã được reset tự động!", formatDuration(viForceEndAfter))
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
