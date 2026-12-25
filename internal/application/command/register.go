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

type Register struct {
	Username  string
	Password  string
	UserAgent string
	IPAddress string
}

type RegisterResult struct {
	UserID                 string
	SessionID              string
	AccessToken            string
	RefreshToken           string
	AccessTokenExpireTime  time.Time
	RefreshTokenExpireTime time.Time
}

func (Register) resultType() RegisterResult {
	return RegisterResult{}
}

type RegisterHandler Handler[Register, RegisterResult]

type registerHandler struct {
	c                   *conf.Auth
	userRepo            repo.User
	authenticationRepo  repo.Authentication
	sessionRepo         repo.Session
	unitOfWork          port.UnitOfWork
	passwordManager     port.PasswordManager
	accessTokenManager  port.AccessTokenManager
	sessionTokenManager port.SessionTokenManager
}

func NewRegisterHandler(
	c *conf.Auth,
	userRepo repo.User,
	authenticationRepo repo.Authentication,
	sessionRepo repo.Session,
	unitOfWork port.UnitOfWork,
	passwordManager port.PasswordManager,
	accessTokenManager port.AccessTokenManager,
	sessionTokenManager port.SessionTokenManager,
) RegisterHandler {
	return &registerHandler{
		c:                   c,
		userRepo:            userRepo,
		authenticationRepo:  authenticationRepo,
		sessionRepo:         sessionRepo,
		unitOfWork:          unitOfWork,
		passwordManager:     passwordManager,
		accessTokenManager:  accessTokenManager,
		sessionTokenManager: sessionTokenManager,
	}
}

func (h *registerHandler) Handle(
	ctx context.Context,
	cmd Register,
) (RegisterResult, error) {
	now := time.Now().UTC()

	username, err := vo.NewUsername(cmd.Username)
	if err != nil {
		return RegisterResult{}, common.ErrInvalidUsername
	}
	password, err := vo.NewPassword(cmd.Password)
	if err != nil {
		return RegisterResult{}, common.ErrInvalidPassword
	}
	passwordHash, err := h.passwordManager.Hash(ctx, password)
	if err != nil {
		return RegisterResult{}, err
	}

	user := entity.NewUser(
		username,
		now,
	)

	authentication := entity.NewAuthenticationWithLocalStrategy(
		user.ID(),
		vo.NewLocalStrategy(passwordHash),
	)

	sessionToken, err := h.sessionTokenManager.Generate(ctx)
	if err != nil {
		return RegisterResult{}, err
	}
	sessionTokenHash, err := h.sessionTokenManager.Hash(ctx, sessionToken)
	if err != nil {
		return RegisterResult{}, err
	}

	var userAgent *vo.UserAgent
	if value, err := vo.NewUserAgent(cmd.UserAgent); err == nil {
		userAgent = &value
	}

	var ipAddress *vo.IPAddress
	if value, err := vo.NewIPAddress(cmd.IPAddress); err == nil {
		ipAddress = &value
	}

	session := entity.NewSession(
		user.ID(),
		sessionTokenHash,
		userAgent,
		ipAddress,
		h.c.RefreshToken.Ttl.AsDuration(),
		now,
	)

	accessToken, accessTokenExpireTime, err := h.accessTokenManager.Generate(ctx, user.ID(), session.ID())
	if err != nil {
		return RegisterResult{}, err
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

		if err := h.authenticationRepo.Save(ctx, authentication); err != nil {
			if errors.Is(err, repo.ErrAuthenticationVersionConflict) {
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
		return RegisterResult{}, err
	}

	return RegisterResult{
		UserID:                 user.ID().String(),
		SessionID:              session.ID().String(),
		AccessToken:            accessToken,
		RefreshToken:           refreshToken,
		AccessTokenExpireTime:  accessTokenExpireTime,
		RefreshTokenExpireTime: session.ExpireTime(),
	}, nil
}
