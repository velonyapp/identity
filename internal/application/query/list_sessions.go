package query

import (
	"context"

	"github.com/velonyapp/identity/internal/application/common"
	"github.com/velonyapp/identity/internal/domain/vo"
)

type ListSessions struct {
	UserID string
}

type ListSessionsResult struct {
	Sessions []common.SessionResult
}

func (ListSessions) resultType() ListSessionsResult {
	return ListSessionsResult{}
}

type ListSessionsHandler Handler[ListSessions, ListSessionsResult]

type listSessionsHandler struct {
	sessionQuery Session
}

func NewListSessionsHandler(
	sessionQuery Session,
) ListSessionsHandler {
	return &listSessionsHandler{
		sessionQuery: sessionQuery,
	}
}

func (h *listSessionsHandler) Handle(
	ctx context.Context,
	qry ListSessions,
) (ListSessionsResult, error) {
	userID, _ := vo.NewUserID(qry.UserID)

	sessions, err := h.sessionQuery.List(ctx,
		SessionScope{
			UserID: userID,
		},
	)
	if err != nil {
		return ListSessionsResult{}, err
	}

	return ListSessionsResult{
		Sessions: sessions,
	}, nil
}
