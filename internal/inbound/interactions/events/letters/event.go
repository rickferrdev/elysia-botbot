package letters

import (
	"errors"
	"log/slog"
	"strings"

	"github.com/discord-go/discord.go/bot"
	"github.com/discord-go/discord.go/interactions"
	"github.com/discord-go/discord.go/messages"
	"github.com/discord-go/discord.go/rest"
	"github.com/discord-go/discord.go/snowflake"
	"github.com/discord-go/discord.go/users"
	"github.com/rickferrdev/elysia-botbot/internal/core/services/letters"
	"github.com/rickferrdev/elysia-botbot/internal/core/services/responder"
	"github.com/rickferrdev/elysia-botbot/internal/inbound/interactions/resembeds"
	"github.com/rickferrdev/elysia-botbot/internal/inbound/texts"
	"github.com/rickferrdev/elysia-botbot/internal/infra/discordclient"
	"github.com/rickferrdev/elysia-botbot/internal/infra/logger"
	"go.uber.org/fx"
)

var Invoke = fx.Invoke(New)

type FxArgs struct {
	fx.In

	LettersService letters.Interface
	Logger         *slog.Logger
	DiscordClient  *discordclient.DiscordClient
}

type Event struct {
	service letters.Interface
	client  *discordclient.DiscordClient
	logger  *slog.Logger
}

func New(args FxArgs) {
	event := &Event{
		service: args.LettersService,
		client:  args.DiscordClient,
		logger:  args.Logger,
	}

	args.DiscordClient.Bot.OnInteractionCreate(event.InteractionCreate)
}

func (event *Event) InteractionCreate(interaction *bot.InteractionContext) {
	if !interaction.IsButton() {
		return
	}

	customID := interaction.CustomID()
	if !strings.HasPrefix(customID, "elysia-botbot:letters:") {
		return
	}
	l, err := event.HandlePrivateCustomID(customID)
	if err != nil {
		event.logger.Error(
			logger.LetterEventFailedParseCustomID,
			slog.String("custom_id", customID),
			slog.Any("error", err),
		)
		event.respond(interaction, responder.WithBadArguments)
		return
	}

	switch l.Action {
	case LetterActionOpen, LetterActionDelete:
	default:
		event.respond(interaction, responder.WithBadArguments)
		return
	}

	if interaction.User().ID != l.UserID {
		event.respond(interaction, responder.WithUnauthorized)
		return
	}

	err = interaction.DeferEphemeral()
	if err != nil {
		event.logger.Error(
			logger.LetterEventFailedAcknowledge,
			slog.String("guild_id", l.GuildID.String()),
			slog.String("user_id", l.UserID.String()),
			slog.Any("error", err),
		)
		return
	}

	user, err := event.client.Bot.Rest.GetUser(interaction.Context(), l.UserID)
	if err != nil {
		event.logger.Error(
			logger.LetterEventFailedGetUser,
			slog.String("guild_id", l.GuildID.String()),
			slog.String("user_id", l.UserID.String()),
			slog.Any("error", err),
		)
		event.respond(interaction, responder.WithInternal)
		return
	}

	thumbnail := user.DisplayAvatarURL(users.AvatarURLOptions{})

	switch l.Action {
	case LetterActionOpen:
		letter, err := event.service.ObtainOne(interaction.Context(), l.GuildID.String(), l.MessageID.String(), l.UserID.String())
		if err != nil {
			event.logger.Error(
				logger.LetterEventFailedGet,
				slog.String("message_id", l.MessageID.String()),
				slog.String("guild_id", l.GuildID.String()),
				slog.String("user_id", l.UserID.String()),
				slog.Any("error", err),
			)
			if errors.Is(err, letters.ErrLetterNotFound) {
				event.respond(interaction, responder.WithNotFound)
			} else {
				event.respond(interaction, responder.WithInternal)
			}
			return
		}

		dm, err := event.client.Bot.Rest.CreateDM(
			interaction.Context(),
			l.UserID,
		)
		if err != nil {
			event.logger.Error(logger.LetterEventFailedSendOpen,
				slog.String("message_id", l.MessageID.String()),
				slog.String("guild_id", interaction.GuildID().String()),
				slog.String("user_id", l.UserID.String()),
				slog.Any("error", err),
			)
			event.respond(interaction, responder.WithInternal)
			return
		}
		message, err := event.client.Bot.Rest.CreateMessageComplex(
			interaction.Context(),
			dm.ID,
			messages.MessageSend{
				Embeds: []messages.Embed{resembeds.EmbedLetterView(thumbnail, letter.Content)},
			},
		)
		if err != nil {
			event.logger.Error(
				logger.LetterEventFailedSendOpen,
				slog.String("message_id", l.MessageID.String()),
				slog.String("guild_id", interaction.GuildID().String()),
				slog.String("user_id", l.UserID.String()),
				slog.Any("error", err),
			)
			event.respond(interaction, responder.WithInternal)
			return
		}

		if err := event.client.Bot.Rest.CreateReaction(
			interaction.Context(),
			dm.ID,
			message.ID,
			"🎀",
		); err != nil {
			event.logger.Error(
				logger.LetterEventFailedCreateReaction,
				slog.String("message_id", l.MessageID.String()),
				slog.String("channel_id", message.ChannelID.String()),
				slog.String("message_id", message.ID.String()),
				slog.Any("error", err),
			)
			event.respond(interaction, interactions.InteractionCallbackData{
				Content: texts.LetterOpenReactionError,
			})
			return
		}

		event.respond(interaction, interactions.InteractionCallbackData{
			Content: texts.LetterOpenSent,
		})

	case LetterActionDelete:
		letter, err := event.service.DeleteOne(interaction.Context(), l.GuildID.String(), l.MessageID.String(), l.UserID.String())
		if err != nil {
			event.logger.Error(
				logger.LetterEventFailedDelete,
				slog.String("message_id", l.MessageID.String()),
				slog.String("guild_id", l.GuildID.String()),
				slog.String("user_id", l.UserID.String()),
				slog.Any("error", err),
			)
			if errors.Is(err, letters.ErrLetterNotFound) {
				event.respond(interaction, responder.WithNotFound)
			} else {
				event.respond(interaction, responder.WithInternal)
			}
			return
		}

		channelID, err := snowflake.Parse(letter.ChannelID)
		if err != nil {
			event.logger.Error(logger.LetterEventFailedParseID,
				slog.String("channel_id", letter.ChannelID),
				slog.String("user_id", letter.UserID),
				slog.Any("error", err))
			event.respond(interaction, responder.WithInternal)
			return
		}
		messageID, err := snowflake.Parse(letter.MessageID)
		if err != nil {
			event.logger.Error(logger.LetterEventFailedParseID,
				slog.String("channel_id", letter.ChannelID),
				slog.String("user_id", letter.UserID),
				slog.Any("error", err))
			event.respond(interaction, responder.WithInternal)
			return
		}

		if err := event.client.Bot.Rest.DeleteMessage(interaction.Context(), channelID, messageID); err != nil {
			event.logger.Error(logger.LetterEventFailedSendDelete,
				slog.String("message_id", l.MessageID.String()),
				slog.String("channel_id", letter.ChannelID),
				slog.String("guild_id", letter.GuildID),
				slog.String("user_id", letter.UserID),
				slog.Any("error", err),
			)
			event.respond(interaction, responder.WithInternal)
			return
		}

		event.respond(interaction, responder.WithEmbed(resembeds.EmbedLetterDelete(thumbnail)))
	}
}

