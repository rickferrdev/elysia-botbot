package letters

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/rickferrdev/elysia-botbot/internal/core"
	"github.com/rickferrdev/elysia-botbot/internal/core/domain"
	"github.com/rickferrdev/elysia-botbot/internal/outbound/databases/repoerrors"
	"github.com/rickferrdev/elysia-botbot/internal/outbound/databases/repositories/dbletters"
	"github.com/rickferrdev/elysia-botbot/internal/platform/cache"
	"go.uber.org/fx"
)

var Provide = fx.Provide(fx.Annotate(New, fx.As(new(Interface))))

var (
	ErrLetterNotFound         = errors.New("letter not found")
	ErrStorageOperationFailed = errors.New("storage operation failed")
)

type (
	Service struct {
		cache   cache.Interface
		logger  *slog.Logger
		storage dbletters.Interface
	}

	FxArgs struct {
		fx.In

		Cache     cache.Interface
		Logger    *slog.Logger
		DBLetters dbletters.Interface
	}
)

type Interface interface {
	ObtainOne(ctx context.Context, guildID, messageID, userID string) (*domain.Letter, error)
	CreateOne(ctx context.Context, letter domain.Letter) (*domain.Letter, error)
	DeleteOne(ctx context.Context, guildID, messageID, userID string) (*domain.Letter, error)
}

func New(args FxArgs) *Service {
	service := Service{
		cache:   args.Cache,
		storage: args.DBLetters,
		logger:  args.Logger,
	}

	return &service
}

func (service *Service) ObtainOne(ctx context.Context, guildID, messageID, userID string) (*domain.Letter, error) {
	letter, err := service.storage.GetOne(ctx, guildID, messageID, userID)
	if err != nil {
		if core.IsCode(err, repoerrors.CodeSqlNoRows) {
			return nil, ErrLetterNotFound
		}
		return nil, fmt.Errorf("%w: %w", ErrStorageOperationFailed, err)
	}
	return letter, nil
}

func (service *Service) CreateOne(ctx context.Context, letter domain.Letter) (*domain.Letter, error) {
	data, err := service.storage.CreateOne(ctx, letter)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrStorageOperationFailed, err)
	}
	return data, nil
}

func (service *Service) DeleteOne(ctx context.Context, guildID, messageID, userID string) (*domain.Letter, error) {
	letter, err := service.storage.DeleteOne(ctx, guildID, messageID, userID)
	if err != nil {
		if core.IsCode(err, repoerrors.CodeSqlNoRows) {
			return nil, ErrLetterNotFound
		}
		return nil, fmt.Errorf("%w: %w", ErrStorageOperationFailed, err)
	}
	return letter, nil
}
