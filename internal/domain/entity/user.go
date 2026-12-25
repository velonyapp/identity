package entity

import (
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/velonyapp/identity/internal/domain/event"
	"github.com/velonyapp/identity/internal/domain/vo"
)

var (
	ErrUserDeleted                          = errors.New("user is deleted")
	ErrUsernameChangeRateLimitExceeded      = errors.New("username change rate limit exceeded")
	ErrEmailChangeRequestRateLimitExceeded  = errors.New("email change request rate limit exceeded")
	ErrAvatarChangeRequestRateLimitExceeded = errors.New("avatar change request rate limit exceeded")
	ErrUsernameAlreadySet                   = errors.New("username already set")
	ErrEmailAlreadySet                      = errors.New("email already set")
	ErrEmailNotSet                          = errors.New("email not set")
	ErrEmailChangeNotRequested              = errors.New("email change not requested")
	ErrEmailChangeRequestExpired            = errors.New("email change request expired")
	ErrAvatarAlreadySet                     = errors.New("avatar already set")
	ErrAvatarNotSet                         = errors.New("avatar not set")
	ErrAvatarChangeNotRequested             = errors.New("avatar change not requested")
	ErrAvatarChangeRequestExpired           = errors.New("avatar change request expired")
	ErrLocalAuthStrategyAlreadySet          = errors.New("local authentication strategy already set")
	ErrLocalAuthStrategyNotSet              = errors.New("local authentication strategy not set")
	ErrOAuthAuthStrategyAlreadySet          = errors.New("oauth authentication strategy already set")
	ErrOAuthAuthStrategyNotSet              = errors.New("oauth authentication strategy not set")
	ErrCannotRemoveLastAuthStrategy         = errors.New("cannot remove the last authentication strategy")
)

type User struct {
	id         vo.UserID
	username   vo.Username
	email      *vo.Email
	avatarID   *vo.AvatarID
	createTime time.Time
	deleteTime *time.Time

	emailChangeRequest  *vo.EmailChangeRequest
	avatarChangeRequest *vo.AvatarChangeRequest

	localAuthStrategy   *vo.LocalAuthStrategy
	oauthAuthStrategies map[vo.OAuthProvider]vo.OAuthAuthStrategy

	nextUsernameChangeTime      time.Time
	nextEmailChangeRequestTime  time.Time
	nextAvatarChangeRequestTime time.Time

	domainEvents []event.DomainEvent

	version uint32
	isNew   bool
	isDirty bool
}

func NewUser(
	username vo.Username,
	now time.Time,
) *User {
	u := &User{
		id:         vo.GenerateUserID(),
		username:   username,
		createTime: now,

		oauthAuthStrategies: make(map[vo.OAuthProvider]vo.OAuthAuthStrategy),

		nextUsernameChangeTime:      now,
		nextEmailChangeRequestTime:  now,
		nextAvatarChangeRequestTime: now,

		version: 0,
		isNew:   true,
		isDirty: true,
	}

	u.recordEvent(
		event.NewUserCreated(
			u.id,
			u.username,
			u.createTime,
			u.version,
		),
	)

	return u
}

