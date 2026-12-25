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
	Authentication common.AuthenticationResult
}

func (UnlinkOAuthProvider) resultType() UnlinkOAuthProviderResult {
	return UnlinkOAuthProviderResult{}
}

type UnlinkOAuthProviderHandler Handler[UnlinkOAuthProvider, UnlinkOAuthProviderResult]

type unlinkOAuthProviderHandler struct {
	authenticationRepo repo.Authentication
	unitOfWork         port.UnitOfWork
}

func NewUnlinkOAuthProviderHandler(
	authenticationRepo repo.Authentication,
	unitOfWork port.UnitOfWork,
) UnlinkOAuthProviderHandler {
	return &unlinkOAuthProviderHandler{
		authenticationRepo: authenticationRepo,
		unitOfWork:         unitOfWork,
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

	authentication, err := h.authenticationRepo.FindByUserID(ctx, userID)
	if err != nil {
		return UnlinkOAuthProviderResult{}, err
	}
	if authentication == nil {
		return UnlinkOAuthProviderResult{}, common.ErrUserNotFound
	}

	if err := authentication.UnlinkOAuthStrategy(provider); err != nil {
		if errors.Is(err, entity.ErrOAuthStrategyNotSet) {
			return UnlinkOAuthProviderResult{}, common.ErrOAuthProviderNotLinked
		}
		if errors.Is(err, entity.ErrCannotRemoveLastStrategy) {
			return UnlinkOAuthProviderResult{}, common.ErrCannotRemoveLastAuthStrategy
		}

		return UnlinkOAuthProviderResult{}, err
	}

	if err := h.unitOfWork.Do(ctx, func(ctx context.Context) error {
		if err := h.authenticationRepo.Save(ctx, authentication); err != nil {
			if errors.Is(err, repo.ErrAuthenticationVersionConflict) {
				return common.ErrVersionConflict
			}

			return err
		}

		return nil
	}); err != nil {
		return UnlinkOAuthProviderResult{}, err
	}

	oauthStrategies := authentication.OAuthStrategies()
	oauthProviders := make([]string, len(oauthStrategies))
	for i, s := range oauthStrategies {
		oauthProviders[i] = s.Provider().String()
	}

	return UnlinkOAuthProviderResult{
		Authentication: common.AuthenticationResult{
			UserID:         authentication.UserID().String(),
			PasswordSet:    authentication.HasLocalStrategy(),
			OAuthProviders: oauthProviders,
		},
	}, nil
}
