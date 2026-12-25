package command

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"time"

	"github.com/velonyapp/identity/internal/application/common"
	"github.com/velonyapp/identity/internal/application/port"
	"github.com/velonyapp/identity/internal/conf"
	"github.com/velonyapp/identity/internal/domain/entity"
	"github.com/velonyapp/identity/internal/domain/repo"
	"github.com/velonyapp/identity/internal/domain/vo"
)

const maxUsernameGenerateAttempts = 5

type Authenticate struct {
	Provider     string
	Code         string
	RedirectURI  string
	CodeVerifier string
	UserAgent    string
	IPAddress    string
}

type AuthenticateResult struct {
	UserID                 string
	SessionID              string
	AccessToken            string
	RefreshToken           string
	AccessTokenExpireTime  time.Time
	RefreshTokenExpireTime time.Time
	NewUser                bool
}

func (Authenticate) resultType() AuthenticateResult {
	return AuthenticateResult{}
}

type AuthenticateHandler Handler[Authenticate, AuthenticateResult]

type authenticateHandler struct {
	c                   *conf.Auth
	userRepo            repo.User
	sessionRepo         repo.Session
	unitOfWork          port.UnitOfWork
	oauthClient         port.OAuthClient
	accessTokenManager  port.AccessTokenManager
	sessionTokenManager port.SessionTokenManager
}

func NewAuthenticateHandler(
	c *conf.Auth,
	userRepo repo.User,
	sessionRepo repo.Session,
	unitOfWork port.UnitOfWork,
	oauthClient port.OAuthClient,
	accessTokenManager port.AccessTokenManager,
	sessionTokenManager port.SessionTokenManager,
) AuthenticateHandler {
	return &authenticateHandler{
		c:                   c,
		userRepo:            userRepo,
		sessionRepo:         sessionRepo,
		unitOfWork:          unitOfWork,
		oauthClient:         oauthClient,
		accessTokenManager:  accessTokenManager,
		sessionTokenManager: sessionTokenManager,
	}
}

