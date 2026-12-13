package autoreactions

import (
	"errors"

	"github.com/discord-go/discord.go/bot"
	"github.com/discord-go/discord.go/channels"
	"github.com/discord-go/discord.go/components"
	"github.com/discord-go/discord.go/permissions"
	"github.com/discord-go/discord.go/users"
	"github.com/google/uuid"
	"github.com/rickferrdev/elysia-botbot/internal/core/domain"
	"github.com/rickferrdev/elysia-botbot/internal/core/services/autoreactions"
	"github.com/rickferrdev/elysia-botbot/internal/core/services/interactionflow"
	"github.com/rickferrdev/elysia-botbot/internal/core/services/responder"
	"github.com/rickferrdev/elysia-botbot/internal/inbound/interactions/resembeds"
	"github.com/rickferrdev/elysia-botbot/internal/inbound/texts"
	"github.com/rickferrdev/elysia-botbot/internal/infra/discordclient"
	"go.uber.org/fx"
)

var Invoke = fx.Invoke(New)

type FxArgs struct {
	fx.In

	Responder       responder.Interface
	InteractionFlow interactionflow.Interface
	AutoReactions   autoreactions.Interface
	DiscordClient   *discordclient.DiscordClient
}

type Command struct {
	responder     responder.Interface
	flow          interactionflow.Interface
	autoreactions autoreactions.Interface
	client        *discordclient.DiscordClient
}

func New(args FxArgs) *Command {
	server := Command{
		responder:     args.Responder,
		flow:          args.InteractionFlow,
		client:        args.DiscordClient,
		autoreactions: args.AutoReactions,
	}

	args.DiscordClient.Router.Command(
		texts.CommandAutoReactionsName,
		texts.CommandAutoReactionsDescription,
		server.execute,
	).
		Use(
			bot.RequireBotPermissions(
				permissions.Build(
					permissions.ManageMessages,
					permissions.AddReactions,
					permissions.ReadMessageHistory,
				),
			),
		).
		Use(bot.RequirePermissions(
			permissions.Build(
				permissions.Administrator,
			),
		))

	return &server
}

func (cmd *Command) execute(ctx *bot.InteractionContext) {
	cmd.AutoReactionsSetup(ctx)
}

func (cmd *Command) AutoReactionsSetup(ctx *bot.InteractionContext) {
	if err := ctx.DeferEphemeral(); err != nil {
		return
	}

	menuID := uuid.NewString()
	interaction, err := cmd.flow.AwaitStringSelect(ctx, []components.SelectOption{
		components.NewSelectOptionBuilder().
			SetLabel(texts.CommandAutoReactionsSelectCreateLabel).
			SetValue("create").
			SetDescription(texts.CommandAutoReactionsSelectCreateDescription).
			Build(),
		components.NewSelectOptionBuilder().
			SetLabel(texts.CommandAutoReactionsSelectObtainLabel).
			SetValue("obtain").
			SetDescription(texts.CommandAutoReactionsSelectObtainDescription).
			Build(),
		components.NewSelectOptionBuilder().
			SetLabel(texts.CommandAutoReactionsSelectObtainAllLabel).
			SetValue("obtain-all").
			SetDescription(texts.CommandAutoReactionsSelectObtainAllDescription).
			Build(),
		components.NewSelectOptionBuilder().
			SetLabel(texts.CommandAutoReactionsSelectUpdateLabel).
			SetValue("update").
			SetDescription(texts.CommandAutoReactionsSelectUpdateDescription).
			Build(),
		components.NewSelectOptionBuilder().
			SetLabel(texts.CommandAutoReactionsSelectDeleteLabel).
			SetValue("delete").
			SetDescription(texts.CommandAutoReactionsSelectDeleteDescription).
			Build(),
	}, components.NewStringSelectMenuBuilder().
		SetCustomID(menuID).
		SetMaxValues(1).
		SetMinValues(1).
		SetPlaceholder(texts.CommandAutoReactionsSelectPlaceholder).
		Build(),
	)
	if err != nil {
		cmd.responder.Sender(ctx, responder.WithInternal, err)
		return
	}

	switch interaction.Values()[0] {
	case "create":
		cmd.Create(interaction)
		return
	case "obtain":
		cmd.Obtain(interaction)
		return
	case "update":
		cmd.Update(interaction)
		return
	case "delete":
		cmd.Delete(interaction)
		return
	case "obtain-all":
		cmd.ObtainAll(interaction)
		return
	default:
		return
	}
}