func ReconstituteUser(
	id vo.UserID,
	username vo.Username,
	email *vo.Email,
	avatarID *vo.AvatarID,
	createTime time.Time,
	deleteTime *time.Time,
	emailChangeRequest *vo.EmailChangeRequest,
	avatarChangeRequest *vo.AvatarChangeRequest,
	localAuthStrategy *vo.LocalAuthStrategy,
	oauthAuthStrategies []vo.OAuthAuthStrategy,
	nextUsernameChangeTime time.Time,
	nextEmailChangeRequestTime time.Time,
	nextAvatarChangeRequestTime time.Time,
	version uint32,
) *User {
	u := &User{
		id:         id,
		username:   username,
		createTime: createTime,

		oauthAuthStrategies: make(map[vo.OAuthProvider]vo.OAuthAuthStrategy, len(oauthAuthStrategies)),

		nextUsernameChangeTime:      nextUsernameChangeTime,
		nextEmailChangeRequestTime:  nextEmailChangeRequestTime,
		nextAvatarChangeRequestTime: nextAvatarChangeRequestTime,

		version: version,
	}

	if email != nil {
		value := *email
		u.email = &value
	}
	if avatarID != nil {
		value := *avatarID
		u.avatarID = &value
	}
	if deleteTime != nil {
		value := *deleteTime
		u.deleteTime = &value
	}
	if emailChangeRequest != nil {
		value := *emailChangeRequest
		u.emailChangeRequest = &value
	}
	if avatarChangeRequest != nil {
		value := *avatarChangeRequest
		u.avatarChangeRequest = &value
	}
	if localAuthStrategy != nil {
		value := *localAuthStrategy
		u.localAuthStrategy = &value
	}
	for _, strategy := range oauthAuthStrategies {
		u.oauthAuthStrategies[strategy.Provider()] = strategy
	}

	return u
}

func (u *User) ID() vo.UserID {
	return u.id
}

func (u *User) Username() vo.Username {
	return u.username
}

func (u *User) Email() *vo.Email {
	if u.email == nil {
		return nil
	}

	value := *u.email
	return &value
}

func (u *User) AvatarID() *vo.AvatarID {
	if u.avatarID == nil {
		return nil
	}

	value := *u.avatarID
	return &value
}

func (u *User) CreateTime() time.Time {
	return u.createTime
}

func (u *User) DeleteTime() *time.Time {
	if u.deleteTime == nil {
		return nil
	}

	value := *u.deleteTime
	return &value
}

func (u *User) EmailChangeRequest() *vo.EmailChangeRequest {
	if u.emailChangeRequest == nil {
		return nil
	}

	value := *u.emailChangeRequest
	return &value
}

func (u *User) AvatarChangeRequest() *vo.AvatarChangeRequest {
	if u.avatarChangeRequest == nil {
		return nil
	}

	value := *u.avatarChangeRequest
	return &value
}

func (u *User) LocalAuthStrategy() *vo.LocalAuthStrategy {
	if u.localAuthStrategy == nil {
		return nil
	}

	value := *u.localAuthStrategy
	return &value
}

func (u *User) OAuthAuthStrategies() []vo.OAuthAuthStrategy {
	strategies := make([]vo.OAuthAuthStrategy, 0, len(u.oauthAuthStrategies))
	for _, strategy := range u.oauthAuthStrategies {
		strategies = append(strategies, strategy)
	}

	slices.SortFunc(strategies, func(a, b vo.OAuthAuthStrategy) int {
		return strings.Compare(a.Provider().String(), b.Provider().String())
	})

	return strategies
}

func (u *User) NextUsernameChangeTime() time.Time {
	return u.nextUsernameChangeTime
}

func (u *User) NextEmailChangeRequestTime() time.Time {
	return u.nextEmailChangeRequestTime
}

func (u *User) NextAvatarChangeRequestTime() time.Time {
	return u.nextAvatarChangeRequestTime
}

func (u *User) HasAvatar() bool {
	return u.avatarID != nil
}

func (u *User) HasEmail() bool {
	return u.email != nil
}

func (u *User) HasEmailChangeRequest() bool {
	return u.emailChangeRequest != nil
}

func (u *User) HasAvatarChangeRequest() bool {
	return u.avatarChangeRequest != nil
}

func (u *User) HasLocalAuthStrategy() bool {
	return u.localAuthStrategy != nil
}

func (u *User) HasOAuthAuthStrategy(provider vo.OAuthProvider) bool {
	_, ok := u.oauthAuthStrategies[provider]
	return ok
}

func (u *User) AuthStrategyCount() int {
	count := 0

	if u.localAuthStrategy != nil {
		count++
	}
	count += len(u.oauthAuthStrategies)

	return count
}

