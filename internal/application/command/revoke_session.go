package command

import (
	"context"
	"errors"
	"time"

	"github.com/velonyapp/identity/internal/application/common"
	"github.com/velonyapp/identity/internal/application/port"
	"github.com/velonyapp/identity/internal/domain/entity"
	"github.com/velonyapp/identity/internal/domain/repo"
	"github.com/velonyapp/identity/internal/domain/vo"
)

type RevokeSession struct {
	UserID    string
	SessionID string
}

type RevokeSessionResult struct{}

func (RevokeSession) resultType() RevokeSessionResult {
	return RevokeSessionResult{}
}

type RevokeSessionHandler Handler[RevokeSession, RevokeSessionResult]

type revokeSessionHandler struct {
	sessionRepo repo.Session
	unitOfWork  port.UnitOfWork
}

func NewRevokeSessionHandler(
	sessionRepo repo.Session,
	unitOfWork port.UnitOfWork,
) RevokeSessionHandler {
	return &revokeSessionHandler{
		sessionRepo: sessionRepo,
		unitOfWork:  unitOfWork,
	}
}

func (h *revokeSessionHandler) Handle(
	ctx context.Context,
	cmd RevokeSession,
) (RevokeSessionResult, error) {
	now := time.Now().UTC()

	userID, _ := vo.NewUserID(cmd.UserID)
	sessionID, _ := vo.NewSessionID(cmd.SessionID)

	session, err := h.sessionRepo.FindByID(ctx, sessionID)
	if err != nil {
		return RevokeSessionResult{}, err
	}
	if session == nil || !session.UserID().Equal(userID) {
		return RevokeSessionResult{}, common.ErrSessionNotFound
	}

	if err := session.Revoke(now); err != nil {
		if errors.Is(err, entity.ErrSessionRevoked) || errors.Is(err, entity.ErrSessionExpired) {
			return RevokeSessionResult{}, nil
		}

		return RevokeSessionResult{}, err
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
		return RevokeSessionResult{}, err
	}

	return RevokeSessionResult{}, nil
}
