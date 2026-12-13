package tomatoes

import (
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"github.com/discord-go/discord.go/bot"
	"github.com/discord-go/discord.go/components"
	"github.com/discord-go/discord.go/messages"
	"github.com/discord-go/discord.go/snowflake"
	"github.com/rickferrdev/elysia-botbot/internal/core/domain"
	"github.com/rickferrdev/elysia-botbot/internal/core/services/responder"
	"github.com/rickferrdev/elysia-botbot/internal/inbound/texts"
	"github.com/rickferrdev/elysia-botbot/internal/infra/discordclient"
	"go.uber.org/fx"
)

var Invoke = fx.Invoke(New)

type FxArgs struct {
	fx.In

	Logger        *slog.Logger
	DiscordClient *discordclient.DiscordClient
	Responder     responder.Interface
}

type Event struct {
	responder responder.Interface
	client    *discordclient.DiscordClient
	logger    *slog.Logger
}

func New(args FxArgs) {
	event := &Event{
		client:    args.DiscordClient,
		responder: args.Responder,
		logger:    args.Logger,
	}

	args.DiscordClient.Bot.OnInteractionCreate(event.execute)
}

func (event *Event) execute(interaction *bot.InteractionContext) {
	if !interaction.IsButton() {
		return
	}

	tomatoe, err := event.HandleCustomID(interaction.CustomID())
	if err != nil {
		return
	}
	if interaction.User().ID.String() != tomatoe.Destination.String() {
		return
	}

	tomatoe.Count += 1
	output := fmt.Sprintf(texts.TomatoesRetaliatedMessage, tomatoe.Count, tomatoe.Destination, tomatoe.Author)
	retaliateID := fmt.Sprintf("elysia-botbot:tomatoes:retaliate:%v:%v:%d", tomatoe.Author, tomatoe.Destination, tomatoe.Count)
	raw := components.NewActionRowBuilder().
		AddComponents(
			components.NewButtonBuilder().
				SetCustomID(retaliateID).SetStyle(components.ButtonStyleDanger).
				SetLabel(texts.TomatoesRetaliateButton).
				Build(),
		).Build()

	if _, err = interaction.Bot.Rest.CreateMessageComplex(interaction.Context(), interaction.ChannelID(), messages.MessageSend{
		Content:    output,
		Components: []components.Component{raw},
	}); err != nil {
		return
	}

	if err := interaction.DeferUpdate(); err != nil {
		return
	}
}

type Tomatoe struct {
	Action      domain.TomatoeAction
	Author      snowflake.ID
	Destination snowflake.ID
	Count       int
}

func (event *Event) HandleCustomID(customID string) (*Tomatoe, error) {
	if customID == "" {
		return nil, errors.New("require valid customID")
	}
	if !strings.HasPrefix(customID, "elysia-botbot") {
		return nil, errors.New("require prefix elysia-botbot")
	}
	if !strings.Contains(customID, "tomatoes") {
		return nil, errors.New("require prefix tomatoes")
	}
	parts := strings.Split(customID, ":")
	action := parts[2]
	if action == "" {
		return nil, errors.New("require action")
	}
	if parts[3] == "" {
		return nil, errors.New("require two users")
	}
	if parts[4] == "" {
		return nil, errors.New("require two users")
	}
	first, err := snowflake.Parse(parts[3])
	if err != nil {
		return nil, err
	}
	second, err := snowflake.Parse(parts[4])
	if err != nil {
		return nil, err
	}
	count, err := strconv.Atoi(parts[5])
	if err != nil {
		return nil, err
	}

	tomatoe := Tomatoe{
		Action:      domain.TomatoeAction(action),
		Destination: first,
		Author:      second,
		Count:       count,
	}

	return &tomatoe, nil
}
