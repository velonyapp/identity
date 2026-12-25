package vo

import (
	"errors"
	"strings"
)

var (
	ErrOAuthSubjectInvalid = errors.New("invalid OAuth subject")
)

type OAuthAuthStrategy struct {
	provider OAuthProvider
	subject  string
}

func NewOAuthAuthStrategy(
	provider OAuthProvider,
	subject string,
) (OAuthAuthStrategy, error) {
	subject = strings.TrimSpace(subject)
	if subject == "" || len(subject) > 255 {
		return OAuthAuthStrategy{}, ErrOAuthSubjectInvalid
	}

	return OAuthAuthStrategy{
		provider: provider,
		subject:  subject,
	}, nil
}

func (s OAuthAuthStrategy) Provider() OAuthProvider {
	return s.provider
}

func (s OAuthAuthStrategy) Subject() string {
	return s.subject
}

func (s OAuthAuthStrategy) Equal(other OAuthAuthStrategy) bool {
	return s.provider.Equal(other.provider) && s.subject == other.subject
}
