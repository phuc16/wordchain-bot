package discord

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/bwmarrin/discordgo"
	"github.com/rs/zerolog/log"

	"github.com/phuc16/wordchain-bot/internal/wordchain"
)

var wordchainCommand = &discordgo.ApplicationCommand{
	Name:        "wordchain",
	Description: "Trò chơi nối từ",
	Options: []*discordgo.ApplicationCommandOption{
		{
			Type:        discordgo.ApplicationCommandOptionSubCommand,
			Name:        "start",
			Description: "Bắt đầu ván nối từ mới trong kênh này",
			Options: []*discordgo.ApplicationCommandOption{
				{
					Type:        discordgo.ApplicationCommandOptionString,
					Name:        "language",
					Description: "Ngôn ngữ: vi hoặc en",
					Required:    true,
					Choices: []*discordgo.ApplicationCommandOptionChoice{
						{Name: "Tiếng Việt", Value: string(wordchain.LanguageVI)},
						{Name: "English", Value: string(wordchain.LanguageEN)},
					},
				},
			},
		},
		{
			Type:        discordgo.ApplicationCommandOptionSubCommand,
			Name:        "stop",
			Description: "Kết thúc ván nối từ trong kênh này",
		},
		{
			Type:        discordgo.ApplicationCommandOptionSubCommand,
			Name:        "reset",
			Description: "Kết thúc ván hiện tại và bắt đầu ván mới cùng ngôn ngữ",
		},
		{
			Type:        discordgo.ApplicationCommandOptionSubCommand,
			Name:        "duel",
			Description: "Thách đấu 1-1 với người chơi khác",
			Options: []*discordgo.ApplicationCommandOption{
				{
					Type:        discordgo.ApplicationCommandOptionUser,
					Name:        "opponent",
					Description: "Người bạn muốn thách đấu",
					Required:    true,
				},
				{
					Type:        discordgo.ApplicationCommandOptionString,
					Name:        "language",
					Description: "Ngôn ngữ: vi hoặc en",
					Required:    true,
					Choices: []*discordgo.ApplicationCommandOptionChoice{
						{Name: "Tiếng Việt", Value: string(wordchain.LanguageVI)},
						{Name: "English", Value: string(wordchain.LanguageEN)},
					},
				},
			},
		},
	},
}

func (c *Client) onInteractionCreate(s *discordgo.Session, i *discordgo.InteractionCreate) {
	if i.Type != discordgo.InteractionApplicationCommand {
		return
	}
	data := i.ApplicationCommandData()
	if data.Name != "wordchain" || len(data.Options) == 0 {
		return
	}

	switch data.Options[0].Name {
	case "start":
		c.handleStart(s, i, data.Options[0])
	case "stop":
		c.handleStop(s, i)
	case "reset":
		c.handleReset(s, i)
	case "duel":
		c.handleDuelChallenge(s, i, data.Options[0])
	}
}

func (c *Client) handleStart(s *discordgo.Session, i *discordgo.InteractionCreate, sub *discordgo.ApplicationCommandInteractionDataOption) {
	if len(sub.Options) == 0 {
		respond(s, i, "❌ Thiếu tham số ngôn ngữ.")
		return
	}
	lang := wordchain.Language(sub.Options[0].StringValue())

	game, err := c.manager.StartGame(i.ChannelID, lang)
	if err != nil {
		respond(s, i, "❌ "+startErrorMessage(err))
		return
	}

	respond(s, i, fmt.Sprintf("🎮 Ván nối từ (%s) bắt đầu! Từ đầu tiên: **%s**", langLabel(lang), game.Chain[0]))
}

func (c *Client) handleStop(s *discordgo.Session, i *discordgo.InteractionCreate) {
	summary, err := c.manager.StopGame(i.ChannelID)
	if err != nil {
		respond(s, i, "❌ Không có ván nào đang diễn ra trong kênh này.")
		return
	}

	respond(s, i, "🏁 Ván nối từ kết thúc!\n"+formatSummary(summary))
}

func (c *Client) handleReset(s *discordgo.Session, i *discordgo.InteractionCreate) {
	summary, newGame, err := c.manager.ResetGame(i.ChannelID)
	if err != nil {
		respond(s, i, "❌ Không có ván nào đang diễn ra để reset.")
		return
	}

	respond(s, i, fmt.Sprintf(
		"🔄 Ván nối từ đã được reset!\n%s\n\n🎮 Ván mới (%s) bắt đầu! Từ đầu tiên: **%s**",
		formatSummary(summary), langLabel(newGame.Language), newGame.Chain[0],
	))
}

// formatSummary renders a Summary's chain preview and per-player
// contribution counts, shared by handleStop and handleReset.
func formatSummary(summary wordchain.Summary) string {
	type contributorCount struct {
		userID string
		count  int
	}
	contributorList := make([]contributorCount, 0, len(summary.Contributions))
	for userID, count := range summary.Contributions {
		contributorList = append(contributorList, contributorCount{userID, count})
	}
	sort.Slice(contributorList, func(i, j int) bool {
		if contributorList[i].count != contributorList[j].count {
			return contributorList[i].count > contributorList[j].count
		}
		return contributorList[i].userID < contributorList[j].userID
	})

	var contributors strings.Builder
	for _, c := range contributorList {
		fmt.Fprintf(&contributors, "\n- <@%s>: %d từ", c.userID, c.count)
	}

	chainPreview := summary.Chain
	if len(chainPreview) > 15 {
		chainPreview = append([]string{"…"}, chainPreview[len(chainPreview)-15:]...)
	}

	return fmt.Sprintf(
		"Chuỗi từ: %s\nSố từ đã nối: **%d**\nSố người chơi: **%d**%s",
		strings.Join(chainPreview, " → "), summary.ChainLength, len(summary.Contributions), contributors.String(),
	)
}

func respond(s *discordgo.Session, i *discordgo.InteractionCreate, content string) {
	if err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{Content: content},
	}); err != nil {
		log.Error().Err(err).Str("channel_id", i.ChannelID).Msg("failed to respond to interaction")
	}
}

func startErrorMessage(err error) string {
	if errors.Is(err, wordchain.ErrGameAlreadyActive) {
		return "Đã có ván nối từ đang diễn ra trong kênh này."
	}
	return "Đã có lỗi xảy ra, vui lòng thử lại."
}

func langLabel(lang wordchain.Language) string {
	if lang == wordchain.LanguageEN {
		return "English"
	}
	return "Tiếng Việt"
}
