package repo

import (
	"context"
	"errors"

	"github.com/velonyapp/identity/internal/domain/entity"
	"github.com/velonyapp/identity/internal/domain/vo"
)

var (
	ErrSessionVersionConflict = errors.New("session version conflict")
)

type Session interface {
	FindByID(ctx context.Context, sessionID vo.SessionID) (*entity.Session, error)
	FindByIDs(ctx context.Context, sessionIDs []vo.SessionID) (map[vo.SessionID]*entity.Session, error)

	Save(ctx context.Context, session *entity.Session) error
	BatchSave(ctx context.Context, sessions []*entity.Session) error
}
