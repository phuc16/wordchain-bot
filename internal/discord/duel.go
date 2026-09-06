// internal/discord/duel.go
package discord

import (
	"errors"
	"fmt"
	"strings"
	"unicode"

	"github.com/bwmarrin/discordgo"
	"github.com/rs/zerolog/log"

	"github.com/phuc16/wordchain-bot/internal/duel"
	"github.com/phuc16/wordchain-bot/internal/wordchain"
)

const (
	duelAcceptPrefix  = "duel_accept:"
	duelDeclinePrefix = "duel_decline:"
	// threadArchiveMinutes is the longest available auto-archive window
	// (7 days) — chosen so the thread stays active through typical
	// follow-up chatting; the bot never explicitly archives, locks, or
	// deletes it itself either way.
	threadArchiveMinutes = 10080
)

// interactionUserID returns the ID of whoever triggered i, whether invoked
// in a guild (Member set) or a DM (User set) — this bot only operates in
// guilds in practice, but checking both is cheap and avoids a nil panic.
func interactionUserID(i *discordgo.Interaction) string {
	if i.Member != nil && i.Member.User != nil {
		return i.Member.User.ID
	}
	if i.User != nil {
		return i.User.ID
	}
	return ""
}

func (c *Client) handleDuelChallenge(s *discordgo.Session, i *discordgo.InteractionCreate, sub *discordgo.ApplicationCommandInteractionDataOption) {
	if len(sub.Options) < 2 {
		respond(s, i, "❌ Thiếu tham số.")
		return
	}

	opponent := sub.Options[0].UserValue(s)
	lang := wordchain.Language(sub.Options[1].StringValue())
	challengerID := interactionUserID(i.Interaction)

	if opponent.Bot {
		respond(s, i, "❌ Không thể thách đấu bot.")
		return
	}
	if opponent.ID == challengerID {
		respond(s, i, "❌ Không thể tự thách đấu chính mình.")
		return
	}

	ch, err := c.duelManager.IssueChallenge(i.ChannelID, challengerID, opponent.ID, lang)
	if err != nil {
		respond(s, i, "❌ "+challengeErrorMessage(err))
		return
	}

	content := fmt.Sprintf(
		"⚔️ <@%s> đã thách đấu <@%s> (ngôn ngữ: %s)! <@%s> có 60 giây để chấp nhận.",
		challengerID, opponent.ID, langLabel(lang), opponent.ID,
	)
	if err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Content: content,
			Components: []discordgo.MessageComponent{
				discordgo.ActionsRow{
					Components: []discordgo.MessageComponent{
						discordgo.Button{Label: "Chấp nhận", Style: discordgo.SuccessButton, CustomID: duelAcceptPrefix + ch.ID},
						discordgo.Button{Label: "Từ chối", Style: discordgo.DangerButton, CustomID: duelDeclinePrefix + ch.ID},
					},
				},
			},
		},
	}); err != nil {
		log.Error().Err(err).Str("channel_id", i.ChannelID).Msg("failed to send duel challenge message")
	}
}

func challengeErrorMessage(err error) string {
	switch {
	case errors.Is(err, duel.ErrSelfChallenge):
		return "Không thể tự thách đấu chính mình."
	case errors.Is(err, duel.ErrAlreadyBusy):
		return "Một trong hai người đang có thách đấu hoặc trận đấu khác chưa kết thúc."
	default:
		return "Đã có lỗi xảy ra, vui lòng thử lại."
	}
}

func (c *Client) onDuelButtonClick(s *discordgo.Session, i *discordgo.InteractionCreate) {
	if i.Type != discordgo.InteractionMessageComponent {
		return
	}
	data := i.MessageComponentData()

	switch {
	case strings.HasPrefix(data.CustomID, duelAcceptPrefix) && len(data.CustomID) > len(duelAcceptPrefix):
		c.handleDuelAccept(s, i, strings.TrimPrefix(data.CustomID, duelAcceptPrefix))
	case strings.HasPrefix(data.CustomID, duelDeclinePrefix) && len(data.CustomID) > len(duelDeclinePrefix):
		c.handleDuelDecline(s, i, strings.TrimPrefix(data.CustomID, duelDeclinePrefix))
	}
}

func (c *Client) handleDuelAccept(s *discordgo.Session, i *discordgo.InteractionCreate, challengeID string) {
	clickerID := interactionUserID(i.Interaction)

	ch, ok := c.duelManager.Peek(challengeID)
	if !ok {
		respondEphemeral(s, i, "❌ Thách đấu này đã hết hạn hoặc đã được xử lý.")
		return
	}
	if ch.OpponentID != clickerID {
		respondEphemeral(s, i, "❌ Lời thách đấu này không dành cho bạn.")
		return
	}

	thread, err := s.MessageThreadStart(i.ChannelID, i.Message.ID, "Đấu nối từ", threadArchiveMinutes)
	if err != nil {
		log.Error().Err(err).Str("channel_id", i.ChannelID).Msg("failed to create duel thread")
		_ = c.duelManager.Decline(challengeID)
		respondEphemeral(s, i, "❌ Không thể tạo thread cho trận đấu.")
		return
	}

	d, err := c.duelManager.Accept(challengeID, thread.ID)
	if err != nil {
		respondEphemeral(s, i, "❌ Thách đấu này đã hết hạn hoặc đã được xử lý.")
		return
	}

	if err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseUpdateMessage,
		Data: &discordgo.InteractionResponseData{
			Content:    fmt.Sprintf("✅ Đã chấp nhận! Trận đấu diễn ra tại <#%s>.", thread.ID),
			Components: []discordgo.MessageComponent{},
		},
	}); err != nil {
		log.Error().Err(err).Str("channel_id", i.ChannelID).Msg("failed to update duel challenge message")
	}

	if _, err := s.ChannelMessageSend(thread.ID, fmt.Sprintf(
		"⚔️ Trận đấu bắt đầu! Từ đầu tiên: **%s**\nLượt của <@%s>.",
		d.Chain[0], d.CurrentTurn,
	)); err != nil {
		log.Error().Err(err).Str("channel_id", thread.ID).Msg("failed to post duel start message")
	}
}

