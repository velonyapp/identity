package port

import (
	"context"

	"github.com/velonyapp/identity/internal/domain/vo"
)

type SessionTokenManager interface {
	Generate(ctx context.Context) (vo.SessionToken, error)
	Hash(ctx context.Context, token vo.SessionToken) (vo.SessionTokenHash, error)
}
