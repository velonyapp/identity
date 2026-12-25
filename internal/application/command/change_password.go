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

type ChangePassword struct {
	UserID          string
	CurrentPassword string
	NewPassword     string
}

type ChangePasswordResult struct {
	Authentication common.AuthenticationResult
}

func (ChangePassword) resultType() ChangePasswordResult {
	return ChangePasswordResult{}
}

type ChangePasswordHandler Handler[ChangePassword, ChangePasswordResult]

type changePasswordHandler struct {
	authenticationRepo repo.Authentication
	unitOfWork         port.UnitOfWork
	passwordManager    port.PasswordManager
}

func NewChangePasswordHandler(
	authenticationRepo repo.Authentication,
	unitOfWork port.UnitOfWork,
	passwordManager port.PasswordManager,
) ChangePasswordHandler {
	return &changePasswordHandler{
		authenticationRepo: authenticationRepo,
		unitOfWork:         unitOfWork,
		passwordManager:    passwordManager,
	}
}

func (h *changePasswordHandler) Handle(
	ctx context.Context,
	cmd ChangePassword,
) (ChangePasswordResult, error) {
	userID, _ := vo.NewUserID(cmd.UserID)

	authentication, err := h.authenticationRepo.FindByUserID(ctx, userID)
	if err != nil {
		return ChangePasswordResult{}, err
	}
	if authentication == nil {
		return ChangePasswordResult{}, common.ErrUserNotFound
	}
	if !authentication.HasLocalStrategy() {
		return ChangePasswordResult{}, common.ErrPasswordNotSet
	}

	currentPassword, err := vo.NewPassword(cmd.CurrentPassword)
	if err != nil {
		return ChangePasswordResult{}, common.ErrInvalidCurrentPassword
	}

	if err := h.passwordManager.Verify(ctx, currentPassword, authentication.LocalStrategy().PasswordHash()); err != nil {
		if errors.Is(err, port.ErrPasswordMismatch) {
			return ChangePasswordResult{}, common.ErrInvalidCurrentPassword
		}

		return ChangePasswordResult{}, err
	}

	newPassword, err := vo.NewPassword(cmd.NewPassword)
	if err != nil {
		return ChangePasswordResult{}, common.ErrInvalidPassword
	}

	newPasswordHash, err := h.passwordManager.Hash(ctx, newPassword)
	if err != nil {
		return ChangePasswordResult{}, err
	}

	localStrategy := vo.NewLocalStrategy(newPasswordHash)
	if err := authentication.ChangeLocalStrategy(localStrategy); err != nil {
		if errors.Is(err, entity.ErrLocalStrategyNotSet) {
			return ChangePasswordResult{}, common.ErrPasswordNotSet
		}

		return ChangePasswordResult{}, err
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
		return ChangePasswordResult{}, err
	}

	oauthStrategies := authentication.OAuthStrategies()
	oauthProviders := make([]string, len(oauthStrategies))
	for i, s := range oauthStrategies {
		oauthProviders[i] = s.Provider().String()
	}

	return ChangePasswordResult{
		Authentication: common.AuthenticationResult{
			UserID:         authentication.UserID().String(),
			PasswordSet:    authentication.HasLocalStrategy(),
			OAuthProviders: oauthProviders,
		},
	}, nil
}
