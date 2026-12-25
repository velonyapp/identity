package entity

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/velonyapp/identity/internal/domain/event"
	"github.com/velonyapp/identity/internal/domain/vo"
)

func TestNewUser(t *testing.T) {
	now := time.Date(2026, time.November, 4, 0, 0, 0, 0, time.UTC)
	username, _ := vo.NewUsername("original")

	user := NewUser(username, now)

	if !user.IsNew() || !user.IsDirty() {
		t.Fatal("new user must be marked new and dirty")
	}
	if user.Version() != 0 {
		t.Fatalf("expected version 0, got %d", user.Version())
	}
	if !user.CreateTime().Equal(now) {
		t.Fatal("create time must match supplied time")
	}

	events := user.PullEvents()
	if len(events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events))
	}
	if _, ok := events[0].(event.UserCreated); !ok {
		t.Fatalf("expected UserCreated event, got %T", events[0])
	}
	if len(user.PullEvents()) != 0 {
		t.Fatal("PullEvents must clear recorded events")
	}

	user.MarkPersisted()
	if user.IsNew() || user.IsDirty() {
		t.Fatal("MarkPersisted must clear new and dirty flags")
	}
}

func TestUserChangeCooldowns(t *testing.T) {
	now := time.Date(2026, time.November, 4, 0, 0, 0, 0, time.UTC)
	cooldown := 2 * time.Minute
	username, _ := vo.NewUsername("original")
	token, _ := vo.NewEmailChangeRequestToken("123456")

	tests := []struct {
		name     string
		change   func(*User, int, time.Time) error
		nextTime func(*User) time.Time
		wantErr  error
	}{
		{
			name: "username",
			change: func(user *User, attempt int, now time.Time) error {
				username, _ := vo.NewUsername([]string{"first", "second"}[attempt])
				return user.ChangeUsername(username, cooldown, now)
			},
			nextTime: (*User).NextUsernameChangeTime,
			wantErr:  ErrUsernameChangeRateLimitExceeded,
		},
		{
			name: "email change request",
			change: func(user *User, attempt int, now time.Time) error {
				email, _ := vo.NewEmail([]string{"first@example.com", "second@example.com"}[attempt])
				return user.RequestEmailChange(email, token, 15*time.Minute, cooldown, now)
			},
			nextTime: (*User).NextEmailChangeRequestTime,
			wantErr:  ErrEmailChangeRequestRateLimitExceeded,
		},
		{
			name: "avatar change request",
			change: func(user *User, attempt int, now time.Time) error {
				return user.RequestAvatarChange(vo.GenerateAvatarID(), 30*time.Second, cooldown, now)
			},
			nextTime: (*User).NextAvatarChangeRequestTime,
			wantErr:  ErrAvatarChangeRequestRateLimitExceeded,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			user := NewUser(username, now)
			if !tt.nextTime(user).Equal(now) {
				t.Fatal("new user must be eligible immediately")
			}
			if err := tt.change(user, 0, now); err != nil {
				t.Fatal(err)
			}
			if !tt.nextTime(user).Equal(now.Add(cooldown)) {
				t.Fatal("next change time must use the supplied cooldown")
			}
			if request := user.EmailChangeRequest(); request != nil && !request.ExpireTime().Equal(now.Add(15*time.Minute)) {
				t.Fatal("email request expiry must use its TTL")
			}
			if request := user.AvatarChangeRequest(); request != nil && !request.ExpireTime().Equal(now.Add(30*time.Second)) {
				t.Fatal("avatar request expiry must use its TTL")
			}

			user = ReconstituteUser(
				user.ID(),
				user.Username(),
				user.Email(),
				user.AvatarID(),
				user.CreateTime(),
				user.DeleteTime(),
				user.EmailChangeRequest(),
				user.AvatarChangeRequest(),
				user.LocalAuthStrategy(),
				user.OAuthAuthStrategies(),
				user.NextUsernameChangeTime(),
				user.NextEmailChangeRequestTime(),
				user.NextAvatarChangeRequestTime(),
				user.Version(),
			)
			before := *user
			if err := tt.change(user, 1, now.Add(cooldown-time.Nanosecond)); !errors.Is(err, tt.wantErr) {
				t.Fatalf("expected %v, got %v", tt.wantErr, err)
			}
			if !reflect.DeepEqual(before, *user) {
				t.Fatal("rejected change must preserve user state")
			}
			if err := tt.change(user, 1, now.Add(cooldown)); err != nil {
				t.Fatalf("change at the cooldown boundary failed: %v", err)
			}
			if !tt.nextTime(user).Equal(now.Add(2 * cooldown)) {
				t.Fatal("successful change must advance the cooldown")
			}
		})
	}
}

