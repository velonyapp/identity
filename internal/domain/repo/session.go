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

	Save(ctx context.Context, session *entity.Session) error
}
