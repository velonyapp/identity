package repo

import (
	"context"
	"errors"

	"github.com/velonyapp/identity/internal/domain/entity"
	"github.com/velonyapp/identity/internal/domain/vo"
)

var (
	ErrOAuthAccountAlreadyExists     = errors.New("oauth account already exists")
	ErrAuthenticationVersionConflict = errors.New("authentication version conflict")
)

type Authentication interface {
	FindByUserID(ctx context.Context, userID vo.UserID) (*entity.Authentication, error)
	FindByOAuthSubject(ctx context.Context, provider vo.OAuthProvider, subject string) (*entity.Authentication, error)

	Save(ctx context.Context, authentication *entity.Authentication) error
}