func TestUserChangeCooldownsAndAlreadySetPrecedence(t *testing.T) {
	now := time.Date(2026, time.November, 4, 0, 0, 0, 0, time.UTC)
	username, _ := vo.NewUsername("original")
	user := NewUser(username, now)
	newUsername, _ := vo.NewUsername("changed")
	email, _ := vo.NewEmail("user@example.com")
	token, _ := vo.NewEmailChangeRequestToken("123456")

	if err := user.ChangeUsername(newUsername, time.Minute, now); err != nil {
		t.Fatal(err)
	}
	if err := user.RequestEmailChange(email, token, 15*time.Minute, 2*time.Minute, now); err != nil {
		t.Fatal(err)
	}
	if err := user.RequestAvatarChange(vo.GenerateAvatarID(), 30*time.Second, 3*time.Minute, now); err != nil {
		t.Fatal(err)
	}
	if !user.NextUsernameChangeTime().Equal(now.Add(time.Minute)) ||
		!user.NextEmailChangeRequestTime().Equal(now.Add(2*time.Minute)) ||
		!user.NextAvatarChangeRequestTime().Equal(now.Add(3*time.Minute)) {
		t.Fatal("each action must maintain its own cooldown")
	}

	user.PullEvents()
	user.MarkPersisted()

	before := *user
	if err := user.ChangeUsername(newUsername, time.Hour, now.Add(time.Second)); !errors.Is(err, ErrUsernameAlreadySet) {
		t.Fatalf("expected %v during cooldown, got %v", ErrUsernameAlreadySet, err)
	}
	if err := user.ChangeUsername(newUsername, time.Hour, now.Add(time.Minute)); !errors.Is(err, ErrUsernameAlreadySet) {
		t.Fatalf("expected %v after cooldown, got %v", ErrUsernameAlreadySet, err)
	}
	if !reflect.DeepEqual(before, *user) {
		t.Fatal("rejected username change must preserve user state")
	}

	if err := user.ConfirmEmailChange(now); err != nil {
		t.Fatal(err)
	}
	before = *user
	if err := user.RequestEmailChange(email, token, 15*time.Minute, time.Minute, now.Add(time.Second)); !errors.Is(err, ErrEmailAlreadySet) {
		t.Fatalf("expected %v during cooldown, got %v", ErrEmailAlreadySet, err)
	}
	if err := user.RequestEmailChange(email, token, 15*time.Minute, time.Minute, now.Add(2*time.Minute)); !errors.Is(err, ErrEmailAlreadySet) {
		t.Fatalf("expected %v after cooldown, got %v", ErrEmailAlreadySet, err)
	}
	if !reflect.DeepEqual(before, *user) {
		t.Fatal("rejected email change request must preserve user state")
	}

	if err := user.ConfirmAvatarChange(now); err != nil {
		t.Fatal(err)
	}
	before = *user
	if err := user.RequestAvatarChange(*user.AvatarID(), 30*time.Second, time.Minute, now.Add(time.Second)); !errors.Is(err, ErrAvatarAlreadySet) {
		t.Fatalf("expected %v during cooldown, got %v", ErrAvatarAlreadySet, err)
	}
	if err := user.RequestAvatarChange(*user.AvatarID(), 30*time.Second, time.Minute, now.Add(3*time.Minute)); !errors.Is(err, ErrAvatarAlreadySet) {
		t.Fatalf("expected %v after cooldown, got %v", ErrAvatarAlreadySet, err)
	}
	if !reflect.DeepEqual(before, *user) {
		t.Fatal("rejected avatar change request must preserve user state")
	}
}

