package common

import "errors"

var (
	ErrUsernameAlreadyExists = errors.New("username already exists")
	ErrEmailAlreadyExists    = errors.New("email already exists")
	ErrEmailNotSet           = errors.New("email not set")
	ErrAvatarAlreadyExists   = errors.New("avatar already exists")
	ErrAvatarNotSet          = errors.New("avatar not set")
	ErrVersionConflict       = errors.New("version conflict")
	ErrRateLimitExceeded     = errors.New("rate limit exceeded")
	ErrChangeNotRequested    = errors.New("change not requested")
	ErrChangeRequestExpired  = errors.New("change request expired")
	ErrUserNotFound          = errors.New("user not found")
	ErrSessionNotFound       = errors.New("session not found")
	ErrInvalidUsername       = errors.New("invalid username")
	ErrInvalidEmail          = errors.New("invalid email")
	ErrInvalidPassword       = errors.New("invalid password")
	ErrInvalidRequestToken   = errors.New("invalid request token")
)