func (c *Client) handleDuelDecline(s *discordgo.Session, i *discordgo.InteractionCreate, challengeID string) {
	clickerID := interactionUserID(i.Interaction)

	ch, ok := c.duelManager.Peek(challengeID)
	if !ok {
		respondEphemeral(s, i, "❌ Thách đấu này đã hết hạn hoặc đã được xử lý.")
		return
	}
	if ch.OpponentID != clickerID {
		respondEphemeral(s, i, "❌ Lời thách đấu này không dành cho bạn.")
		return
	}

	if err := c.duelManager.Decline(challengeID); err != nil {
		respondEphemeral(s, i, "❌ Thách đấu này đã hết hạn hoặc đã được xử lý.")
		return
	}

	if err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseUpdateMessage,
		Data: &discordgo.InteractionResponseData{
			Content:    fmt.Sprintf("❌ <@%s> đã từ chối thách đấu.", clickerID),
			Components: []discordgo.MessageComponent{},
		},
	}); err != nil {
		log.Error().Err(err).Str("channel_id", i.ChannelID).Msg("failed to update duel challenge message")
	}
}

func respondEphemeral(s *discordgo.Session, i *discordgo.InteractionCreate, content string) {
	if err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Content: content,
			Flags:   discordgo.MessageFlagsEphemeral,
		},
	}); err != nil {
		log.Error().Err(err).Str("channel_id", i.ChannelID).Msg("failed to send ephemeral duel response")
	}
}

func (c *Client) notifyChallengeExpired(ch *duel.Challenge) {
	content := fmt.Sprintf("⌛ Thách đấu giữa <@%s> và <@%s> đã hết hạn.", ch.ChallengerID, ch.OpponentID)
	if _, err := c.session.ChannelMessageSend(ch.ChannelID, content); err != nil {
		log.Error().Err(err).Str("channel_id", ch.ChannelID).Msg("failed to send challenge-expired notification")
	}
}

// notifyTurnWarning posts a one-time reminder in the duel thread when the
// current player's turn is running low on time (wired in Open, via
// OnTurnWarning).
func (c *Client) notifyTurnWarning(threadID, userID string) {
	content := fmt.Sprintf("⏰ <@%s> còn 10 giây để nối từ!", userID)
	if _, err := c.session.ChannelMessageSend(threadID, content); err != nil {
		log.Error().Err(err).Str("channel_id", threadID).Msg("failed to send duel turn-warning notification")
	}
}

// postDuelResult announces a duel's outcome in its thread. Used both when
// a losing move ends the duel (Task 6) and when a turn timer expires
// (wired in Open, via OnDuelTimeout).
func (c *Client) postDuelResult(r duel.DuelResult) {
	content := fmt.Sprintf(
		"🏆 <@%s> thắng!\nLý do: <@%s> %s.\nChuỗi: %s\nSố từ: %d",
		r.WinnerID, r.LoserID, r.Reason, joinChain(r.Chain), r.WordCount,
	)
	if _, err := c.session.ChannelMessageSend(r.ThreadID, content); err != nil {
		log.Error().Err(err).Str("channel_id", r.ThreadID).Msg("failed to post duel result")
	}
}

func joinChain(chain []string) string {
	display := chain
	if len(display) > 15 {
		display = append([]string{"…"}, display[len(display)-15:]...)
	}
	return strings.Join(display, " → ")
}

func (c *Client) onDuelMessageCreate(s *discordgo.Session, m *discordgo.MessageCreate) {
	if m.Author.Bot {
		return
	}
	if strings.TrimSpace(m.Content) == "" {
		return
	}
	if !c.duelManager.IsDuelThread(m.ChannelID) {
		return
	}

	result, isMove, ended, err := c.duelManager.Submit(m.ChannelID, m.Author.ID, m.Content)
	if err != nil {
		if !errors.Is(err, duel.ErrDuelNotFound) {
			log.Error().Err(err).Str("channel_id", m.ChannelID).Msg("duel submit failed")
		}
		return
	}
	if !isMove {
		return // not this player's turn — not a move, no reaction
	}

	emoji := "✅"
	if !result.Accepted {
		emoji = "❌"
	}
	if err := s.MessageReactionAdd(m.ChannelID, m.ID, emoji); err != nil {
		log.Error().Err(err).Str("channel_id", m.ChannelID).Msg("failed to add duel reaction")
	}

	// A rejected word that still has retries left (ended == nil) doesn't
	// get its own result message, so tell the player why here — the
	// final result message (below) already carries the reason once the
	// duel actually ends.
	if !result.Accepted && ended == nil {
		if _, err := s.ChannelMessageSendReply(m.ChannelID, "❌ "+capitalizeFirst(result.Reason)+".", m.Reference()); err != nil {
			log.Error().Err(err).Str("channel_id", m.ChannelID).Msg("failed to send duel reply")
		}
	}

	if ended != nil {
		c.postDuelResult(*ended)
	}
}

// capitalizeFirst upper-cases s's first rune, for splicing a duel
// fragment-style reason (lowercase, no trailing period) into a
// standalone sentence.
func capitalizeFirst(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}
