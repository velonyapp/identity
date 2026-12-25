package command

import (
	"context"
	"errors"
	"time"

	"github.com/velonyapp/identity/internal/application/common"
	"github.com/velonyapp/identity/internal/application/port"
	"github.com/velonyapp/identity/internal/domain/repo"
	"github.com/velonyapp/identity/internal/domain/vo"
)

var ErrInvalidRefreshToken = errors.New("invalid refresh token")

type RefreshSession struct {
	UserID       string
	SessionID    string
	RefreshToken string
	UserAgent    string
	IPAddress    string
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
	unitOfWork          port.UnitOfWork
	accessTokenManager  port.AccessTokenManager
	sessionTokenManager port.SessionTokenManager
}

func NewRefreshSessionHandler(
	sessionRepo repo.Session,
	unitOfWork port.UnitOfWork,
	accessTokenManager port.AccessTokenManager,
	sessionTokenManager port.SessionTokenManager,
) RefreshSessionHandler {
	return &refreshSessionHandler{
		sessionRepo:         sessionRepo,
		unitOfWork:          unitOfWork,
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

	var userAgent *vo.UserAgent
	if value, err := vo.NewUserAgent(cmd.UserAgent); err == nil {
		userAgent = &value
	}

	var ipAddress *vo.IPAddress
	if value, err := vo.NewIPAddress(cmd.IPAddress); err == nil {
		ipAddress = &value
	}

	if err := session.Refresh(userAgent, ipAddress, now); err != nil {
		return RefreshSessionResult{}, ErrInvalidRefreshToken
	}

	newAccessToken, accessTokenExpireTime, err := h.accessTokenManager.Generate(ctx, session.UserID(), session.ID())
	if err != nil {
		return RefreshSessionResult{}, err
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
		return RefreshSessionResult{}, err
	}

	return RefreshSessionResult{
		AccessToken:           newAccessToken,
		AccessTokenExpireTime: accessTokenExpireTime,
	}, nil
}