func (h *authenticateHandler) Handle(
	ctx context.Context,
	cmd Authenticate,
) (AuthenticateResult, error) {
	now := time.Now().UTC()

	provider, err := vo.NewOAuthProvider(cmd.Provider)
	if err != nil {
		return AuthenticateResult{}, common.ErrInvalidOAuthProvider
	}

	identity, err := h.oauthClient.ExchangeCode(
		ctx,
		provider,
		cmd.Code,
		cmd.RedirectURI,
		cmd.CodeVerifier,
	)
	if err != nil {
		if errors.Is(err, port.ErrUnsupportedOAuthProvider) {
			return AuthenticateResult{}, common.ErrInvalidOAuthProvider
		}
		if errors.Is(err, port.ErrInvalidOAuthRedirectURI) {
			return AuthenticateResult{}, common.ErrInvalidOAuthRedirectURI
		}
		if errors.Is(err, port.ErrInvalidOAuthCode) {
			return AuthenticateResult{}, common.ErrInvalidOAuthCode
		}

		return AuthenticateResult{}, err
	}

	sessionToken, err := h.sessionTokenManager.Generate(ctx)
	if err != nil {
		return AuthenticateResult{}, err
	}
	sessionTokenHash, err := h.sessionTokenManager.Hash(ctx, sessionToken)
	if err != nil {
		return AuthenticateResult{}, err
	}

	var userAgent *vo.UserAgent
	if value, err := vo.NewUserAgent(cmd.UserAgent); err == nil {
		userAgent = &value
	}

	var ipAddress *vo.IPAddress
	if value, err := vo.NewIPAddress(cmd.IPAddress); err == nil {
		ipAddress = &value
	}

	user, err := h.userRepo.FindByOAuth(ctx, identity.Provider, identity.Subject)
	if err != nil {
		return AuthenticateResult{}, err
	}
	if user != nil {
		return h.createSession(ctx, user.ID(), sessionToken, sessionTokenHash, userAgent, ipAddress, now)
	}

	oauthStrategy, err := vo.NewOAuthAuthStrategy(identity.Provider, identity.Subject)
	if err != nil {
		return AuthenticateResult{}, common.ErrInvalidOAuthCode
	}

	for range maxUsernameGenerateAttempts {
		username, err := generateRandomUsername()
		if err != nil {
			return AuthenticateResult{}, err
		}

		newUser := entity.NewUser(username, now)
		if err := newUser.LinkOAuthAuthStrategy(oauthStrategy); err != nil {
			return AuthenticateResult{}, err
		}

		session := entity.NewSession(
			newUser.ID(),
			sessionTokenHash,
			userAgent,
			ipAddress,
			h.c.RefreshToken.Ttl.AsDuration(),
			now,
		)

		accessToken, accessTokenExpireTime, err := h.accessTokenManager.Generate(ctx, newUser.ID(), session.ID())
		if err != nil {
			return AuthenticateResult{}, err
		}

		err = h.unitOfWork.Do(ctx, func(ctx context.Context) error {
			if err := h.userRepo.Save(ctx, newUser); err != nil {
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
		})
		if err == nil {
			return AuthenticateResult{
				UserID:                 newUser.ID().String(),
				SessionID:              session.ID().String(),
				AccessToken:            accessToken,
				RefreshToken:           sessionToken.String(),
				AccessTokenExpireTime:  accessTokenExpireTime,
				RefreshTokenExpireTime: session.ExpireTime(),
				NewUser:                true,
			}, nil
		}

		if errors.Is(err, repo.ErrUsernameAlreadyExists) {
			continue
		}
		if errors.Is(err, repo.ErrOAuthAccountAlreadyExists) {
			existingUser, findErr := h.userRepo.FindByOAuth(ctx, identity.Provider, identity.Subject)
			if findErr != nil {
				return AuthenticateResult{}, findErr
			}
			if existingUser == nil {
				return AuthenticateResult{}, common.ErrOAuthAccountAlreadyExists
			}

			return h.createSession(ctx, existingUser.ID(), sessionToken, sessionTokenHash, userAgent, ipAddress, now)
		}

		return AuthenticateResult{}, err
	}

	return AuthenticateResult{}, common.ErrUsernameAlreadyExists
}

func (h *authenticateHandler) createSession(
	ctx context.Context,
	userID vo.UserID,
	sessionToken vo.SessionToken,
	sessionTokenHash vo.SessionTokenHash,
	userAgent *vo.UserAgent,
	ipAddress *vo.IPAddress,
	now time.Time,
) (AuthenticateResult, error) {
	session := entity.NewSession(
		userID,
		sessionTokenHash,
		userAgent,
		ipAddress,
		h.c.RefreshToken.Ttl.AsDuration(),
		now,
	)

	accessToken, accessTokenExpireTime, err := h.accessTokenManager.Generate(ctx, userID, session.ID())
	if err != nil {
		return AuthenticateResult{}, err
	}

	if err := h.unitOfWork.Do(ctx, func(ctx context.Context) error {
		if err := h.sessionRepo.Save(ctx, session); err != nil {
			if errors.Is(err, repo.ErrSessionVersionConflict) {
				return common.ErrVersionConflict
			}

			return err
		}

		return nil
	}); err != nil {
		return AuthenticateResult{}, err
	}

	return AuthenticateResult{
		UserID:                 userID.String(),
		SessionID:              session.ID().String(),
		AccessToken:            accessToken,
		RefreshToken:           sessionToken.String(),
		AccessTokenExpireTime:  accessTokenExpireTime,
		RefreshTokenExpireTime: session.ExpireTime(),
		NewUser:                false,
	}, nil
}

func generateRandomUsername() (vo.Username, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return vo.Username{}, err
	}

	return vo.NewUsername("user_" + hex.EncodeToString(b))
}
