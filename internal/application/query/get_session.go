package query

import (
	"context"

	"github.com/velonyapp/identity/internal/application/common"
	"github.com/velonyapp/identity/internal/domain/vo"
)

type GetSession struct {
	UserID    string
	SessionID string
}

type GetSessionResult struct {
	Session common.SessionResult
}

func (GetSession) resultType() GetSessionResult {
	return GetSessionResult{}
}

type GetSessionHandler Handler[GetSession, GetSessionResult]

type getSessionHandler struct {
	sessionQuery Session
}

func NewGetSessionHandler(
	sessionQuery Session,
) GetSessionHandler {
	return &getSessionHandler{
		sessionQuery: sessionQuery,
	}
}

func (h *getSessionHandler) Handle(
	ctx context.Context,
	qry GetSession,
) (GetSessionResult, error) {
	userID, _ := vo.NewUserID(qry.UserID)
	sessionID, _ := vo.NewSessionID(qry.SessionID)

	session, err := h.sessionQuery.Find(ctx,
		sessionID,
		SessionScope{
			UserID: userID,
		},
	)
	if err != nil {
		return GetSessionResult{}, err
	}
	if session == nil {
		return GetSessionResult{}, common.ErrSessionNotFound
	}

	return GetSessionResult{
		Session: *session,
	}, nil
}