func (event *Event) respond(interaction *bot.InteractionContext, response interactions.InteractionCallbackData) {
	var err error
	if interaction.Deferred() {
		_, err = interaction.EditReplyComplex(rest.EditMessageParams{
			Content:    &response.Content,
			Embeds:     &response.Embeds,
			Components: &response.Components,
		})
	} else {
		err = interaction.ReplyEphemeralComplex(&response)
	}
	if err != nil {
		event.logger.Error(
			logger.LetterEventFailedRespond,
			slog.Any("error", err),
		)
	}
}

type LetterAction string

var (
	LetterActionOpen   LetterAction = "open"
	LetterActionDelete LetterAction = "delete"
)

type LetterEvent struct {
	Action    LetterAction
	UserID    snowflake.ID
	GuildID   snowflake.ID
	MessageID snowflake.ID
}

func (event *Event) HandlePrivateCustomID(id string) (*LetterEvent, error) {
	parts := strings.Split(id, ":")

	if len(parts) != 6 {
		return nil, errors.New("invalid custom ID format")
	}
	if parts[0] != "elysia-botbot" {
		return nil, errors.New("invalid custom ID prefix")
	}
	if parts[1] != "letters" {
		return nil, errors.New("invalid custom ID event")
	}
	action := parts[2]
	if action == "" {
		return nil, errors.New("custom ID action is empty")
	}
	guildID, err := snowflake.Parse(parts[3])
	if err != nil {
		return nil, err
	}
	messageID, err := snowflake.Parse(parts[4])
	if err != nil {
		return nil, err
	}
	userID, err := snowflake.Parse(parts[5])
	if err != nil {
		return nil, err
	}

	letter := LetterEvent{
		Action:    LetterAction(action),
		UserID:    userID,
		GuildID:   guildID,
		MessageID: messageID,
	}

	return &letter, nil
}
