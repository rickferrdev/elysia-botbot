package letters

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/rickferrdev/elysia-botbot/internal/core/domain"
	"github.com/rickferrdev/elysia-botbot/internal/outbound/databases/repoerrors"
	mock_dbletters "github.com/rickferrdev/elysia-botbot/internal/outbound/databases/repositories/dbletters/mocks"
	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"
)

type test struct {
	suite.Suite
	storage *mock_dbletters.MockInterface
	service *Service
}

func (test *test) SetupTest() {
	controller := gomock.NewController(test.T())
	test.storage = mock_dbletters.NewMockInterface(controller)
	test.service = New(FxArgs{
		Logger:    slog.New(slog.NewTextHandler(io.Discard, nil)),
		DBLetters: test.storage,
	})
}

func (test *test) TestObtainOne() {
	ctx := context.Background()
	expect := &domain.Letter{
		ID:        1,
		Type:      domain.LetterTypePrivate,
		GuildID:   "guild-id",
		UserID:    "user-id",
		MessageID: "message-id",
		Content:   "hello",
	}

	test.storage.EXPECT().GetOne(ctx, "guild-id", "message-id", "user-id").Return(expect, nil)

	actual, err := test.service.ObtainOne(ctx, "guild-id", "message-id", "user-id")
	test.NoError(err)
	test.Equal(expect, actual)
}

func (test *test) TestObtainOneNotFound() {
	ctx := context.Background()
	notFound := repoerrors.NewErrorSqlNoRows(sql.ErrNoRows)

	test.storage.EXPECT().GetOne(ctx, "guild-id", "message-id", "user-id").Return(nil, notFound)

	actual, err := test.service.ObtainOne(ctx, "guild-id", "message-id", "user-id")
	test.Nil(actual)
	test.ErrorIs(err, ErrLetterNotFound)
}

func (test *test) TestObtainOneStorageFailure() {
	ctx := context.Background()
	storageErr := errors.New("storage unavailable")

	test.storage.EXPECT().GetOne(ctx, "guild-id", "message-id", "user-id").Return(nil, storageErr)

	actual, err := test.service.ObtainOne(ctx, "guild-id", "message-id", "user-id")
	test.Nil(actual)
	test.ErrorIs(err, ErrStorageOperationFailed)
	test.ErrorIs(err, storageErr)
}

func (test *test) TestCreateOne() {
	ctx := context.Background()
	letter := domain.Letter{GuildID: "guild-id", UserID: "user-id", MessageID: "message-id"}
	expect := &domain.Letter{ID: 1, GuildID: "guild-id", UserID: "user-id", MessageID: "message-id"}

	test.storage.EXPECT().CreateOne(ctx, letter).Return(expect, nil)

	actual, err := test.service.CreateOne(ctx, letter)
	test.NoError(err)
	test.Equal(expect, actual)
}

func (test *test) TestCreateOneStorageFailure() {
	ctx := context.Background()
	letter := domain.Letter{GuildID: "guild-id", UserID: "user-id", MessageID: "message-id"}
	storageErr := errors.New("storage unavailable")

	test.storage.EXPECT().CreateOne(ctx, letter).Return(nil, storageErr)

	actual, err := test.service.CreateOne(ctx, letter)
	test.Nil(actual)
	test.ErrorIs(err, ErrStorageOperationFailed)
	test.ErrorIs(err, storageErr)
}

func (test *test) TestDeleteOne() {
	ctx := context.Background()
	expect := &domain.Letter{ID: 1, GuildID: "guild-id", UserID: "user-id", MessageID: "message-id"}

	test.storage.EXPECT().DeleteOne(ctx, "guild-id", "message-id", "user-id").Return(expect, nil)

	actual, err := test.service.DeleteOne(ctx, "guild-id", "message-id", "user-id")
	test.NoError(err)
	test.Equal(expect, actual)
}

func (test *test) TestDeleteOneNotFound() {
	ctx := context.Background()
	notFound := repoerrors.NewErrorSqlNoRows(sql.ErrNoRows)

	test.storage.EXPECT().DeleteOne(ctx, "guild-id", "message-id", "user-id").Return(nil, notFound)

	actual, err := test.service.DeleteOne(ctx, "guild-id", "message-id", "user-id")
	test.Nil(actual)
	test.ErrorIs(err, ErrLetterNotFound)
}

func (test *test) TestDeleteOneStorageFailure() {
	ctx := context.Background()
	storageErr := errors.New("storage unavailable")

	test.storage.EXPECT().DeleteOne(ctx, "guild-id", "message-id", "user-id").Return(nil, storageErr)

	actual, err := test.service.DeleteOne(ctx, "guild-id", "message-id", "user-id")
	test.Nil(actual)
	test.ErrorIs(err, ErrStorageOperationFailed)
	test.ErrorIs(err, storageErr)
}

func TestRunner(t *testing.T) {
	suite.Run(t, new(test))
}
