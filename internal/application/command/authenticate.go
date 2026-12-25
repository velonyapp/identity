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
	authenticationRepo  repo.Authentication
	sessionRepo         repo.Session
	unitOfWork          port.UnitOfWork
	oauthClient         port.OAuthClient
	accessTokenManager  port.AccessTokenManager
	sessionTokenManager port.SessionTokenManager
}

func NewAuthenticateHandler(
	c *conf.Auth,
	userRepo repo.User,
	authenticationRepo repo.Authentication,
	sessionRepo repo.Session,
	unitOfWork port.UnitOfWork,
	oauthClient port.OAuthClient,
	accessTokenManager port.AccessTokenManager,
	sessionTokenManager port.SessionTokenManager,
) AuthenticateHandler {
	return &authenticateHandler{
		c:                   c,
		userRepo:            userRepo,
		authenticationRepo:  authenticationRepo,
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

	authentication, err := h.authenticationRepo.FindByOAuthSubject(ctx, identity.Provider, identity.Subject)
	if err != nil {
		return AuthenticateResult{}, err
	}

	if authentication == nil {
		oauthStrategy, err := vo.NewOAuthStrategy(identity.Provider, identity.Subject)
		if err != nil {
			return AuthenticateResult{}, common.ErrInvalidOAuthCode
		}

		for range maxUsernameGenerateAttempts {
			b := make([]byte, 8)
			if _, err := rand.Read(b); err != nil {
				return AuthenticateResult{}, err
			}
			username, err := vo.NewUsername("user_" + hex.EncodeToString(b))
			if err != nil {
				return AuthenticateResult{}, err
			}

			newUser := entity.NewUser(username, now)
			newAuthentication := entity.NewAuthenticationWithOAuthStrategy(newUser.ID(), oauthStrategy)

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

				if err := h.authenticationRepo.Save(ctx, newAuthentication); err != nil {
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
				authentication, err = h.authenticationRepo.FindByOAuthSubject(ctx, identity.Provider, identity.Subject)
				if err != nil {
					return AuthenticateResult{}, err
				}
				if authentication == nil {
					return AuthenticateResult{}, common.ErrOAuthAccountAlreadyExists
				}

				break
			}

			return AuthenticateResult{}, err
		}

		if authentication == nil {
			return AuthenticateResult{}, common.ErrUsernameAlreadyExists
		}
	}

	session := entity.NewSession(
		authentication.UserID(),
		sessionTokenHash,
		userAgent,
		ipAddress,
		h.c.RefreshToken.Ttl.AsDuration(),
		now,
	)

	accessToken, accessTokenExpireTime, err := h.accessTokenManager.Generate(ctx, authentication.UserID(), session.ID())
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
		UserID:                 authentication.UserID().String(),
		SessionID:              session.ID().String(),
		AccessToken:            accessToken,
		RefreshToken:           sessionToken.String(),
		AccessTokenExpireTime:  accessTokenExpireTime,
		RefreshTokenExpireTime: session.ExpireTime(),
		NewUser:                false,
	}, nil
}