func TestUserEmailLifecycle(t *testing.T) {
	now := time.Date(2026, time.November, 4, 0, 0, 0, 0, time.UTC)
	username, _ := vo.NewUsername("original")
	email, _ := vo.NewEmail("user@example.com")
	token, _ := vo.NewEmailChangeRequestToken("123456")

	user := NewUser(username, now)
	user.PullEvents()
	user.MarkPersisted()

	if err := user.ConfirmEmailChange(now); !errors.Is(err, ErrEmailChangeNotRequested) {
		t.Fatalf("expected %v, got %v", ErrEmailChangeNotRequested, err)
	}
	if err := user.RemoveEmail(now); !errors.Is(err, ErrEmailNotSet) {
		t.Fatalf("expected %v, got %v", ErrEmailNotSet, err)
	}

	if err := user.RequestEmailChange(email, token, 15*time.Minute, time.Minute, now); err != nil {
		t.Fatal(err)
	}
	if err := user.ConfirmEmailChange(now.Add(15 * time.Minute)); !errors.Is(err, ErrEmailChangeRequestExpired) {
		t.Fatalf("expected %v at expiry boundary, got %v", ErrEmailChangeRequestExpired, err)
	}

	if err := user.ConfirmEmailChange(now.Add(15*time.Minute - time.Nanosecond)); err != nil {
		t.Fatal(err)
	}
	if !user.HasEmail() || !user.Email().Equal(email) {
		t.Fatal("email must be updated after confirmation")
	}
	if user.HasEmailChangeRequest() {
		t.Fatal("pending email change request must be cleared after confirmation")
	}

	events := user.PullEvents()
	if len(events) != 1 {
		t.Fatalf("expected 1 UserUpdated event, got %d", len(events))
	}
	if _, ok := events[0].(event.UserUpdated); !ok {
		t.Fatalf("expected UserUpdated event, got %T", events[0])
	}

	// Reconstituted with a pending request matching the already-set email
	req := vo.NewEmailChangeRequest(email, token, now.Add(30*time.Minute))
	userWithSameReq := ReconstituteUser(
		user.ID(),
		user.Username(),
		user.Email(),
		user.AvatarID(),
		user.CreateTime(),
		user.DeleteTime(),
		&req,
		nil,
		nil,
		nil,
		now,
		now,
		now,
		user.Version(),
	)
	if err := userWithSameReq.ConfirmEmailChange(now); !errors.Is(err, ErrEmailAlreadySet) {
		t.Fatalf("expected %v, got %v", ErrEmailAlreadySet, err)
	}

	if err := user.RemoveEmail(now); err != nil {
		t.Fatal(err)
	}
	if user.HasEmail() {
		t.Fatal("email must be cleared after removal")
	}
	if err := user.RemoveEmail(now); !errors.Is(err, ErrEmailNotSet) {
		t.Fatalf("expected %v on second removal, got %v", ErrEmailNotSet, err)
	}
}

func TestUserAvatarLifecycle(t *testing.T) {
	now := time.Date(2026, time.November, 4, 0, 0, 0, 0, time.UTC)
	username, _ := vo.NewUsername("original")
	avatarID := vo.GenerateAvatarID()

	user := NewUser(username, now)
	user.PullEvents()
	user.MarkPersisted()

	if err := user.ConfirmAvatarChange(now); !errors.Is(err, ErrAvatarChangeNotRequested) {
		t.Fatalf("expected %v, got %v", ErrAvatarChangeNotRequested, err)
	}
	if err := user.RemoveAvatar(); !errors.Is(err, ErrAvatarNotSet) {
		t.Fatalf("expected %v, got %v", ErrAvatarNotSet, err)
	}

	if err := user.RequestAvatarChange(avatarID, 30*time.Second, time.Minute, now); err != nil {
		t.Fatal(err)
	}
	if err := user.ConfirmAvatarChange(now.Add(30 * time.Second)); !errors.Is(err, ErrAvatarChangeRequestExpired) {
		t.Fatalf("expected %v at expiry boundary, got %v", ErrAvatarChangeRequestExpired, err)
	}

	if err := user.ConfirmAvatarChange(now.Add(30*time.Second - time.Nanosecond)); err != nil {
		t.Fatal(err)
	}
	if !user.HasAvatar() || !user.AvatarID().Equal(avatarID) {
		t.Fatal("avatar must be updated after confirmation")
	}
	if user.HasAvatarChangeRequest() {
		t.Fatal("pending avatar change request must be cleared after confirmation")
	}

	req := vo.NewAvatarChangeRequest(avatarID, now.Add(time.Minute))
	userWithSameReq := ReconstituteUser(
		user.ID(),
		user.Username(),
		user.Email(),
		user.AvatarID(),
		user.CreateTime(),
		user.DeleteTime(),
		nil,
		&req,
		nil,
		nil,
		now,
		now,
		now,
		user.Version(),
	)
	if err := userWithSameReq.ConfirmAvatarChange(now); !errors.Is(err, ErrAvatarAlreadySet) {
		t.Fatalf("expected %v, got %v", ErrAvatarAlreadySet, err)
	}

	if err := user.RemoveAvatar(); err != nil {
		t.Fatal(err)
	}
	if user.HasAvatar() {
		t.Fatal("avatar must be cleared after removal")
	}
	if err := user.RemoveAvatar(); !errors.Is(err, ErrAvatarNotSet) {
		t.Fatalf("expected %v on second removal, got %v", ErrAvatarNotSet, err)
	}
}

