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

var ErrInvalidCredentials = errors.New("invalid credentials")

type Login struct {
	Identity  string
	Password  string
	UserAgent string
	IPAddress string
}

type LoginResult struct {
	UserID                 string
	SessionID              string
	AccessToken            string
	RefreshToken           string
	AccessTokenExpireTime  time.Time
	RefreshTokenExpireTime time.Time
}

func (Login) resultType() LoginResult {
	return LoginResult{}
}

type LoginHandler Handler[Login, LoginResult]

type loginHandler struct {
	c                   *conf.Auth
	userRepo            repo.User
	authenticationRepo  repo.Authentication
	sessionRepo         repo.Session
	unitOfWork          port.UnitOfWork
	passwordManager     port.PasswordManager
	accessTokenManager  port.AccessTokenManager
	sessionTokenManager port.SessionTokenManager
}

func NewLoginHandler(
	c *conf.Auth,
	userRepo repo.User,
	authenticationRepo repo.Authentication,
	sessionRepo repo.Session,
	unitOfWork port.UnitOfWork,
	passwordManager port.PasswordManager,
	accessTokenManager port.AccessTokenManager,
	sessionTokenManager port.SessionTokenManager,
) LoginHandler {
	return &loginHandler{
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

func (h *loginHandler) Handle(
	ctx context.Context,
	cmd Login,
) (LoginResult, error) {
	now := time.Now().UTC()

	username, _ := vo.NewUsername(cmd.Identity)
	email, _ := vo.NewEmail(cmd.Identity)

	user, err := h.userRepo.FindByUsername(ctx, username)
	if err != nil {
		return LoginResult{}, err
	}
	if user == nil {
		user, err = h.userRepo.FindByEmail(ctx, email)
		if err != nil {
			return LoginResult{}, err
		}
	}
	if user == nil {
		return LoginResult{}, ErrInvalidCredentials
	}

	authentication, err := h.authenticationRepo.FindByUserID(ctx, user.ID())
	if err != nil {
		return LoginResult{}, err
	}
	if authentication == nil || !authentication.HasLocalStrategy() {
		return LoginResult{}, ErrInvalidCredentials
	}

	password, _ := vo.NewPassword(cmd.Password)

	if err := h.passwordManager.Verify(ctx, password, authentication.LocalStrategy().PasswordHash()); err != nil {
		return LoginResult{}, ErrInvalidCredentials
	}

	sessionToken, err := h.sessionTokenManager.Generate(ctx)
	if err != nil {
		return LoginResult{}, err
	}
	sessionTokenHash, err := h.sessionTokenManager.Hash(ctx, sessionToken)
	if err != nil {
		return LoginResult{}, err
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
		return LoginResult{}, err
	}
	refreshToken := sessionToken.String()

	if err := h.unitOfWork.Do(ctx, func(ctx context.Context) error {
		if err := h.sessionRepo.Save(ctx, session); err != nil {
			if errors.Is(err, repo.ErrSessionVersionConflict) {
				return common.ErrVersionConflict
			}

			return err
		}

		return nil
	}); err != nil {
		return LoginResult{}, err
	}

	return LoginResult{
		UserID:                 user.ID().String(),
		SessionID:              session.ID().String(),
		AccessToken:            accessToken,
		RefreshToken:           refreshToken,
		AccessTokenExpireTime:  accessTokenExpireTime,
		RefreshTokenExpireTime: session.ExpireTime(),
	}, nil
}
