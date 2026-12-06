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
	SessionID    string
	RefreshToken string
}

type RefreshUserSessionResult struct {
	AccessToken  string
	RefreshToken string
}

func (RefreshUserSession) resultType() RefreshUserSessionResult {
	return RefreshUserSessionResult{}
}

type RefreshUserSessionHandler Handler[RefreshUserSession, RefreshUserSessionResult]

type refreshUserSessionHandler struct {
	c                   *conf.Auth
	userRepo            repo.User
	sessionRepo         repo.Session
	unitOfWork          port.UnitOfWork
	accessTokenManager  port.AccessTokenManager
	sessionTokenManager port.SessionTokenManager
}

func NewRefreshUserSessionHandler(
	c *conf.Auth,
	userRepo repo.User,
	sessionRepo repo.Session,
	unitOfWork port.UnitOfWork,
	accessTokenManager port.AccessTokenManager,
	sessionTokenManager port.SessionTokenManager,
) RefreshUserSessionHandler {
	return &refreshUserSessionHandler{
		c:                   c,
		userRepo:            userRepo,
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

	sessionID, _ := vo.NewSessionID(cmd.SessionID)

	session, err := h.sessionRepo.FindByID(ctx, sessionID)
	if err != nil {
		return RefreshUserSessionResult{}, err
	}
	if session == nil {
		return RefreshUserSessionResult{}, ErrInvalidRefreshToken
	}

	token, _ := vo.NewSessionToken(cmd.RefreshToken)

	if err := h.sessionTokenManager.Verify(ctx, token, session.TokenHash()); err != nil {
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

	newAccessToken, err := h.accessTokenManager.Generate(ctx, session.UserID(), session.ID())
	if err != nil {
		return RefreshUserSessionResult{}, err
	}
	newRefeshToken := newSessionToken.String()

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
		AccessToken:  newAccessToken,
		RefreshToken: newRefeshToken,
	}, nil
}
