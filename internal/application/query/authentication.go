package query

import (
	"context"

	"github.com/velonyapp/identity/internal/application/common"
	"github.com/velonyapp/identity/internal/domain/vo"
)

type AuthenticationScope struct {
	UserID vo.UserID
}

type Authentication interface {
	Find(ctx context.Context, scope AuthenticationScope) (*common.AuthenticationResult, error)
}
