package dbletters

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/rickferrdev/elysia-botbot/internal/core/domain"
	"github.com/rickferrdev/elysia-botbot/internal/infra/sqliteclient"
	"github.com/rickferrdev/elysia-botbot/internal/outbound/databases/repoerrors"
	"github.com/uptrace/bun"
	"go.uber.org/fx"
)

var Provide = fx.Provide(fx.Annotate(New, fx.As(new(Interface))))

type SchemaLetter struct {
	bun.BaseModel `bun:"table:letters"`

	ID        int               `bun:"id,pk,autoincrement"`
	Type      domain.LetterType `bun:"type,notnull"`
	GuildID   string            `bun:"guild_id,notnull"`
	UserID    string            `bun:"user_id,notnull"`
	MessageID string            `bun:"message_id,notnull"`
	ChannelID string            `bun:"channel_id,notnull"`
	AuthorID  string            `bun:"author_id,notnull"`
	Content   string            `bun:"content,notnull"`
	CreatedAt time.Time         `bun:"created_at"`
}

func NewSchemaLetter(letter domain.Letter) *SchemaLetter {
	schema := SchemaLetter{
		ID:        letter.ID,
		Type:      letter.Type,
		UserID:    letter.UserID,
		GuildID:   letter.GuildID,
		MessageID: letter.MessageID,
		Content:   letter.Content,
		AuthorID:  letter.AuthorID,
		ChannelID: letter.ChannelID,
		CreatedAt: letter.CreatedAt,
	}

	return &schema
}

func (schema *SchemaLetter) NewDomainLetter() *domain.Letter {
	domain := domain.Letter{
		ID:        schema.ID,
		Type:      schema.Type,
		UserID:    schema.UserID,
		Content:   schema.Content,
		GuildID:   schema.GuildID,
		AuthorID:  schema.AuthorID,
		MessageID: schema.MessageID,
		ChannelID: schema.ChannelID,
		CreatedAt: schema.CreatedAt,
	}

	return &domain
}

//go:generate go run go.uber.org/mock/mockgen -source=dbletters.go -destination=mocks/mock_dbletters.go -package=mock_dbletters
type (
	Database struct {
		sqlite *sqliteclient.SQLiteClient
	}

	FxArgs struct {
		fx.In
		SQLiteClient *sqliteclient.SQLiteClient
	}

	Interface interface {
		GetOne(ctx context.Context, guildID, userID, messageID string) (*domain.Letter, error)
		CreateOne(ctx context.Context, letter domain.Letter) (*domain.Letter, error)
		DeleteOne(ctx context.Context, guildID, userID, messageID string) (*domain.Letter, error)
	}
)

func New(args FxArgs) (*Database, error) {
	database := Database{
		sqlite: args.SQLiteClient,
	}

	models := []any{
		(*SchemaLetter)(nil),
	}

	for _, model := range models {
		_, err := args.SQLiteClient.DB.NewCreateTable().
			Model(model).
			IfNotExists().
			Exec(context.Background())
		if err != nil {
			return nil, repoerrors.TranslateSqliteError(err)
		}
	}

	return &database, nil
}

func (database *Database) GetOne(ctx context.Context, guildID, messageID, userID string) (*domain.Letter, error) {
	var schema SchemaLetter

	if err := database.sqlite.DB.NewSelect().
		Model(&schema).
		Where("guild_id = ? AND message_id = ? AND user_id = ?", guildID, messageID, userID).
		Scan(ctx); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, repoerrors.NewErrorSqlNoRows(err)
		}
		return nil, repoerrors.TranslateSqliteError(err)
	}

	return schema.NewDomainLetter(), nil
}

func (database *Database) CreateOne(ctx context.Context, letter domain.Letter) (*domain.Letter, error) {
	schema := NewSchemaLetter(letter)

	_, err := database.sqlite.DB.NewInsert().
		Model(schema).
		Exec(ctx)
	if err != nil {
		return nil, repoerrors.TranslateSqliteError(err)
	}

	return schema.NewDomainLetter(), nil
}

func (database *Database) DeleteOne(ctx context.Context, guildID, messageID, userID string) (*domain.Letter, error) {
	var schema SchemaLetter

	err := database.sqlite.DB.NewDelete().
		Model(&schema).
		Where("guild_id = ? AND message_id = ? AND user_id = ?", guildID, messageID, userID).
		Returning("*").
		Scan(ctx)
	if err != nil {
		return nil, repoerrors.TranslateSqliteError(err)
	}

	return schema.NewDomainLetter(), nil
}
