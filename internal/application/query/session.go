package query

import (
	"context"

	"github.com/velonyapp/identity/internal/application/common"
	"github.com/velonyapp/identity/internal/domain/vo"
)

type SessionScope struct {
	UserID vo.UserID
}

type Session interface {
	Find(ctx context.Context, sessionID vo.SessionID, scope SessionScope) (*common.SessionResult, error)
	List(ctx context.Context, scope SessionScope) ([]common.SessionResult, error)
}
