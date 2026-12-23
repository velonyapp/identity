package command

import (
	"context"
	"errors"
	"time"

	"github.com/velonyapp/identity/internal/application/common"
	"github.com/velonyapp/identity/internal/application/port"
	"github.com/velonyapp/identity/internal/conf"
	"github.com/velonyapp/identity/internal/domain/entity"
	"github.com/velonyapp/identity/internal/domain/repo"
	"github.com/velonyapp/identity/internal/domain/vo"
)

type RegisterUser struct {
	Username string
	Password string
}

type RegisterUserResult struct {
	AccessToken            string
	RefreshToken           string
	AccessTokenExpireTime  time.Time
	RefreshTokenExpireTime time.Time
}

func (RegisterUser) resultType() RegisterUserResult {
	return RegisterUserResult{}
}

type RegisterUserHandler Handler[RegisterUser, RegisterUserResult]

type registerUserHandler struct {
	c                   *conf.Auth
	userRepo            repo.User
	sessionRepo         repo.Session
	unitOfWork          port.UnitOfWork
	passwordManager     port.PasswordManager
	accessTokenManager  port.AccessTokenManager
	sessionTokenManager port.SessionTokenManager
}

func NewRegisterUserHandler(
	c *conf.Auth,
	userRepo repo.User,
	sessionRepo repo.Session,
	unitOfWork port.UnitOfWork,
	passwordManager port.PasswordManager,
	accessTokenManager port.AccessTokenManager,
	sessionTokenManager port.SessionTokenManager,
) RegisterUserHandler {
	return &registerUserHandler{
		c:                   c,
		userRepo:            userRepo,
		sessionRepo:         sessionRepo,
		unitOfWork:          unitOfWork,
		passwordManager:     passwordManager,
		accessTokenManager:  accessTokenManager,
		sessionTokenManager: sessionTokenManager,
	}
}

func (h *registerUserHandler) Handle(
	ctx context.Context,
	cmd RegisterUser,
) (RegisterUserResult, error) {
	now := time.Now().UTC()

	username, err := vo.NewUsername(cmd.Username)
	if err != nil {
		return RegisterUserResult{}, common.ErrInvalidUsername
	}
	password, err := vo.NewPassword(cmd.Password)
	if err != nil {
		return RegisterUserResult{}, common.ErrInvalidPassword
	}
	passwordHash, err := h.passwordManager.Hash(ctx, password)
	if err != nil {
		return RegisterUserResult{}, err
	}

	user := entity.NewUser(
		username,
		now,
	)

	localAuthStrategy := vo.NewLocalAuthStrategy(passwordHash)
	if err := user.ChangeLocalAuthStrategy(localAuthStrategy); err != nil {
		return RegisterUserResult{}, err
	}

	sessionToken, err := h.sessionTokenManager.Generate(ctx)
	if err != nil {
		return RegisterUserResult{}, err
	}
	sessionTokenHash, err := h.sessionTokenManager.Hash(ctx, sessionToken)
	if err != nil {
		return RegisterUserResult{}, err
	}

	session := entity.NewSession(
		user.ID(),
		sessionTokenHash,
		h.c.RefreshToken.Ttl.AsDuration(),
		now,
	)

	accessToken, accessTokenExpireTime, err := h.accessTokenManager.Generate(ctx, user.ID(), session.ID())
	if err != nil {
		return RegisterUserResult{}, err
	}
	refreshToken := sessionToken.String()

	if err := h.unitOfWork.Do(ctx, func(ctx context.Context) error {
		if err := h.userRepo.Save(ctx, user); err != nil {
			if errors.Is(err, repo.ErrUsernameAlreadyExists) {
				return common.ErrUsernameAlreadyExists
			}
			if errors.Is(err, repo.ErrUserVersionConflict) {
				return common.ErrVersionConflict
			}

			return err
		}

		if err := h.sessionRepo.Save(ctx, session); err != nil {
			if errors.Is(err, repo.ErrSessionVersionConflict) {
				return common.ErrVersionConflict
			}

			return err
		}

		return nil
	}); err != nil {
		return RegisterUserResult{}, err
	}

	return RegisterUserResult{
		AccessToken:            accessToken,
		RefreshToken:           refreshToken,
		AccessTokenExpireTime:  accessTokenExpireTime,
		RefreshTokenExpireTime: session.ExpireTime(),
	}, nil
}
