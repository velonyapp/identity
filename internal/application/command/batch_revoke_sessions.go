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

type BatchRevokeSessions struct {
	UserID     string
	SessionIDs []string
}

type BatchRevokeSessionsResult struct{}

func (BatchRevokeSessions) resultType() BatchRevokeSessionsResult {
	return BatchRevokeSessionsResult{}
}

type BatchRevokeSessionsHandler Handler[BatchRevokeSessions, BatchRevokeSessionsResult]

type batchRevokeSessionsHandler struct {
	sessionRepo repo.Session
	unitOfWork  port.UnitOfWork
}

func NewBatchRevokeSessionsHandler(
	sessionRepo repo.Session,
	unitOfWork port.UnitOfWork,
) BatchRevokeSessionsHandler {
	return &batchRevokeSessionsHandler{
		sessionRepo: sessionRepo,
		unitOfWork:  unitOfWork,
	}
}

func (h *batchRevokeSessionsHandler) Handle(
	ctx context.Context,
	cmd BatchRevokeSessions,
) (BatchRevokeSessionsResult, error) {
	now := time.Now().UTC()

	userID, _ := vo.NewUserID(cmd.UserID)
	sessionIDs := make([]vo.SessionID, len(cmd.SessionIDs))
	for i, sessionID := range cmd.SessionIDs {
		sessionIDs[i], _ = vo.NewSessionID(sessionID)
	}

	sessions, err := h.sessionRepo.FindByIDs(ctx, sessionIDs)
	if err != nil {
		return BatchRevokeSessionsResult{}, err
	}

	sessionsToSave := make([]*entity.Session, 0, len(sessions))
	for _, sessionID := range sessionIDs {
		session, ok := sessions[sessionID]
		if !ok || !session.UserID().Equal(userID) {
			return BatchRevokeSessionsResult{}, common.ErrSessionNotFound
		}

		if err := session.Revoke(now); err != nil {
			if errors.Is(err, entity.ErrSessionRevoked) || errors.Is(err, entity.ErrSessionExpired) {
				continue
			}

			return BatchRevokeSessionsResult{}, err
		}

		sessionsToSave = append(sessionsToSave, session)
	}
	if len(sessionsToSave) == 0 {
		return BatchRevokeSessionsResult{}, nil
	}

	if err := h.unitOfWork.Do(ctx, func(ctx context.Context) error {
		if err := h.sessionRepo.BatchSave(ctx, sessionsToSave); err != nil {
			if errors.Is(err, repo.ErrSessionVersionConflict) {
				return common.ErrVersionConflict
			}

			return err
		}

		return nil
	}); err != nil {
		return BatchRevokeSessionsResult{}, err
	}

	return BatchRevokeSessionsResult{}, nil
}