func (cmd *Command) Create(ctx *bot.InteractionContext) {
	if err := ctx.DeferUpdate(); err != nil {
		cmd.responder.Sender(ctx, responder.WithInternal, err)
		return
	}

	channelSelectID := uuid.NewString()
	interaction, err := cmd.flow.AwaitChannelSelect(ctx, components.NewChannelSelectBuilder().
		SetCustomID(channelSelectID).
		SetMaxValues(1).
		SetMinValues(1).
		SetChannelTypes(components.ChannelType(channels.ChannelTypeGuildText)).
		SetPlaceholder(texts.CommandAutoReactionsCreateChannelPlaceholder).
		Build())
	if err != nil {
		cmd.responder.Sender(ctx, responder.WithInternal, err)
		return
	}

	channelID := interaction.Values()[0]

	menuID, inputID := uuid.NewString(), uuid.NewString()
	interaction, err = cmd.flow.AwaitSimpleTextModal(interaction, components.NewTextInputBuilder().
		SetCustomID(inputID).
		SetPlaceholder(texts.CommandAutoReactionsEmojiPlaceholder).
		SetStyle(components.TextInputStyleShort).
		SetRequired(true).
		SetLabel(texts.CommandAutoReactionsEmojiLabel).
		Build(), components.NewModalBuilder().
		SetTitle(texts.CommandAutoReactionsModalTitle).
		SetCustomID(menuID).
		Build())
	if err != nil {
		cmd.responder.Sender(ctx, responder.WithInternal, err)
		return
	}

	emoji := interaction.ModalValue(inputID)

	if err := interaction.DeferUpdate(); err != nil {
		cmd.responder.Sender(ctx, responder.WithInternal, err)
		return
	}

	stringSelectMenuID := uuid.NewString()
	interaction, err = cmd.flow.AwaitStringSelect(interaction, []components.SelectOption{
		components.NewSelectOptionBuilder().
			SetLabel(texts.CommandAutoReactionsMessageLabel).
			SetValue(string(domain.AutoReactionTypeMessage)).
			SetDescription(texts.CommandAutoReactionsMessageDescription).
			Build(),
		components.NewSelectOptionBuilder().
			SetLabel(texts.CommandAutoReactionsAttachmentsLabel).
			SetValue(string(domain.AutoReactionTypeAttachment)).
			SetDescription(texts.CommandAutoReactionsAttachmentsDescription).
			Build(),
	}, components.NewStringSelectMenuBuilder().
		SetCustomID(stringSelectMenuID).
		SetMaxValues(1).
		SetMinValues(1).
		SetPlaceholder(texts.CommandAutoReactionsSelectTypePlaceholder).
		Build())
	if err != nil {
		cmd.responder.Sender(ctx, responder.WithInternal, err)
		return
	}

	attachmentType := interaction.Values()[0]

	if err := interaction.DeferUpdate(); err != nil {
		cmd.responder.Sender(ctx, responder.WithInternal, err)
		return
	}

	data := domain.AutoReaction{
		GuildID:   interaction.Guild.ID.String(),
		ChannelID: channelID,
		Type:      domain.AutoReactionType(attachmentType),
		Emoji:     emoji,
	}

	result, err := cmd.autoreactions.CreateOne(interaction.Context(), data)
	if err != nil {
		if errors.Is(err, autoreactions.ErrAutoReactionAlreadyExists) {
			cmd.responder.Sender(interaction, responder.WithConflict, err)
			return
		}

		cmd.responder.Sender(interaction, responder.WithInternal, err)
		return
	}

	thumbnail := ctx.Bot.User().DisplayAvatarURL(users.AvatarURLOptions{})
	embed := resembeds.EmbedCreateAutoReaction(thumbnail, *result)

	cmd.responder.Sender(interaction, responder.WithEmbed(embed), nil)
}

