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
	idleAfter        time.Duration
	viHardResetAfter time.Duration
	stopIdleCheck    chan struct{}
}

// NewClient creates a Client and registers its event handlers. It does not
// open the connection or register slash commands yet — call Open for that.
// idleTimeoutMinutes <= 0 disables auto-reset of idle-but-still-chainable
// games. viHardResetMinutes <= 0 disables the Vietnamese-only hard-reset
// fallback (see wordchain.Manager.CheckIdleGames).
func NewClient(token, guildID string, manager *wordchain.Manager, idleTimeoutMinutes, viHardResetMinutes int) (*Client, error) {
	session, err := discordgo.New("Bot " + token)
	if err != nil {
		return nil, fmt.Errorf("create discordgo session: %w", err)
	}
	session.Identify.Intents = discordgo.IntentsGuildMessages | discordgo.IntentMessageContent

	c := &Client{
		session:          session,
		guildID:          guildID,
		manager:          manager,
		idleAfter:        time.Duration(idleTimeoutMinutes) * time.Minute,
		viHardResetAfter: time.Duration(viHardResetMinutes) * time.Minute,
		stopIdleCheck:    make(chan struct{}),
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

	go c.runIdleChecker(c.idleAfter, c.viHardResetAfter, c.stopIdleCheck)

	return nil
}

// Close deregisters the /wordchain command, stops the idle checker, and
// closes the session.
func (c *Client) Close() error {
	close(c.stopIdleCheck)
	if c.command != nil {
		_ = c.session.ApplicationCommandDelete(c.session.State.User.ID, c.guildID, c.command.ID)
	}
	return c.session.Close()
}