func (u *User) IsDeleted() bool {
	return u.deleteTime != nil
}

func (u *User) ChangeUsername(newUsername vo.Username, cooldown time.Duration, now time.Time) error {
	if u.IsDeleted() {
		return ErrUserDeleted
	}
	if newUsername.Equal(u.username) {
		return ErrUsernameAlreadySet
	}
	if now.Before(u.nextUsernameChangeTime) {
		return ErrUsernameChangeRateLimitExceeded
	}

	u.username = newUsername
	u.nextUsernameChangeTime = now.Add(cooldown)

	u.markDirty()

	u.recordEvent(
		event.NewUserUpdated(
			u.id,
			u.username,
			u.email,
			now,
			u.version,
		),
	)

	return nil
}

func (u *User) RequestEmailChange(newEmail vo.Email, token vo.EmailChangeRequestToken, ttl time.Duration, cooldown time.Duration, now time.Time) error {
	if u.IsDeleted() {
		return ErrUserDeleted
	}
	if u.HasEmail() && newEmail.Equal(*u.email) {
		return ErrEmailAlreadySet
	}
	if now.Before(u.nextEmailChangeRequestTime) {
		return ErrEmailChangeRequestRateLimitExceeded
	}

	value := vo.NewEmailChangeRequest(
		newEmail,
		token,
		now.Add(ttl),
	)
	u.emailChangeRequest = &value
	u.nextEmailChangeRequestTime = now.Add(cooldown)

	u.markDirty()

	return nil
}

func (u *User) ConfirmEmailChange(now time.Time) error {
	if u.IsDeleted() {
		return ErrUserDeleted
	}
	if !u.HasEmailChangeRequest() {
		return ErrEmailChangeNotRequested
	}
	if !now.Before(u.emailChangeRequest.ExpireTime()) {
		return ErrEmailChangeRequestExpired
	}
	if u.HasEmail() && u.emailChangeRequest.Email().Equal(*u.email) {
		return ErrEmailAlreadySet
	}

	value := u.emailChangeRequest.Email()
	newEmail := &value
	u.email = newEmail
	u.emailChangeRequest = nil

	u.markDirty()

	u.recordEvent(
		event.NewUserUpdated(
			u.id,
			u.username,
			u.email,
			now,
			u.version,
		),
	)

	return nil
}

func (u *User) RemoveEmail(now time.Time) error {
	if u.IsDeleted() {
		return ErrUserDeleted
	}
	if !u.HasEmail() {
		return ErrEmailNotSet
	}

	u.email = nil

	u.markDirty()

	u.recordEvent(
		event.NewUserUpdated(
			u.id,
			u.username,
			u.email,
			now,
			u.version,
		),
	)

	return nil
}

func (u *User) RequestAvatarChange(newAvatarID vo.AvatarID, ttl time.Duration, cooldown time.Duration, now time.Time) error {
	if u.IsDeleted() {
		return ErrUserDeleted
	}
	if u.HasAvatar() && newAvatarID.Equal(*u.avatarID) {
		return ErrAvatarAlreadySet
	}
	if now.Before(u.nextAvatarChangeRequestTime) {
		return ErrAvatarChangeRequestRateLimitExceeded
	}

	value := vo.NewAvatarChangeRequest(
		newAvatarID,
		now.Add(ttl),
	)
	u.avatarChangeRequest = &value
	u.nextAvatarChangeRequestTime = now.Add(cooldown)

	u.markDirty()

	return nil
}

func (u *User) ConfirmAvatarChange(now time.Time) error {
	if u.IsDeleted() {
		return ErrUserDeleted
	}
	if !u.HasAvatarChangeRequest() {
		return ErrAvatarChangeNotRequested
	}
	if !now.Before(u.avatarChangeRequest.ExpireTime()) {
		return ErrAvatarChangeRequestExpired
	}
	if u.HasAvatar() && u.avatarChangeRequest.AvatarID().Equal(*u.avatarID) {
		return ErrAvatarAlreadySet
	}

	value := u.avatarChangeRequest.AvatarID()
	newAvatar := &value
	u.avatarID = newAvatar
	u.avatarChangeRequest = nil

	u.markDirty()

	return nil
}

