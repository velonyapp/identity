package vo

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

const userAgentMaxLength = 512

var (
	ErrUserAgentEmpty = errors.New("user agent must not be empty")
)

type UserAgent struct {
	value string
}

func NewUserAgent(value string) (UserAgent, error) {
	var b strings.Builder
	b.Grow(len(value))
	for _, r := range value {
		if unicode.IsControl(r) {
			continue
		}
		b.WriteRune(r)
	}

	cleaned := strings.TrimSpace(b.String())
	if cleaned == "" {
		return UserAgent{}, ErrUserAgentEmpty
	}

	if utf8.RuneCountInString(cleaned) > userAgentMaxLength {
		runes := []rune(cleaned)
		cleaned = string(runes[:userAgentMaxLength])
	}

	return UserAgent{
		value: cleaned,
	}, nil
}

func (u UserAgent) String() string {
	return u.value
}

func (u UserAgent) Equal(other UserAgent) bool {
	return u.value == other.value
}