func TestUserLocalAuthStrategy(t *testing.T) {
	now := time.Date(2026, time.November, 4, 0, 0, 0, 0, time.UTC)
	username, _ := vo.NewUsername("original")
	hash, _ := vo.NewPasswordHash([]byte("hashed-password"))
	newHash, _ := vo.NewPasswordHash([]byte("new-hashed-password"))
	strategy := vo.NewLocalAuthStrategy(hash)
	newStrategy := vo.NewLocalAuthStrategy(newHash)

	user := NewUser(username, now)

	if err := user.ChangeLocalAuthStrategy(strategy); !errors.Is(err, ErrLocalAuthStrategyNotSet) {
		t.Fatalf("expected %v, got %v", ErrLocalAuthStrategyNotSet, err)
	}
	if err := user.RemoveLocalAuthStrategy(); !errors.Is(err, ErrLocalAuthStrategyNotSet) {
		t.Fatalf("expected %v, got %v", ErrLocalAuthStrategyNotSet, err)
	}
	if err := user.SetLocalAuthStrategy(strategy); err != nil {
		t.Fatal(err)
	}
	if !user.HasLocalAuthStrategy() || user.AuthStrategyCount() != 1 {
		t.Fatal("local auth strategy must be set")
	}
	if err := user.SetLocalAuthStrategy(newStrategy); !errors.Is(err, ErrLocalAuthStrategyAlreadySet) {
		t.Fatalf("expected %v, got %v", ErrLocalAuthStrategyAlreadySet, err)
	}
	if err := user.ChangeLocalAuthStrategy(newStrategy); err != nil {
		t.Fatal(err)
	}
	if err := user.RemoveLocalAuthStrategy(); !errors.Is(err, ErrCannotRemoveLastAuthStrategy) {
		t.Fatalf("expected %v, got %v", ErrCannotRemoveLastAuthStrategy, err)
	}
}

func TestUserOAuthAuthStrategy(t *testing.T) {
	now := time.Date(2026, time.November, 4, 0, 0, 0, 0, time.UTC)
	username, _ := vo.NewUsername("original")
	hash, _ := vo.NewPasswordHash([]byte("hashed-password"))
	localStrategy := vo.NewLocalAuthStrategy(hash)
	googleStrategy, _ := vo.NewOAuthAuthStrategy(vo.OAuthProviderGoogle, "google-sub-123")

	user := NewUser(username, now)

	if err := user.UnlinkOAuthAuthStrategy(vo.OAuthProviderGoogle); !errors.Is(err, ErrOAuthAuthStrategyNotSet) {
		t.Fatalf("expected %v, got %v", ErrOAuthAuthStrategyNotSet, err)
	}
	if err := user.LinkOAuthAuthStrategy(googleStrategy); err != nil {
		t.Fatal(err)
	}
	if !user.HasOAuthAuthStrategy(vo.OAuthProviderGoogle) || user.AuthStrategyCount() != 1 {
		t.Fatal("oauth auth strategy must be linked")
	}
	if strategies := user.OAuthAuthStrategies(); len(strategies) != 1 || !strategies[0].Equal(googleStrategy) {
		t.Fatalf("expected linked google strategy, got %v", strategies)
	}
	if err := user.LinkOAuthAuthStrategy(googleStrategy); !errors.Is(err, ErrOAuthAuthStrategyAlreadySet) {
		t.Fatalf("expected %v, got %v", ErrOAuthAuthStrategyAlreadySet, err)
	}
	if err := user.UnlinkOAuthAuthStrategy(vo.OAuthProviderGoogle); !errors.Is(err, ErrCannotRemoveLastAuthStrategy) {
		t.Fatalf("expected %v, got %v", ErrCannotRemoveLastAuthStrategy, err)
	}

	if err := user.SetLocalAuthStrategy(localStrategy); err != nil {
		t.Fatal(err)
	}
	if user.AuthStrategyCount() != 2 {
		t.Fatalf("expected 2 auth strategies, got %d", user.AuthStrategyCount())
	}
	if err := user.UnlinkOAuthAuthStrategy(vo.OAuthProviderGoogle); err != nil {
		t.Fatal(err)
	}
	if user.HasOAuthAuthStrategy(vo.OAuthProviderGoogle) || user.AuthStrategyCount() != 1 {
		t.Fatal("oauth auth strategy must be unlinked")
	}

	if err := user.LinkOAuthAuthStrategy(googleStrategy); err != nil {
		t.Fatal(err)
	}
	if err := user.RemoveLocalAuthStrategy(); err != nil {
		t.Fatal(err)
	}
	if user.HasLocalAuthStrategy() || user.AuthStrategyCount() != 1 {
		t.Fatal("local auth strategy must be removed while oauth strategy remains")
	}
	if err := user.UnlinkOAuthAuthStrategy(vo.OAuthProviderGoogle); !errors.Is(err, ErrCannotRemoveLastAuthStrategy) {
		t.Fatalf("expected %v, got %v", ErrCannotRemoveLastAuthStrategy, err)
	}
}

