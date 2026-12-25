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
	userRepo        repo.User
	unitOfWork      port.UnitOfWork
	passwordManager port.PasswordManager
}

func NewRemovePasswordHandler(
	userRepo repo.User,
	unitOfWork port.UnitOfWork,
	passwordManager port.PasswordManager,
) RemovePasswordHandler {
	return &removePasswordHandler{
		userRepo:        userRepo,
		unitOfWork:      unitOfWork,
		passwordManager: passwordManager,
	}
}

func (h *removePasswordHandler) Handle(
	ctx context.Context,
	cmd RemovePassword,
) (RemovePasswordResult, error) {
	userID, _ := vo.NewUserID(cmd.UserID)

	user, err := h.userRepo.FindByID(ctx, userID)
	if err != nil {
		return RemovePasswordResult{}, err
	}
	if user == nil {
		return RemovePasswordResult{}, common.ErrUserNotFound
	}
	if !user.HasLocalAuthStrategy() {
		return RemovePasswordResult{}, common.ErrPasswordNotSet
	}

	currentPassword, err := vo.NewPassword(cmd.CurrentPassword)
	if err != nil {
		return RemovePasswordResult{}, common.ErrInvalidCurrentPassword
	}

	if err := h.passwordManager.Verify(ctx, currentPassword, user.LocalAuthStrategy().PasswordHash()); err != nil {
		if errors.Is(err, port.ErrPasswordMismatch) {
			return RemovePasswordResult{}, common.ErrInvalidCurrentPassword
		}

		return RemovePasswordResult{}, err
	}

	if err := user.RemoveLocalAuthStrategy(); err != nil {
		if errors.Is(err, entity.ErrLocalAuthStrategyNotSet) {
			return RemovePasswordResult{}, common.ErrPasswordNotSet
		}
		if errors.Is(err, entity.ErrCannotRemoveLastAuthStrategy) {
			return RemovePasswordResult{}, common.ErrCannotRemoveLastAuthStrategy
		}

		return RemovePasswordResult{}, err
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
		return RemovePasswordResult{}, err
	}

	oauthStrategies := user.OAuthAuthStrategies()
	oauthProviders := make([]string, len(oauthStrategies))
	for i, s := range oauthStrategies {
		oauthProviders[i] = s.Provider().String()
	}

	return RemovePasswordResult{
		Authentication: common.AuthenticationResult{
			UserID:         user.ID().String(),
			PasswordSet:    user.HasLocalAuthStrategy(),
			OAuthProviders: oauthProviders,
		},
	}, nil
}