func (u *User) RemoveAvatar() error {
	if u.IsDeleted() {
		return ErrUserDeleted
	}

	if !u.HasAvatar() {
		return ErrAvatarNotSet
	}

	u.avatarID = nil

	u.markDirty()

	return nil
}

func (u *User) Delete(now time.Time) error {
	if u.IsDeleted() {
		return ErrUserDeleted
	}

	u.deleteTime = &now

	u.markDirty()

	u.recordEvent(
		event.NewUserDeleted(
			u.id,
			*u.deleteTime,
			u.version,
		),
	)

	return nil
}

func (u *User) SetLocalAuthStrategy(localAuthStrategy vo.LocalAuthStrategy) error {
	if u.IsDeleted() {
		return ErrUserDeleted
	}
	if u.HasLocalAuthStrategy() {
		return ErrLocalAuthStrategyAlreadySet
	}

	value := localAuthStrategy
	u.localAuthStrategy = &value

	u.markDirty()

	return nil
}

func (u *User) ChangeLocalAuthStrategy(localAuthStrategy vo.LocalAuthStrategy) error {
	if u.IsDeleted() {
		return ErrUserDeleted
	}
	if !u.HasLocalAuthStrategy() {
		return ErrLocalAuthStrategyNotSet
	}

	value := localAuthStrategy
	u.localAuthStrategy = &value

	u.markDirty()

	return nil
}

func (u *User) RemoveLocalAuthStrategy() error {
	if u.IsDeleted() {
		return ErrUserDeleted
	}
	if !u.HasLocalAuthStrategy() {
		return ErrLocalAuthStrategyNotSet
	}
	if u.AuthStrategyCount() == 1 {
		return ErrCannotRemoveLastAuthStrategy
	}

	u.localAuthStrategy = nil

	u.markDirty()

	return nil
}

func (u *User) LinkOAuthAuthStrategy(strategy vo.OAuthAuthStrategy) error {
	if u.IsDeleted() {
		return ErrUserDeleted
	}
	if u.HasOAuthAuthStrategy(strategy.Provider()) {
		return ErrOAuthAuthStrategyAlreadySet
	}

	if u.oauthAuthStrategies == nil {
		u.oauthAuthStrategies = make(map[vo.OAuthProvider]vo.OAuthAuthStrategy)
	}
	u.oauthAuthStrategies[strategy.Provider()] = strategy

	u.markDirty()

	return nil
}

func (u *User) UnlinkOAuthAuthStrategy(provider vo.OAuthProvider) error {
	if u.IsDeleted() {
		return ErrUserDeleted
	}
	if !u.HasOAuthAuthStrategy(provider) {
		return ErrOAuthAuthStrategyNotSet
	}
	if u.AuthStrategyCount() == 1 {
		return ErrCannotRemoveLastAuthStrategy
	}

	delete(u.oauthAuthStrategies, provider)

	u.markDirty()

	return nil
}

func (u *User) PullEvents() []event.DomainEvent {
	pulled := u.domainEvents
	u.domainEvents = nil
	return pulled
}

func (u *User) recordEvent(domainEvent event.DomainEvent) {
	u.domainEvents = append(u.domainEvents, domainEvent)
}

func (u *User) Version() uint32 {
	return u.version
}

func (u *User) IsNew() bool {
	return u.isNew
}

func (u *User) IsDirty() bool {
	return u.isDirty
}

func (u *User) markDirty() {
	if u.isDirty {
		return
	}

	u.isDirty = true
	u.version++
}

func (u *User) MarkPersisted() {
	u.isNew = false
	u.isDirty = false
}