func (cmd *Command) Obtain(ctx *bot.InteractionContext) {
	if err := ctx.DeferUpdate(); err != nil {
		cmd.responder.Sender(ctx, responder.WithInternal, err)
		return
	}

	menuID := uuid.NewString()
	interaction, err := cmd.flow.AwaitChannelSelect(ctx, components.NewChannelSelectMenuBuilder().
		SetCustomID(menuID).
		SetPlaceholder(texts.CommandAutoReactionsChannelPlaceholder).
		SetMaxValues(1).
		SetMinValues(1).
		SetChannelTypes(components.ChannelType(channels.ChannelTypeGuildText)).
		Build())
	if err != nil {
		cmd.responder.Sender(ctx, responder.WithInternal, err)
		return
	}

	channelID := interaction.Values()[0]

	result, err := cmd.autoreactions.ObtainOne(
		interaction.Context(),
		interaction.Guild.ID.String(),
		channelID,
	)
	if err != nil {
		if errors.Is(err, autoreactions.ErrAutoReactionNotFound) {
			cmd.responder.Sender(ctx, responder.WithNotFound, err)
			return
		}

		cmd.responder.Sender(ctx, responder.WithInternal, err)
		return
	}

	thumbnail := ctx.Bot.User().DisplayAvatarURL(users.AvatarURLOptions{})
	embed := resembeds.EmbedObtainAutoReaction(thumbnail, *result)

	cmd.responder.Sender(interaction, responder.WithEmbed(embed), nil)
}

func (cmd *Command) ObtainAll(ctx *bot.InteractionContext) {
	if err := ctx.DeferUpdate(); err != nil {
		cmd.responder.Sender(ctx, responder.WithInternal, err)
		return
	}

	data, err := cmd.autoreactions.ObtainAll(ctx.Context(), ctx.GuildID().String())
	if err != nil {
		if errors.Is(err, autoreactions.ErrAutoReactionNotFound) {
			cmd.responder.Sender(ctx, responder.WithNotFound, err)
			return
		}

		cmd.responder.Sender(ctx, responder.WithInternal, err)
		return
	}

	thumbnail := ctx.Bot.User().DisplayAvatarURL(users.AvatarURLOptions{})
	embed := resembeds.EmbedObtainAllAutoReactions(thumbnail, data)

	cmd.responder.Sender(ctx, responder.WithEmbed(embed), nil)
}

