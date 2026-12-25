package vo

import (
	"errors"
	"strings"
)

var (
	ErrOAuthSubjectInvalid = errors.New("invalid OAuth subject")
)

type OAuthStrategy struct {
	provider OAuthProvider
	subject  string
}

func NewOAuthStrategy(
	provider OAuthProvider,
	subject string,
) (OAuthStrategy, error) {
	subject = strings.TrimSpace(subject)
	if subject == "" || len(subject) > 255 {
		return OAuthStrategy{}, ErrOAuthSubjectInvalid
	}

	return OAuthStrategy{
		provider: provider,
		subject:  subject,
	}, nil
}

func (s OAuthStrategy) Provider() OAuthProvider {
	return s.provider
}

func (s OAuthStrategy) Subject() string {
	return s.subject
}

func (s OAuthStrategy) Equal(other OAuthStrategy) bool {
	return s.provider.Equal(other.provider) && s.subject == other.subject
}
