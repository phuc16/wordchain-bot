package discord

import (
	"fmt"
	"time"

	"github.com/bwmarrin/discordgo"

	"github.com/phuc16/wordchain-bot/internal/wordchain"
)

// Client wraps a discordgo session and wires it to a wordchain.Manager.
type Client struct {
	session          *discordgo.Session
	guildID          string
	manager          *wordchain.Manager
	command          *discordgo.ApplicationCommand
	viForceEndAfter  time.Duration
	stopForceEndPoll chan struct{}
}

// NewClient creates a Client and registers its event handlers. It does not
// open the connection or register slash commands yet — call Open for that.
// Dead-end games (no dictionary word could continue the chain) are reset
// immediately on the triggering submission, for both languages — see
// wordchain.Manager.Submit. viHardResetMinutes <= 0 disables the
// Vietnamese-only force-end fallback (see wordchain.Manager.CheckForceEndGames).
func NewClient(token, guildID string, manager *wordchain.Manager, viHardResetMinutes int) (*Client, error) {
	session, err := discordgo.New("Bot " + token)
	if err != nil {
		return nil, fmt.Errorf("create discordgo session: %w", err)
	}
	session.Identify.Intents = discordgo.IntentsGuildMessages | discordgo.IntentMessageContent

	c := &Client{
		session:          session,
		guildID:          guildID,
		manager:          manager,
		viForceEndAfter:  time.Duration(viHardResetMinutes) * time.Minute,
		stopForceEndPoll: make(chan struct{}),
	}
	session.AddHandler(c.onInteractionCreate)
	session.AddHandler(c.onMessageCreate)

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

	go c.runForceEndChecker(c.viForceEndAfter, c.stopForceEndPoll)

	return nil
}

// Close deregisters the /wordchain command, stops the force-end poller,
// and closes the session.
func (c *Client) Close() error {
	close(c.stopForceEndPoll)
	if c.command != nil {
		_ = c.session.ApplicationCommandDelete(c.session.State.User.ID, c.guildID, c.command.ID)
	}
	return c.session.Close()
}
