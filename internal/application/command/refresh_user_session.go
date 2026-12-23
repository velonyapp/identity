package command

import (
	"context"
	"errors"
	"time"

	"github.com/velonyapp/identity/internal/application/common"
	"github.com/velonyapp/identity/internal/application/port"
	"github.com/velonyapp/identity/internal/conf"
	"github.com/velonyapp/identity/internal/domain/repo"
	"github.com/velonyapp/identity/internal/domain/vo"
)

var ErrInvalidRefreshToken = errors.New("invalid refresh token")

type RefreshUserSession struct {
	RefreshToken string
}

type RefreshUserSessionResult struct {
	AccessToken            string
	RefreshToken           string
	AccessTokenExpireTime  time.Time
	RefreshTokenExpireTime time.Time
}

func (RefreshUserSession) resultType() RefreshUserSessionResult {
	return RefreshUserSessionResult{}
}

type RefreshUserSessionHandler Handler[RefreshUserSession, RefreshUserSessionResult]

type refreshUserSessionHandler struct {
	c                   *conf.Auth
	sessionRepo         repo.Session
	unitOfWork          port.UnitOfWork
	accessTokenManager  port.AccessTokenManager
	sessionTokenManager port.SessionTokenManager
}

func NewRefreshUserSessionHandler(
	c *conf.Auth,
	sessionRepo repo.Session,
	unitOfWork port.UnitOfWork,
	accessTokenManager port.AccessTokenManager,
	sessionTokenManager port.SessionTokenManager,
) RefreshUserSessionHandler {
	return &refreshUserSessionHandler{
		c:                   c,
		sessionRepo:         sessionRepo,
		unitOfWork:          unitOfWork,
		accessTokenManager:  accessTokenManager,
		sessionTokenManager: sessionTokenManager,
	}
}

func (h *refreshUserSessionHandler) Handle(
	ctx context.Context,
	cmd RefreshUserSession,
) (RefreshUserSessionResult, error) {
	now := time.Now().UTC()

	token, err := vo.NewSessionToken(cmd.RefreshToken)
	if err != nil {
		return RefreshUserSessionResult{}, ErrInvalidRefreshToken
	}

	tokenHash, err := h.sessionTokenManager.Hash(ctx, token)
	if err != nil {
		return RefreshUserSessionResult{}, err
	}

	session, err := h.sessionRepo.FindByTokenHash(ctx, tokenHash)
	if err != nil {
		return RefreshUserSessionResult{}, err
	}
	if session == nil {
		return RefreshUserSessionResult{}, ErrInvalidRefreshToken
	}

	newSessionToken, err := h.sessionTokenManager.Generate(ctx)
	if err != nil {
		return RefreshUserSessionResult{}, err
	}
	newSessionTokenHash, err := h.sessionTokenManager.Hash(ctx, newSessionToken)
	if err != nil {
		return RefreshUserSessionResult{}, err
	}

	if err := session.Refresh(newSessionTokenHash, h.c.RefreshToken.Ttl.AsDuration(), now); err != nil {
		return RefreshUserSessionResult{}, ErrInvalidRefreshToken
	}

	newAccessToken, accessTokenExpireTime, err := h.accessTokenManager.Generate(ctx, session.UserID(), session.ID())
	if err != nil {
		return RefreshUserSessionResult{}, err
	}
	newRefreshToken := newSessionToken.String()

	if err := h.unitOfWork.Do(ctx, func(ctx context.Context) error {
		if err := h.sessionRepo.Save(ctx, session); err != nil {
			if errors.Is(err, repo.ErrSessionVersionConflict) {
				return common.ErrVersionConflict
			}

			return err
		}

		return nil
	}); err != nil {
		return RefreshUserSessionResult{}, err
	}

	return RefreshUserSessionResult{
		AccessToken:            newAccessToken,
		RefreshToken:           newRefreshToken,
		AccessTokenExpireTime:  accessTokenExpireTime,
		RefreshTokenExpireTime: session.ExpireTime(),
	}, nil
}
