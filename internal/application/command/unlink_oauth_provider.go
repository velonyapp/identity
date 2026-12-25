package command

import (
	"context"
	"errors"

	"github.com/velonyapp/identity/internal/application/common"
	"github.com/velonyapp/identity/internal/application/port"
	"github.com/velonyapp/identity/internal/domain/entity"
	"github.com/velonyapp/identity/internal/domain/repo"
	"github.com/velonyapp/identity/internal/domain/vo"
)

type UnlinkOAuthProvider struct {
	UserID   string
	Provider string
}

type UnlinkOAuthProviderResult struct {
	Authentication common.UserAuthenticationResult
}

func (UnlinkOAuthProvider) resultType() UnlinkOAuthProviderResult {
	return UnlinkOAuthProviderResult{}
}

type UnlinkOAuthProviderHandler Handler[UnlinkOAuthProvider, UnlinkOAuthProviderResult]

type unlinkOAuthProviderHandler struct {
	userRepo   repo.User
	unitOfWork port.UnitOfWork
}

func NewUnlinkOAuthProviderHandler(
	userRepo repo.User,
	unitOfWork port.UnitOfWork,
) UnlinkOAuthProviderHandler {
	return &unlinkOAuthProviderHandler{
		userRepo:   userRepo,
		unitOfWork: unitOfWork,
	}
}

func (h *unlinkOAuthProviderHandler) Handle(
	ctx context.Context,
	cmd UnlinkOAuthProvider,
) (UnlinkOAuthProviderResult, error) {
	userID, _ := vo.NewUserID(cmd.UserID)

	provider, err := vo.NewOAuthProvider(cmd.Provider)
	if err != nil {
		return UnlinkOAuthProviderResult{}, common.ErrInvalidOAuthProvider
	}

	user, err := h.userRepo.FindByID(ctx, userID)
	if err != nil {
		return UnlinkOAuthProviderResult{}, err
	}
	if user == nil {
		return UnlinkOAuthProviderResult{}, common.ErrUserNotFound
	}

	if err := user.UnlinkOAuthAuthStrategy(provider); err != nil {
		if errors.Is(err, entity.ErrOAuthAuthStrategyNotSet) {
			return UnlinkOAuthProviderResult{}, common.ErrOAuthProviderNotLinked
		}
		if errors.Is(err, entity.ErrCannotRemoveLastAuthStrategy) {
			return UnlinkOAuthProviderResult{}, common.ErrCannotRemoveLastAuthStrategy
		}

		return UnlinkOAuthProviderResult{}, err
	}

	if err := h.unitOfWork.Do(ctx, func(ctx context.Context) error {
		if err := h.userRepo.Save(ctx, user); err != nil {
			if errors.Is(err, repo.ErrUserVersionConflict) {
				return common.ErrVersionConflict
			}

			return err
		}

		return nil
	}); err != nil {
		return UnlinkOAuthProviderResult{}, err
	}

	oauthStrategies := user.OAuthAuthStrategies()
	oauthProviders := make([]string, len(oauthStrategies))
	for i, s := range oauthStrategies {
		oauthProviders[i] = s.Provider().String()
	}

	return UnlinkOAuthProviderResult{
		Authentication: common.UserAuthenticationResult{
			UserID:         user.ID().String(),
			PasswordSet:    user.HasLocalAuthStrategy(),
			OAuthProviders: oauthProviders,
		},
	}, nil
}
