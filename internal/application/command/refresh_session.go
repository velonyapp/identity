package command

import (
	"context"
	"errors"
	"time"

	"github.com/velonyapp/identity/internal/application/port"
	"github.com/velonyapp/identity/internal/domain/repo"
	"github.com/velonyapp/identity/internal/domain/vo"
)

var ErrInvalidRefreshToken = errors.New("invalid refresh token")

type RefreshSession struct {
	UserID       string
	SessionID    string
	RefreshToken string
}

type RefreshSessionResult struct {
	AccessToken           string
	AccessTokenExpireTime time.Time
}

func (RefreshSession) resultType() RefreshSessionResult {
	return RefreshSessionResult{}
}

type RefreshSessionHandler Handler[RefreshSession, RefreshSessionResult]

type refreshSessionHandler struct {
	sessionRepo         repo.Session
	accessTokenManager  port.AccessTokenManager
	sessionTokenManager port.SessionTokenManager
}

func NewRefreshSessionHandler(
	sessionRepo repo.Session,
	accessTokenManager port.AccessTokenManager,
	sessionTokenManager port.SessionTokenManager,
) RefreshSessionHandler {
	return &refreshSessionHandler{
		sessionRepo:         sessionRepo,
		accessTokenManager:  accessTokenManager,
		sessionTokenManager: sessionTokenManager,
	}
}

func (h *refreshSessionHandler) Handle(
	ctx context.Context,
	cmd RefreshSession,
) (RefreshSessionResult, error) {
	now := time.Now().UTC()

	userID, _ := vo.NewUserID(cmd.UserID)
	sessionID, _ := vo.NewSessionID(cmd.SessionID)

	session, err := h.sessionRepo.FindByID(ctx, sessionID)
	if err != nil {
		return RefreshSessionResult{}, err
	}
	if session == nil || !session.UserID().Equal(userID) {
		return RefreshSessionResult{}, ErrInvalidRefreshToken
	}

	token, _ := vo.NewSessionToken(cmd.RefreshToken)

	if err := h.sessionTokenManager.Verify(ctx, token, session.TokenHash()); err != nil {
		return RefreshSessionResult{}, ErrInvalidRefreshToken
	}

	if err := session.Validate(now); err != nil {
		return RefreshSessionResult{}, ErrInvalidRefreshToken
	}

	newAccessToken, accessTokenExpireTime, err := h.accessTokenManager.Generate(ctx, session.UserID(), session.ID())
	if err != nil {
		return RefreshSessionResult{}, err
	}

	return RefreshSessionResult{
		AccessToken:           newAccessToken,
		AccessTokenExpireTime: accessTokenExpireTime,
	}, nil
}
