// internal/discord/commands.go
package discord

import (
	"fmt"

	"github.com/bwmarrin/discordgo"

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
	},
}

func (c *Client) onMessageCreate(s *discordgo.Session, m *discordgo.MessageCreate) {
	if m.Author.Bot {
		return
	}
	if !c.manager.HasActiveGame(m.ChannelID) {
		return
	}

	result, err := c.manager.Submit(m.ChannelID, m.Author.ID, m.Content)
	if err != nil {
		return
	}

	if result.Accepted {
		_ = s.MessageReactionAdd(m.ChannelID, m.ID, "✅")
		return
	}

	_ = s.MessageReactionAdd(m.ChannelID, m.ID, "❌")
	if result.Reason != "" {
		_, _ = s.ChannelMessageSend(m.ChannelID, result.Reason)
	}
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
	}
}

func (c *Client) handleStart(s *discordgo.Session, i *discordgo.InteractionCreate, sub *discordgo.ApplicationCommandInteractionDataOption) {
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

	respond(s, i, fmt.Sprintf(
		"🏁 Ván nối từ kết thúc!\nSố từ đã nối: **%d**\nSố người chơi: **%d**",
		summary.ChainLength, len(summary.Contributions),
	))
}

func respond(s *discordgo.Session, i *discordgo.InteractionCreate, content string) {
	_ = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{Content: content},
	})
}

func startErrorMessage(err error) string {
	if err == wordchain.ErrGameAlreadyActive {
		return "Đã có ván nối từ đang diễn ra trong kênh này."
	}
	return err.Error()
}

func langLabel(lang wordchain.Language) string {
	if lang == wordchain.LanguageEN {
		return "English"
	}
	return "Tiếng Việt"
}
