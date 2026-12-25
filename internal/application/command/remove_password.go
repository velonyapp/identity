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

type RemovePassword struct {
	UserID          string
	CurrentPassword string
}

type RemovePasswordResult struct {
	Authentication common.AuthenticationResult
}

func (RemovePassword) resultType() RemovePasswordResult {
	return RemovePasswordResult{}
}

type RemovePasswordHandler Handler[RemovePassword, RemovePasswordResult]

type removePasswordHandler struct {
	authenticationRepo repo.Authentication
	unitOfWork         port.UnitOfWork
	passwordManager    port.PasswordManager
}

func NewRemovePasswordHandler(
	authenticationRepo repo.Authentication,
	unitOfWork port.UnitOfWork,
	passwordManager port.PasswordManager,
) RemovePasswordHandler {
	return &removePasswordHandler{
		authenticationRepo: authenticationRepo,
		unitOfWork:         unitOfWork,
		passwordManager:    passwordManager,
	}
}

func (h *removePasswordHandler) Handle(
	ctx context.Context,
	cmd RemovePassword,
) (RemovePasswordResult, error) {
	userID, _ := vo.NewUserID(cmd.UserID)

	authentication, err := h.authenticationRepo.FindByUserID(ctx, userID)
	if err != nil {
		return RemovePasswordResult{}, err
	}
	if authentication == nil {
		return RemovePasswordResult{}, common.ErrUserNotFound
	}
	if !authentication.HasLocalStrategy() {
		return RemovePasswordResult{}, common.ErrPasswordNotSet
	}

	currentPassword, err := vo.NewPassword(cmd.CurrentPassword)
	if err != nil {
		return RemovePasswordResult{}, common.ErrInvalidCurrentPassword
	}

	if err := h.passwordManager.Verify(ctx, currentPassword, authentication.LocalStrategy().PasswordHash()); err != nil {
		if errors.Is(err, port.ErrPasswordMismatch) {
			return RemovePasswordResult{}, common.ErrInvalidCurrentPassword
		}

		return RemovePasswordResult{}, err
	}

	if err := authentication.RemoveLocalStrategy(); err != nil {
		if errors.Is(err, entity.ErrLocalStrategyNotSet) {
			return RemovePasswordResult{}, common.ErrPasswordNotSet
		}
		if errors.Is(err, entity.ErrCannotRemoveLastStrategy) {
			return RemovePasswordResult{}, common.ErrCannotRemoveLastAuthStrategy
		}

		return RemovePasswordResult{}, err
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
		return RemovePasswordResult{}, err
	}

	oauthStrategies := authentication.OAuthStrategies()
	oauthProviders := make([]string, len(oauthStrategies))
	for i, s := range oauthStrategies {
		oauthProviders[i] = s.Provider().String()
	}

	return RemovePasswordResult{
		Authentication: common.AuthenticationResult{
			UserID:         authentication.UserID().String(),
			PasswordSet:    authentication.HasLocalStrategy(),
			OAuthProviders: oauthProviders,
		},
	}, nil
}
