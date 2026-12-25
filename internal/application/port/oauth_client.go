package port

import (
	"context"
	"errors"

	"github.com/velonyapp/identity/internal/domain/vo"
)

var (
	ErrUnsupportedOAuthProvider = errors.New("unsupported OAuth provider")
	ErrInvalidOAuthRedirectURI  = errors.New("invalid OAuth redirect URI")
	ErrInvalidOAuthCode         = errors.New("invalid OAuth authorization code")
)

type OAuthIdentity struct {
	Provider vo.OAuthProvider
	Subject  string
}

type OAuthClient interface {
	ExchangeCode(ctx context.Context, provider vo.OAuthProvider, code string, redirectURI string, codeVerifier string) (OAuthIdentity, error)
}
