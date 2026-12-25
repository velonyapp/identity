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

type SetPassword struct {
	UserID   string
	Password string
}

type SetPasswordResult struct {
	Authentication common.AuthenticationResult
}

func (SetPassword) resultType() SetPasswordResult {
	return SetPasswordResult{}
}

type SetPasswordHandler Handler[SetPassword, SetPasswordResult]

type setPasswordHandler struct {
	userRepo        repo.User
	unitOfWork      port.UnitOfWork
	passwordManager port.PasswordManager
}

func NewSetPasswordHandler(
	userRepo repo.User,
	unitOfWork port.UnitOfWork,
	passwordManager port.PasswordManager,
) SetPasswordHandler {
	return &setPasswordHandler{
		userRepo:        userRepo,
		unitOfWork:      unitOfWork,
		passwordManager: passwordManager,
	}
}

func (h *setPasswordHandler) Handle(
	ctx context.Context,
	cmd SetPassword,
) (SetPasswordResult, error) {
	userID, _ := vo.NewUserID(cmd.UserID)

	user, err := h.userRepo.FindByID(ctx, userID)
	if err != nil {
		return SetPasswordResult{}, err
	}
	if user == nil {
		return SetPasswordResult{}, common.ErrUserNotFound
	}
	if user.HasLocalAuthStrategy() {
		return SetPasswordResult{}, common.ErrPasswordAlreadySet
	}

	password, err := vo.NewPassword(cmd.Password)
	if err != nil {
		return SetPasswordResult{}, common.ErrInvalidPassword
	}

	passwordHash, err := h.passwordManager.Hash(ctx, password)
	if err != nil {
		return SetPasswordResult{}, err
	}

	localAuthStrategy := vo.NewLocalAuthStrategy(passwordHash)
	if err := user.SetLocalAuthStrategy(localAuthStrategy); err != nil {
		if errors.Is(err, entity.ErrLocalAuthStrategyAlreadySet) {
			return SetPasswordResult{}, common.ErrPasswordAlreadySet
		}

		return SetPasswordResult{}, err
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
		return SetPasswordResult{}, err
	}

	oauthStrategies := user.OAuthAuthStrategies()
	oauthProviders := make([]string, len(oauthStrategies))
	for i, s := range oauthStrategies {
		oauthProviders[i] = s.Provider().String()
	}

	return SetPasswordResult{
		Authentication: common.AuthenticationResult{
			UserID:         user.ID().String(),
			PasswordSet:    user.HasLocalAuthStrategy(),
			OAuthProviders: oauthProviders,
		},
	}, nil
}
