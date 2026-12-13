package dbletters

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/rickferrdev/elysia-botbot/internal/core"
	"github.com/rickferrdev/elysia-botbot/internal/core/domain"
	"github.com/rickferrdev/elysia-botbot/internal/infra/sqliteclient"
	"github.com/rickferrdev/elysia-botbot/internal/outbound/databases/repoerrors"
	"github.com/stretchr/testify/suite"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/sqlitedialect"
	"github.com/uptrace/bun/driver/sqliteshim"
)

type test struct {
	suite.Suite
	database *bun.DB
	storage  Interface
}

func (test *test) SetupTest() {
	sqlitedb, err := sql.Open(sqliteshim.ShimName, "file:letters?mode=memory&cache=shared")
	test.Require().NoError(err)
	sqlitedb.SetMaxOpenConns(1)

	test.database = bun.NewDB(sqlitedb, sqlitedialect.New())
	storage, err := New(FxArgs{
		SQLiteClient: &sqliteclient.SQLiteClient{DB: test.database},
	})
	test.Require().NoError(err)
	test.storage = storage
}

func (test *test) TearDownTest() {
	test.NoError(test.database.Close())
}

func (test *test) TestCreateAndGetOne() {
	ctx := context.Background()
	createdAt := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)
	expect := domain.Letter{
		Type:      domain.LetterTypePrivate,
		GuildID:   "guild-id",
		UserID:    "user-id",
		MessageID: "message-id",
		ChannelID: "channel-id",
		AuthorID:  "author-id",
		Content:   "A small note",
		CreatedAt: createdAt,
	}

	created, err := test.storage.CreateOne(ctx, expect)
	test.Require().NoError(err)
	test.NotZero(created.ID)
	expect.ID = created.ID
	test.Equal(expect, *created)

	actual, err := test.storage.GetOne(ctx, expect.GuildID, expect.MessageID, expect.UserID)
	test.NoError(err)
	actual.CreatedAt = actual.CreatedAt.UTC()
	test.Equal(created, actual)
}

func (test *test) TestGetOneNotFound() {
	actual, err := test.storage.GetOne(context.Background(), "guild-id", "message-id", "user-id")
	test.Nil(actual)
	test.Error(err)
	test.True(core.IsCode(err, repoerrors.CodeSqlNoRows))
}

func (test *test) TestDeleteOne() {
	ctx := context.Background()
	created, err := test.storage.CreateOne(ctx, domain.Letter{
		Type:      domain.LetterTypePublic,
		GuildID:   "guild-id",
		UserID:    "user-id",
		MessageID: "message-id",
		ChannelID: "channel-id",
		AuthorID:  "author-id",
		Content:   "A public note",
	})
	test.Require().NoError(err)

	deleted, err := test.storage.DeleteOne(ctx, created.GuildID, created.MessageID, created.UserID)
	test.NoError(err)
	created.CreatedAt = created.CreatedAt.UTC()
	deleted.CreatedAt = deleted.CreatedAt.UTC()
	test.Equal(created, deleted)

	actual, err := test.storage.GetOne(ctx, created.GuildID, created.MessageID, created.UserID)
	test.Nil(actual)
	test.True(core.IsCode(err, repoerrors.CodeSqlNoRows))
}

func (test *test) TestDeleteOneNotFound() {
	actual, err := test.storage.DeleteOne(context.Background(), "guild-id", "message-id", "user-id")
	test.Nil(actual)
	test.Error(err)
	test.True(core.IsCode(err, repoerrors.CodeSqlNoRows))
}

func TestRunner(t *testing.T) {
	suite.Run(t, new(test))
}
