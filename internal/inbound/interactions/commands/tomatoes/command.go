package tomatoes

import (
	"errors"
	"fmt"
	"strings"

	"github.com/discord-go/discord.go/bot"
	"github.com/discord-go/discord.go/components"
	"github.com/discord-go/discord.go/messages"
	"github.com/discord-go/discord.go/snowflake"
	"github.com/rickferrdev/elysia-botbot/internal/core/services/interactionflow"
	"github.com/rickferrdev/elysia-botbot/internal/core/services/responder"
	"github.com/rickferrdev/elysia-botbot/internal/inbound/texts"
	"github.com/rickferrdev/elysia-botbot/internal/infra/discordclient"
	"go.uber.org/fx"
)

var Invoke = fx.Invoke(New)

type (
	FxArgs struct {
		fx.In
		DiscordClient *discordclient.DiscordClient
		Responder     responder.Interface
		Flow          interactionflow.Interface
	}

	Command struct {
		flow      interactionflow.Interface
		client    *discordclient.DiscordClient
		responder responder.Interface
	}
)

func New(args FxArgs) *Command {
	cmd := Command{
		flow:      args.Flow,
		responder: args.Responder,
		client:    args.DiscordClient,
	}

	cmd.client.Router.Prefix(texts.TomatoesCommandName, cmd.execute).Aliases(cmd.aliases()...)

	return &cmd
}

func (cmd *Command) execute(message *bot.MessageContext, args []string) {
	if len(args) == 0 || args[0] == "" {
		cmd.responder.SenderContent(message, responder.WithCodeContent(responder.CodeBadArguments), errors.New("require one last args"))
		return
	}

	id, err := snowflake.Parse(strings.TrimPrefix(
		strings.TrimSuffix(args[0], ">"), "<@",
	))
	if err != nil {
		cmd.responder.SenderContent(message, responder.WithCodeContent(responder.CodeBadArguments), errors.New("require one user"))
		return
	}

	user, err := cmd.client.Bot.Rest.GetUser(message.Context(), id)
	if err != nil {
		cmd.responder.SenderContent(message, responder.WithCodeContent(responder.CodeBadArguments), errors.New("require one last args"))
		return
	}

	author := message.Author.ID
	destination := user.ID
	retaliateID := fmt.Sprintf("elysia-botbot:tomatoes:retaliate:%v:%v:%d", destination, author, 1)
	output := fmt.Sprintf(texts.TomatoesThrownMessage, 1, destination, author)
	raw := components.NewActionRowBuilder().
		AddComponents(
			components.NewButtonBuilder().
				SetCustomID(retaliateID).SetStyle(components.ButtonStyleDanger).
				SetLabel(texts.TomatoesRetaliateButton).
				Build(),
		).Build()

	if _, err = message.ReplyComplex(messages.MessageSend{
		Content:    output,
		Components: []components.Component{raw},
	}); err != nil {
		cmd.responder.SenderContent(message, responder.WithCodeContent(responder.CodeInternal), err)
		return
	}
}

func (cmd *Command) aliases() []string {
	return []string{texts.TomatoesCommandAlias}
}
