package entity

import (
	"errors"
	"testing"

	"github.com/velonyapp/identity/internal/domain/vo"
)

func TestNewAuthenticationWithLocalStrategy(t *testing.T) {
	userID := vo.GenerateUserID()
	hash, _ := vo.NewPasswordHash([]byte("hashed-password"))
	strategy := vo.NewLocalStrategy(hash)

	auth := NewAuthenticationWithLocalStrategy(userID, strategy)

	if !auth.IsNew() || !auth.IsDirty() {
		t.Fatal("new authentication must be marked new and dirty")
	}
	if auth.Version() != 0 {
		t.Fatalf("expected version 0, got %d", auth.Version())
	}
	if !auth.UserID().Equal(userID) {
		t.Fatal("user ID must match supplied value")
	}
	if !auth.HasLocalStrategy() || auth.StrategyCount() != 1 {
		t.Fatal("local strategy must be set")
	}
	if !auth.LocalStrategy().Equal(strategy) {
		t.Fatal("local strategy must match supplied value")
	}

	auth.MarkPersisted()
	if auth.IsNew() || auth.IsDirty() {
		t.Fatal("MarkPersisted must clear new and dirty flags")
	}
}

func TestNewAuthenticationWithOAuthStrategy(t *testing.T) {
	userID := vo.GenerateUserID()
	googleStrategy, _ := vo.NewOAuthStrategy(vo.OAuthProviderGoogle, "google-sub-123")

	auth := NewAuthenticationWithOAuthStrategy(userID, googleStrategy)

	if !auth.IsNew() || !auth.IsDirty() {
		t.Fatal("new authentication must be marked new and dirty")
	}
	if auth.Version() != 0 {
		t.Fatalf("expected version 0, got %d", auth.Version())
	}
	if auth.HasLocalStrategy() {
		t.Fatal("local strategy must not be set")
	}
	if !auth.HasOAuthStrategy(vo.OAuthProviderGoogle) || auth.StrategyCount() != 1 {
		t.Fatal("oauth strategy must be linked")
	}
	if strategies := auth.OAuthStrategies(); len(strategies) != 1 || !strategies[0].Equal(googleStrategy) {
		t.Fatalf("expected linked google strategy, got %v", strategies)
	}
}

func TestAuthenticationLocalStrategy(t *testing.T) {
	userID := vo.GenerateUserID()
	hash, _ := vo.NewPasswordHash([]byte("hashed-password"))
	newHash, _ := vo.NewPasswordHash([]byte("new-hashed-password"))
	strategy := vo.NewLocalStrategy(hash)
	newStrategy := vo.NewLocalStrategy(newHash)
	googleStrategy, _ := vo.NewOAuthStrategy(vo.OAuthProviderGoogle, "google-sub-123")

	auth := NewAuthenticationWithOAuthStrategy(userID, googleStrategy)
	auth.MarkPersisted()

	if err := auth.ChangeLocalStrategy(strategy); !errors.Is(err, ErrLocalStrategyNotSet) {
		t.Fatalf("expected %v, got %v", ErrLocalStrategyNotSet, err)
	}
	if err := auth.RemoveLocalStrategy(); !errors.Is(err, ErrLocalStrategyNotSet) {
		t.Fatalf("expected %v, got %v", ErrLocalStrategyNotSet, err)
	}
	if auth.IsDirty() || auth.Version() != 0 {
		t.Fatal("rejected mutations must not mark dirty or bump version")
	}

	if err := auth.SetLocalStrategy(strategy); err != nil {
		t.Fatal(err)
	}
	if !auth.HasLocalStrategy() || auth.StrategyCount() != 2 || auth.Version() != 1 {
		t.Fatal("local strategy must be set and bump version")
	}
	if err := auth.SetLocalStrategy(newStrategy); !errors.Is(err, ErrLocalStrategyAlreadySet) {
		t.Fatalf("expected %v, got %v", ErrLocalStrategyAlreadySet, err)
	}
	if err := auth.ChangeLocalStrategy(newStrategy); err != nil {
		t.Fatal(err)
	}
	if !auth.LocalStrategy().Equal(newStrategy) {
		t.Fatal("local strategy must be updated")
	}
	if err := auth.RemoveLocalStrategy(); err != nil {
		t.Fatal(err)
	}
	if auth.HasLocalStrategy() || auth.StrategyCount() != 1 {
		t.Fatal("local strategy must be removed while oauth strategy remains")
	}

	localOnly := NewAuthenticationWithLocalStrategy(userID, strategy)
	if err := localOnly.RemoveLocalStrategy(); !errors.Is(err, ErrCannotRemoveLastStrategy) {
		t.Fatalf("expected %v, got %v", ErrCannotRemoveLastStrategy, err)
	}
}

func TestAuthenticationOAuthStrategy(t *testing.T) {
	userID := vo.GenerateUserID()
	hash, _ := vo.NewPasswordHash([]byte("hashed-password"))
	localStrategy := vo.NewLocalStrategy(hash)
	googleStrategy, _ := vo.NewOAuthStrategy(vo.OAuthProviderGoogle, "google-sub-123")

	auth := NewAuthenticationWithLocalStrategy(userID, localStrategy)
	auth.MarkPersisted()

	if err := auth.UnlinkOAuthStrategy(vo.OAuthProviderGoogle); !errors.Is(err, ErrOAuthStrategyNotSet) {
		t.Fatalf("expected %v, got %v", ErrOAuthStrategyNotSet, err)
	}
	if err := auth.LinkOAuthStrategy(googleStrategy); err != nil {
		t.Fatal(err)
	}
	if !auth.HasOAuthStrategy(vo.OAuthProviderGoogle) || auth.StrategyCount() != 2 || auth.Version() != 1 {
		t.Fatal("oauth strategy must be linked and bump version")
	}
	if err := auth.LinkOAuthStrategy(googleStrategy); !errors.Is(err, ErrOAuthStrategyAlreadySet) {
		t.Fatalf("expected %v, got %v", ErrOAuthStrategyAlreadySet, err)
	}

	if err := auth.UnlinkOAuthStrategy(vo.OAuthProviderGoogle); err != nil {
		t.Fatal(err)
	}
	if auth.HasOAuthStrategy(vo.OAuthProviderGoogle) || auth.StrategyCount() != 1 {
		t.Fatal("oauth strategy must be unlinked")
	}

	auth = ReconstituteAuthentication(userID, nil, []vo.OAuthStrategy{googleStrategy}, 3)
	if err := auth.UnlinkOAuthStrategy(vo.OAuthProviderGoogle); !errors.Is(err, ErrCannotRemoveLastStrategy) {
		t.Fatalf("expected %v, got %v", ErrCannotRemoveLastStrategy, err)
	}
	if auth.Version() != 3 || auth.IsDirty() {
		t.Fatal("rejected unlink must preserve version and clean state")
	}
}
