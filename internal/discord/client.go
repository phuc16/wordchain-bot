package discord

import (
	"fmt"

	"github.com/bwmarrin/discordgo"

	"github.com/phuc16/wordchain-bot/internal/duel"
	"github.com/phuc16/wordchain-bot/internal/wordchain"
)

// Client wraps a discordgo session and wires it to a wordchain.Manager.
type Client struct {
	session     *discordgo.Session
	guildID     string
	manager     *wordchain.Manager
	duelManager *duel.Manager
	command     *discordgo.ApplicationCommand
	authors     authorFilter
}

// NewClient creates a Client and registers its event handlers. It does not
// open the connection or register slash commands yet — call Open for that.
// Auto-resets (dead-end chains and too-many-failed-attempts, see
// wordchain.Manager.Submit) are detected synchronously on the triggering
// submission — there is no background polling in this package.
func NewClient(token, guildID string, allowedBotIDs []string, manager *wordchain.Manager, duelManager *duel.Manager) (*Client, error) {
	session, err := discordgo.New("Bot " + token)
	if err != nil {
		return nil, fmt.Errorf("create discordgo session: %w", err)
	}
	session.Identify.Intents = discordgo.IntentsGuildMessages | discordgo.IntentMessageContent

	c := &Client{
		session:     session,
		guildID:     guildID,
		manager:     manager,
		duelManager: duelManager,
		authors:     newAuthorFilter(allowedBotIDs),
	}
	session.AddHandler(c.onInteractionCreate)
	session.AddHandler(c.onMessageCreate)
	session.AddHandler(c.onDuelButtonClick)
	session.AddHandler(c.onDuelMessageCreate)

	return c, nil
}

// Open connects to Discord and registers the /wordchain command. If guildID
// is empty, the command is registered globally (propagation can take up to
// an hour); otherwise it's registered to that guild instantly.
func (c *Client) Open() error {
	if err := c.session.Open(); err != nil {
		return fmt.Errorf("open discord session: %w", err)
	}

	cmd, err := c.session.ApplicationCommandCreate(c.session.State.User.ID, c.guildID, wordchainCommand)
	if err != nil {
		return fmt.Errorf("register wordchain command: %w", err)
	}
	c.command = cmd

	c.duelManager.OnChallengeExpired(func(ch *duel.Challenge) {
		c.notifyChallengeExpired(ch)
	})
	c.duelManager.OnDuelTimeout(func(r duel.DuelResult) {
		c.postDuelResult(r)
	})
	c.duelManager.OnTurnWarning(func(threadID, userID string) {
		c.notifyTurnWarning(threadID, userID)
	})

	return nil
}

// Close deregisters the /wordchain command and closes the session.
func (c *Client) Close() error {
	if c.command != nil {
		_ = c.session.ApplicationCommandDelete(c.session.State.User.ID, c.guildID, c.command.ID)
	}
	return c.session.Close()
}
