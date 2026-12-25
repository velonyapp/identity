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

type Logout struct {
	UserID    string
	SessionID string
}

type LogoutResult struct{}

func (Logout) resultType() LogoutResult {
	return LogoutResult{}
}

type LogoutHandler Handler[Logout, LogoutResult]

type logoutHandler struct {
	sessionRepo repo.Session
	unitOfWork  port.UnitOfWork
}

func NewLogoutHandler(
	sessionRepo repo.Session,
	unitOfWork port.UnitOfWork,
) LogoutHandler {
	return &logoutHandler{
		sessionRepo: sessionRepo,
		unitOfWork:  unitOfWork,
	}
}

func (h *logoutHandler) Handle(
	ctx context.Context,
	cmd Logout,
) (LogoutResult, error) {
	now := time.Now().UTC()

	userID, _ := vo.NewUserID(cmd.UserID)
	sessionID, _ := vo.NewSessionID(cmd.SessionID)

	session, err := h.sessionRepo.FindByID(ctx, sessionID)
	if err != nil {
		return LogoutResult{}, err
	}
	if session == nil || !session.UserID().Equal(userID) {
		return LogoutResult{}, nil
	}

	if err := session.Revoke(now); err != nil {
		if errors.Is(err, entity.ErrSessionRevoked) || errors.Is(err, entity.ErrSessionExpired) {
			return LogoutResult{}, nil
		}

		return LogoutResult{}, err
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
		return LogoutResult{}, err
	}

	return LogoutResult{}, nil
}
