package common

import "errors"

var (
	ErrUsernameAlreadyExists = errors.New("username already exists")
	ErrEmailAlreadyExists    = errors.New("email already exists")
	ErrAvatarAlreadyExists   = errors.New("avatar already exists")
	ErrVersionConflict       = errors.New("version conflict")
	ErrRateLimitExceeded     = errors.New("rate limit exceeded")
	ErrChangeNotRequested    = errors.New("change not requested")
	ErrChangeRequestExpired  = errors.New("change request expired")
	ErrUserNotFound          = errors.New("user not found")
	ErrSessionNotFound       = errors.New("session not found")
	ErrInvalidUsername       = errors.New("invalid username")
	ErrInvalidEmail          = errors.New("invalid email")
	ErrInvalidPassword              = errors.New("invalid password")
	ErrInvalidCurrentPassword       = errors.New("invalid current password")
	ErrPasswordAlreadySet           = errors.New("password already set")
	ErrPasswordNotSet               = errors.New("password not set")
	ErrCannotRemoveLastAuthStrategy = errors.New("cannot remove the last authentication strategy")
	ErrInvalidRequestToken          = errors.New("invalid request token")
	ErrInvalidOAuthProvider         = errors.New("invalid OAuth provider")
	ErrInvalidOAuthCode             = errors.New("invalid OAuth authorization code")
	ErrInvalidOAuthRedirectURI      = errors.New("invalid OAuth redirect URI")
	ErrOAuthProviderAlreadyLinked   = errors.New("oauth provider already linked")
	ErrOAuthProviderNotLinked       = errors.New("oauth provider not linked")
	ErrOAuthAccountAlreadyExists    = errors.New("oauth account already exists")
)
