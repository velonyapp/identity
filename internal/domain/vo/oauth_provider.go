package vo

import (
	"errors"
	"strings"
)

var (
	ErrOAuthProviderInvalid = errors.New("invalid OAuth provider")
)

type OAuthProvider struct {
	value string
}

var (
	OAuthProviderGoogle = OAuthProvider{value: "google"}
	OAuthProviderApple  = OAuthProvider{value: "apple"}
	OAuthProviderMeta   = OAuthProvider{value: "meta"}
)

func NewOAuthProvider(value string) (OAuthProvider, error) {
	value = strings.ToLower(strings.TrimSpace(value))

	switch value {
	case OAuthProviderGoogle.value:
		return OAuthProviderGoogle, nil
	case OAuthProviderApple.value:
		return OAuthProviderApple, nil
	case OAuthProviderMeta.value:
		return OAuthProviderMeta, nil
	default:
		return OAuthProvider{}, ErrOAuthProviderInvalid
	}
}

func (p OAuthProvider) String() string {
	return p.value
}

func (p OAuthProvider) Equal(other OAuthProvider) bool {
	return p.value == other.value
}
