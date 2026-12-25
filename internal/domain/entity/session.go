package entity

import (
	"errors"
	"time"

	"github.com/velonyapp/identity/internal/domain/vo"
)

var (
	ErrSessionRevoked = errors.New("session revoked")
	ErrSessionExpired = errors.New("session expired")
)

type Session struct {
	id             vo.SessionID
	userID         vo.UserID
	tokenHash      vo.SessionTokenHash
	userAgent      *vo.UserAgent
	ipAddress      *vo.IPAddress
	createTime     time.Time
	lastActiveTime time.Time
	expireTime     time.Time
	revokeTime     *time.Time

	version uint32
	isNew   bool
	isDirty bool
}

func NewSession(
	userID vo.UserID,
	tokenHash vo.SessionTokenHash,
	userAgent *vo.UserAgent,
	ipAddress *vo.IPAddress,
	ttl time.Duration,
	now time.Time,
) *Session {
	s := &Session{
		id:             vo.GenerateSessionID(),
		userID:         userID,
		tokenHash:      tokenHash,
		createTime:     now,
		lastActiveTime: now,
		expireTime:     now.Add(ttl),

		version: 0,
		isNew:   true,
		isDirty: true,
	}

	if userAgent != nil {
		value := *userAgent
		s.userAgent = &value
	}
	if ipAddress != nil {
		value := *ipAddress
		s.ipAddress = &value
	}

	return s
}

func ReconstituteSession(
	id vo.SessionID,
	userID vo.UserID,
	tokenHash vo.SessionTokenHash,
	userAgent *vo.UserAgent,
	ipAddress *vo.IPAddress,
	createTime time.Time,
	lastActiveTime time.Time,
	expireTime time.Time,
	revokeTime *time.Time,
	version uint32,
) *Session {
	s := &Session{
		id:             id,
		userID:         userID,
		tokenHash:      tokenHash,
		createTime:     createTime,
		lastActiveTime: lastActiveTime,
		expireTime:     expireTime,
		version:        version,
	}

	if userAgent != nil {
		value := *userAgent
		s.userAgent = &value
	}
	if ipAddress != nil {
		value := *ipAddress
		s.ipAddress = &value
	}
	if revokeTime != nil {
		value := *revokeTime
		s.revokeTime = &value
	}

	return s
}

func (s *Session) ID() vo.SessionID {
	return s.id
}

func (s *Session) UserID() vo.UserID {
	return s.userID
}

func (s *Session) TokenHash() vo.SessionTokenHash {
	return s.tokenHash
}

func (s *Session) UserAgent() *vo.UserAgent {
	if s.userAgent == nil {
		return nil
	}

	value := *s.userAgent
	return &value
}

func (s *Session) IPAddress() *vo.IPAddress {
	if s.ipAddress == nil {
		return nil
	}

	value := *s.ipAddress
	return &value
}

func (s *Session) CreateTime() time.Time {
	return s.createTime
}

func (s *Session) LastActiveTime() time.Time {
	return s.lastActiveTime
}

func (s *Session) ExpireTime() time.Time {
	return s.expireTime
}

func (s *Session) RevokeTime() *time.Time {
	if s.revokeTime == nil {
		return nil
	}

	value := *s.revokeTime
	return &value
}

func (s *Session) HasUserAgent() bool {
	return s.userAgent != nil
}

func (s *Session) HasIPAddress() bool {
	return s.ipAddress != nil
}

func (s *Session) IsRevoked() bool {
	return s.revokeTime != nil
}

func (s *Session) IsExpired(now time.Time) bool {
	return !now.Before(s.expireTime)
}

func (s *Session) Refresh(
	userAgent *vo.UserAgent,
	ipAddress *vo.IPAddress,
	now time.Time,
) error {
	if s.IsRevoked() {
		return ErrSessionRevoked
	}
	if s.IsExpired(now) {
		return ErrSessionExpired
	}

	if userAgent != nil {
		value := *userAgent
		s.userAgent = &value
	}
	if ipAddress != nil {
		value := *ipAddress
		s.ipAddress = &value
	}
	s.lastActiveTime = now

	s.markDirty()

	return nil
}

func (s *Session) Revoke(now time.Time) error {
	if s.IsRevoked() {
		return ErrSessionRevoked
	}
	if s.IsExpired(now) {
		return ErrSessionExpired
	}

	s.revokeTime = &now

	s.markDirty()

	return nil
}

func (s *Session) Version() uint32 {
	return s.version
}

func (s *Session) IsNew() bool {
	return s.isNew
}

func (s *Session) IsDirty() bool {
	return s.isDirty
}

func (s *Session) markDirty() {
	if s.isDirty {
		return
	}

	s.isDirty = true
	s.version++
}

func (s *Session) MarkPersisted() {
	s.isNew = false
	s.isDirty = false
}