func (cmd *Command) Update(ctx *bot.InteractionContext) {
	if err := ctx.DeferUpdate(); err != nil {
		cmd.responder.Sender(ctx, responder.WithInternal, err)
		return
	}

	channelSelectID := uuid.NewString()
	interaction, err := cmd.flow.AwaitChannelSelect(ctx, components.NewChannelSelectBuilder().
		SetCustomID(channelSelectID).
		SetMaxValues(1).
		SetMinValues(1).
		SetPlaceholder(texts.CommandAutoReactionsChannelPlaceholder).
		Build())
	if err != nil {
		cmd.responder.Sender(ctx, responder.WithInternal, err)
		return
	}

	channelID := interaction.Values()[0]

	menuID, inputID := uuid.NewString(), uuid.NewString()
	interaction, err = cmd.flow.AwaitSimpleTextModal(interaction, components.NewTextInputBuilder().
		SetCustomID(inputID).
		SetPlaceholder(texts.CommandAutoReactionsEmojiPlaceholder).
		SetStyle(components.TextInputStyleShort).
		SetRequired(true).
		SetLabel(texts.CommandAutoReactionsEmojiLabel).
		Build(), components.NewModalBuilder().
		SetTitle(texts.CommandAutoReactionsModalTitle).
		SetCustomID(menuID).
		Build())
	if err != nil {
		cmd.responder.Sender(ctx, responder.WithInternal, err)
		return
	}

	emoji := interaction.ModalValue(inputID)

	if err := interaction.DeferUpdate(); err != nil {
		cmd.responder.Sender(ctx, responder.WithInternal, err)
		return
	}

	stringSelectMenuID := uuid.NewString()
	interaction, err = cmd.flow.AwaitStringSelect(interaction, []components.SelectOption{
		components.NewSelectOptionBuilder().
			SetLabel(texts.CommandAutoReactionsMessageLabel).
			SetValue(string(domain.AutoReactionTypeMessage)).
			SetDescription(texts.CommandAutoReactionsMessageDescription).
			Build(),
		components.NewSelectOptionBuilder().
			SetLabel(texts.CommandAutoReactionsAttachmentsLabel).
			SetValue(string(domain.AutoReactionTypeAttachment)).
			SetDescription(texts.CommandAutoReactionsAttachmentsDescription).
			Build(),
	}, components.NewStringSelectMenuBuilder().
		SetCustomID(stringSelectMenuID).
		SetMaxValues(1).
		SetMinValues(1).
		SetPlaceholder(texts.CommandAutoReactionsSelectTypePlaceholder).
		Build())
	if err != nil {
		cmd.responder.Sender(ctx, responder.WithInternal, err)
		return
	}

	attachmentType := interaction.Values()[0]

	if err := interaction.DeferUpdate(); err != nil {
		cmd.responder.Sender(ctx, responder.WithInternal, err)
		return
	}

	data := domain.AutoReaction{
		GuildID:   interaction.Guild.ID.String(),
		ChannelID: channelID,
		Type:      domain.AutoReactionType(attachmentType),
		Emoji:     emoji,
	}

	result, err := cmd.autoreactions.UpdateOne(interaction.Context(), data)
	if err != nil {
		if errors.Is(err, autoreactions.ErrAutoReactionNotFound) {
			cmd.responder.Sender(interaction, responder.WithNotFound, err)
			return
		}

		cmd.responder.Sender(interaction, responder.WithInternal, err)
		return
	}

	thumbnail := ctx.Bot.User().DisplayAvatarURL(users.AvatarURLOptions{})
	embed := resembeds.EmbedUpdateAutoReaction(thumbnail, *result)

	cmd.responder.Sender(interaction, responder.WithEmbed(embed), nil)
}

func (cmd *Command) Delete(ctx *bot.InteractionContext) {
	if err := ctx.DeferUpdate(); err != nil {
		cmd.responder.Sender(ctx, responder.WithInternal, err)
		return
	}

	channelSelectID := uuid.NewString()
	interaction, err := cmd.flow.AwaitChannelSelect(ctx, components.NewChannelSelectBuilder().
		SetCustomID(channelSelectID).
		SetMaxValues(1).
		SetMinValues(1).
		SetPlaceholder(texts.CommandAutoReactionsChannelPlaceholder).
		Build())
	if err != nil {
		cmd.responder.Sender(ctx, responder.WithInternal, err)
		return
	}

	if err := interaction.DeferUpdate(); err != nil {
		cmd.responder.Sender(ctx, responder.WithInternal, err)
		return
	}

	channelID := interaction.Values()[0]

	result, err := cmd.autoreactions.DeleteOne(
		interaction.Context(),
		interaction.Guild.ID.String(),
		channelID,
	)
	if err != nil {
		if errors.Is(err, autoreactions.ErrAutoReactionNotFound) {
			cmd.responder.Sender(interaction, responder.WithNotFound, err)
			return
		}

		cmd.responder.Sender(interaction, responder.WithInternal, err)
		return
	}

	thumbnail := ctx.Bot.User().DisplayAvatarURL(users.AvatarURLOptions{})
	embed := resembeds.EmbedDeleteAutoReaction(thumbnail, *result)

	cmd.responder.Sender(interaction, responder.WithEmbed(embed), nil)
}
