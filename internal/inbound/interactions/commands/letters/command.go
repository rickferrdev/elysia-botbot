package letters

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/discord-go/discord.go/bot"
	"github.com/discord-go/discord.go/components"
	"github.com/discord-go/discord.go/interactions"
	"github.com/discord-go/discord.go/messages"
	"github.com/discord-go/discord.go/rest"
	"github.com/discord-go/discord.go/snowflake"
	"github.com/discord-go/discord.go/users"
	"github.com/google/uuid"
	"github.com/rickferrdev/elysia-botbot/internal/core/domain"
	"github.com/rickferrdev/elysia-botbot/internal/core/services/interactionflow"
	"github.com/rickferrdev/elysia-botbot/internal/core/services/letters"
	"github.com/rickferrdev/elysia-botbot/internal/core/services/responder"
	"github.com/rickferrdev/elysia-botbot/internal/inbound/interactions/resembeds"
	"github.com/rickferrdev/elysia-botbot/internal/inbound/texts"
	"github.com/rickferrdev/elysia-botbot/internal/infra/discordclient"
	"go.uber.org/fx"
)

var Invoke = fx.Invoke(New)

type (
	FxArgs struct {
		fx.In
		DiscordClient  *discordclient.DiscordClient
		Responder      responder.Interface
		Flow           interactionflow.Interface
		LettersService letters.Interface
	}

	Command struct {
		service   letters.Interface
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
		service:   args.LettersService,
	}

	cmd.client.Router.Command(
		texts.CommandLetterName,
		texts.CommandLetterDescription,
		cmd.execute,
		interactions.ApplicationCommandOption{
			Type:        interactions.ApplicationCommandOptionTypeUser,
			Name:        texts.CommandLetterToOptionName,
			Description: texts.CommandLetterToOptionDescription,
			Required:    true,
		},
		interactions.ApplicationCommandOption{
			Type:        interactions.ApplicationCommandOptionTypeString,
			Name:        texts.CommandLetterVisibilityOptionName,
			Description: texts.CommandLetterVisibilityOptionDescription,
			Required:    true,
			Choices: []interactions.ApplicationCommandOptionChoice{
				{
					Name:  texts.CommandLetterVisibilityPrivateName,
					Value: texts.CommandLetterVisibilityPrivateValue,
				},
				{
					Name:  texts.CommandLetterVisibilityPublicName,
					Value: texts.CommandLetterVisibilityPublicValue,
				},
			},
		},
	)

	return &cmd
}