func TestUserDeleteBlocksAllMutations(t *testing.T) {
	now := time.Date(2026, time.November, 4, 0, 0, 0, 0, time.UTC)
	username, _ := vo.NewUsername("original")
	newUsername, _ := vo.NewUsername("changed")
	email, _ := vo.NewEmail("user@example.com")
	token, _ := vo.NewEmailChangeRequestToken("123456")
	hash, _ := vo.NewPasswordHash([]byte("hashed-password"))
	strategy := vo.NewLocalAuthStrategy(hash)
	oauthStrategy, _ := vo.NewOAuthAuthStrategy(vo.OAuthProviderGoogle, "google-sub-123")

	user := NewUser(username, now)
	user.PullEvents()
	user.MarkPersisted()

	if err := user.Delete(now); err != nil {
		t.Fatal(err)
	}
	if !user.IsDeleted() || !user.DeleteTime().Equal(now) {
		t.Fatal("user must be marked deleted with supplied time")
	}

	events := user.PullEvents()
	if len(events) != 1 {
		t.Fatalf("expected 1 UserDeleted event, got %d", len(events))
	}
	if _, ok := events[0].(event.UserDeleted); !ok {
		t.Fatalf("expected UserDeleted event, got %T", events[0])
	}

	user.MarkPersisted()
	before := *user

	ops := []struct {
		name string
		fn   func() error
	}{
		{"Delete", func() error { return user.Delete(now) }},
		{"ChangeUsername", func() error { return user.ChangeUsername(newUsername, time.Minute, now) }},
		{"RequestEmailChange", func() error { return user.RequestEmailChange(email, token, time.Minute, time.Minute, now) }},
		{"ConfirmEmailChange", func() error { return user.ConfirmEmailChange(now) }},
		{"RemoveEmail", func() error { return user.RemoveEmail(now) }},
		{"RequestAvatarChange", func() error { return user.RequestAvatarChange(vo.GenerateAvatarID(), time.Minute, time.Minute, now) }},
		{"ConfirmAvatarChange", func() error { return user.ConfirmAvatarChange(now) }},
		{"RemoveAvatar", func() error { return user.RemoveAvatar() }},
		{"SetLocalAuthStrategy", func() error { return user.SetLocalAuthStrategy(strategy) }},
		{"ChangeLocalAuthStrategy", func() error { return user.ChangeLocalAuthStrategy(strategy) }},
		{"RemoveLocalAuthStrategy", func() error { return user.RemoveLocalAuthStrategy() }},
		{"LinkOAuthAuthStrategy", func() error { return user.LinkOAuthAuthStrategy(oauthStrategy) }},
		{"UnlinkOAuthAuthStrategy", func() error { return user.UnlinkOAuthAuthStrategy(vo.OAuthProviderGoogle) }},
	}

	for _, op := range ops {
		t.Run(op.name, func(t *testing.T) {
			if err := op.fn(); !errors.Is(err, ErrUserDeleted) {
				t.Fatalf("expected %v, got %v", ErrUserDeleted, err)
			}
			if !reflect.DeepEqual(before, *user) {
				t.Fatal("deleted user state must not change")
			}
		})
	}
}
