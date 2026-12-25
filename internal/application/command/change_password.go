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
	userRepo        repo.User
	unitOfWork      port.UnitOfWork
	passwordManager port.PasswordManager
}

func NewChangePasswordHandler(
	userRepo repo.User,
	unitOfWork port.UnitOfWork,
	passwordManager port.PasswordManager,
) ChangePasswordHandler {
	return &changePasswordHandler{
		userRepo:        userRepo,
		unitOfWork:      unitOfWork,
		passwordManager: passwordManager,
	}
}

func (h *changePasswordHandler) Handle(
	ctx context.Context,
	cmd ChangePassword,
) (ChangePasswordResult, error) {
	userID, _ := vo.NewUserID(cmd.UserID)

	user, err := h.userRepo.FindByID(ctx, userID)
	if err != nil {
		return ChangePasswordResult{}, err
	}
	if user == nil {
		return ChangePasswordResult{}, common.ErrUserNotFound
	}
	if !user.HasLocalAuthStrategy() {
		return ChangePasswordResult{}, common.ErrPasswordNotSet
	}

	currentPassword, err := vo.NewPassword(cmd.CurrentPassword)
	if err != nil {
		return ChangePasswordResult{}, common.ErrInvalidCurrentPassword
	}

	if err := h.passwordManager.Verify(ctx, currentPassword, user.LocalAuthStrategy().PasswordHash()); err != nil {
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

	localAuthStrategy := vo.NewLocalAuthStrategy(newPasswordHash)
	if err := user.ChangeLocalAuthStrategy(localAuthStrategy); err != nil {
		if errors.Is(err, entity.ErrLocalAuthStrategyNotSet) {
			return ChangePasswordResult{}, common.ErrPasswordNotSet
		}

		return ChangePasswordResult{}, err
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
		return ChangePasswordResult{}, err
	}

	oauthStrategies := user.OAuthAuthStrategies()
	oauthProviders := make([]string, len(oauthStrategies))
	for i, s := range oauthStrategies {
		oauthProviders[i] = s.Provider().String()
	}

	return ChangePasswordResult{
		Authentication: common.AuthenticationResult{
			UserID:         user.ID().String(),
			PasswordSet:    user.HasLocalAuthStrategy(),
			OAuthProviders: oauthProviders,
		},
	}, nil
}
