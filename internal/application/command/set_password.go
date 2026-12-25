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
	authenticationRepo repo.Authentication
	unitOfWork         port.UnitOfWork
	passwordManager    port.PasswordManager
}

func NewSetPasswordHandler(
	authenticationRepo repo.Authentication,
	unitOfWork port.UnitOfWork,
	passwordManager port.PasswordManager,
) SetPasswordHandler {
	return &setPasswordHandler{
		authenticationRepo: authenticationRepo,
		unitOfWork:         unitOfWork,
		passwordManager:    passwordManager,
	}
}

func (h *setPasswordHandler) Handle(
	ctx context.Context,
	cmd SetPassword,
) (SetPasswordResult, error) {
	userID, _ := vo.NewUserID(cmd.UserID)

	authentication, err := h.authenticationRepo.FindByUserID(ctx, userID)
	if err != nil {
		return SetPasswordResult{}, err
	}
	if authentication == nil {
		return SetPasswordResult{}, common.ErrUserNotFound
	}
	if authentication.HasLocalStrategy() {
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

	localStrategy := vo.NewLocalStrategy(passwordHash)
	if err := authentication.SetLocalStrategy(localStrategy); err != nil {
		if errors.Is(err, entity.ErrLocalStrategyAlreadySet) {
			return SetPasswordResult{}, common.ErrPasswordAlreadySet
		}

		return SetPasswordResult{}, err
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
		return SetPasswordResult{}, err
	}

	oauthStrategies := authentication.OAuthStrategies()
	oauthProviders := make([]string, len(oauthStrategies))
	for i, s := range oauthStrategies {
		oauthProviders[i] = s.Provider().String()
	}

	return SetPasswordResult{
		Authentication: common.AuthenticationResult{
			UserID:         authentication.UserID().String(),
			PasswordSet:    authentication.HasLocalStrategy(),
			OAuthProviders: oauthProviders,
		},
	}, nil
}