func (cmd *Command) execute(interaction *bot.InteractionContext) {
	authorID, destinationID, visibility, channelID, guildID :=
		interaction.User().ID,
		interaction.OptionUser("to"),
		interaction.OptionString("visibility"),
		interaction.ChannelID(),
		interaction.Guild.ID

	if destinationID.String() == "" {
		cmd.responder.Sender(interaction, responder.WithBadArguments, errors.New("member is required"))
		return
	}

	menuID, inputID := uuid.NewString(), uuid.NewString()
	interaction, err := cmd.flow.AwaitSimpleTextModal(
		interaction,
		components.NewTextInputBuilder().
			SetCustomID(inputID).
			SetLabel(texts.CommandLetterInputLabel).
			SetStyle(components.TextInputStyleParagraph).
			SetRequired(true).
			Build(),
		components.NewModalBuilder().SetCustomID(menuID).SetTitle(texts.CommandLetterModalTitle).Build(),
	)
	if err != nil {
		cmd.responder.Sender(interaction, responder.WithInternal, err)
		return
	}

	content := interaction.ModalValue(inputID)
	if content == "" {
		cmd.responder.Sender(interaction, responder.WithBadArguments, errors.New("required message"))
		return
	}
	content = strings.TrimSpace(content)

	switch domain.LetterType(visibility) {
	case domain.LetterTypePrivate:
		err = interaction.DeferEphemeral()
	case domain.LetterTypePublic:
		err = interaction.Defer()
	default:
		cmd.responder.Sender(interaction, responder.WithBadArguments, errors.New("invalid visibility"))
		return
	}
	if err != nil {
		cmd.responder.Sender(interaction, responder.WithInternal, err)
		return
	}

	guild, err := interaction.Bot.Rest.GetGuild(interaction.Context(), guildID)
	if err != nil {
		cmd.responder.Sender(interaction, responder.WithInternal, err)
		return
	}

	destination, err := interaction.Bot.Rest.GetUser(interaction.Context(), destinationID)
	if err != nil {
		cmd.responder.Sender(interaction, responder.WithBadArguments, errors.New("required user"))
		return
	}
	if destination.Bot {
		cmd.responder.Sender(interaction, responder.WithBadArguments, errors.New("required not bot user"))
		return
	}
	avatar := destination.DisplayAvatarURL(users.AvatarURLOptions{})
	var messageID snowflake.ID
	switch domain.LetterType(visibility) {
	case domain.LetterTypePrivate:
		messageID, err = cmd.HandlePrivateMessage(interaction, destinationID, channelID, avatar, guild.Name, interactions.InteractionCallbackData{
			Content: fmt.Sprintf("<@%v>", destinationID),
			Embeds:  []messages.Embed{resembeds.EmbedLetterPrivate(avatar, destinationID.String(), content)},
		})
	case domain.LetterTypePublic:
		messageID, err = cmd.HandlePublicMessage(interaction, destinationID, avatar, guild.Name, interactions.InteractionCallbackData{
			Content: fmt.Sprintf("<@%v>", destinationID),
			Embeds:  []messages.Embed{resembeds.EmbedLetterPublic(avatar, destinationID.String(), authorID.String(), content)},
		})
	}
	if err != nil {
		cmd.responder.Sender(interaction, responder.WithInternal, err)
		return
	}

	_, err = cmd.service.CreateOne(interaction.Context(), domain.Letter{
		Type:      domain.LetterType(visibility),
		UserID:    destinationID.String(),
		GuildID:   guildID.String(),
		AuthorID:  authorID.String(),
		ChannelID: channelID.String(),
		MessageID: messageID.String(),
		Content:   content,
		CreatedAt: time.Now(),
	})
	if err != nil {
		cmd.responder.Sender(interaction, responder.WithInternal, err)
		return
	}

	open := components.NewButtonBuilder().
		SetCustomID(cmd.CreateOpenButtonID(interaction.GuildID(), messageID, destinationID)).
		SetStyle(components.ButtonStyleSuccess).
		SetLabel(texts.LetterOpenButtonLabel)
	delete := components.NewButtonBuilder().
		SetCustomID(cmd.CreateDeleteButtonID(interaction.GuildID(), messageID, destinationID)).
		SetStyle(components.ButtonStyleDanger).
		SetLabel(texts.LetterDeleteButtonLabel)
	switch domain.LetterType(visibility) {
	case domain.LetterTypePublic:
		if _, err := cmd.client.Bot.Rest.EditMessage(interaction.Context(), channelID, messageID, rest.EditMessageParams{
			Components: &[]components.Component{components.NewActionRowBuilder().AddComponents(delete).Build()},
		}); err != nil {
			cmd.responder.Sender(interaction, responder.WithInternal, err)
		}
	case domain.LetterTypePrivate:
		if _, err := cmd.client.Bot.Rest.EditMessage(interaction.Context(), channelID, messageID, rest.EditMessageParams{
			Components: &[]components.Component{components.NewActionRowBuilder().AddComponents(open, delete).Build()},
		}); err != nil {
			cmd.responder.Sender(interaction, responder.WithInternal, err)
		}
	}

	if domain.LetterType(visibility) == domain.LetterTypePrivate {
		cmd.responder.Sender(interaction, responder.WithNoContent, nil)
	}
}

func (cmd *Command) HandlePublicMessage(
	interaction *bot.InteractionContext,
	destinationID snowflake.ID,
	avatar string,
	guild string,
	response interactions.InteractionCallbackData,
) (snowflake.ID, error) {
	message, err := interaction.EditReplyComplex(rest.EditMessageParams{
		Content:    &response.Content,
		Embeds:     &response.Embeds,
		Components: &response.Components,
		Flags:      &response.Flags,
	})
	if err != nil {
		return 0, err
	}
	dm, err := cmd.client.Bot.Rest.CreateDM(interaction.Context(), destinationID)
	if err != nil {
		return 0, err
	}

	_, err = cmd.client.Bot.Rest.CreateMessageComplex(interaction.Context(), dm.ID, messages.MessageSend{
		Embeds: []messages.Embed{resembeds.EmbedLetterDM(avatar, guild)},
	})
	if err != nil {
		return 0, err
	}
	return message.ID, nil
}

func (cmd *Command) HandlePrivateMessage(
	interaction *bot.InteractionContext,
	destinationID snowflake.ID,
	channelID snowflake.ID,
	avatar string,
	guild string,
	response interactions.InteractionCallbackData,
) (snowflake.ID, error) {
	message, err := cmd.client.Bot.Rest.CreateMessageComplex(interaction.Context(), channelID, messages.MessageSend{
		Content:    response.Content,
		Embeds:     response.Embeds,
		Components: response.Components,
	})
	if err != nil {
		return 0, err
	}

	dm, err := cmd.client.Bot.Rest.CreateDM(interaction.Context(), destinationID)
	if err != nil {
		return 0, err
	}

	_, err = cmd.client.Bot.Rest.CreateMessageComplex(interaction.Context(), dm.ID, messages.MessageSend{
		Embeds: []messages.Embed{resembeds.EmbedLetterDM(avatar, guild)},
	})
	if err != nil {
		return 0, err
	}

	return message.ID, nil
}

func (cmd *Command) CreateOpenButtonID(guildID, messageID, userID snowflake.ID) string {
	return fmt.Sprintf("elysia-botbot:letters:open:%v:%v:%v", guildID, messageID, userID)
}

func (cmd *Command) CreateDeleteButtonID(guildID, messageID, userID snowflake.ID) string {
	return fmt.Sprintf("elysia-botbot:letters:delete:%v:%v:%v", guildID, messageID, userID)
}
