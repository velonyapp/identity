package common

import "time"

type UserResult struct {
	ID         string
	Username   string
	Email      *string
	AvatarKey  *string
	CreateTime time.Time
}

type UserAuthenticationResult struct {
	UserID         string
	PasswordSet    bool
	OAuthProviders []string
}

type SessionResult struct {
	ID             string
	UserID         string
	UserAgent      *string
	IPAddress      *string
	CreateTime     time.Time
	LastActiveTime time.Time
	ExpireTime     time.Time
}
