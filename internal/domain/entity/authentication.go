package entity

import (
	"errors"
	"slices"
	"strings"

	"github.com/velonyapp/identity/internal/domain/vo"
)

var (
	ErrLocalStrategyAlreadySet  = errors.New("local strategy already set")
	ErrLocalStrategyNotSet      = errors.New("local strategy not set")
	ErrOAuthStrategyAlreadySet  = errors.New("oauth strategy already set")
	ErrOAuthStrategyNotSet      = errors.New("oauth strategy not set")
	ErrCannotRemoveLastStrategy = errors.New("cannot remove the last authentication strategy")
)

type Authentication struct {
	userID          vo.UserID
	localStrategy   *vo.LocalStrategy
	oauthStrategies map[vo.OAuthProvider]vo.OAuthStrategy

	version uint32
	isNew   bool
	isDirty bool
}

func NewAuthenticationWithLocalStrategy(
	userID vo.UserID,
	localStrategy vo.LocalStrategy,
) *Authentication {
	value := localStrategy

	return &Authentication{
		userID:          userID,
		localStrategy:   &value,
		oauthStrategies: make(map[vo.OAuthProvider]vo.OAuthStrategy),

		version: 0,
		isNew:   true,
		isDirty: true,
	}
}

func NewAuthenticationWithOAuthStrategy(
	userID vo.UserID,
	oauthStrategy vo.OAuthStrategy,
) *Authentication {
	return &Authentication{
		userID: userID,
		oauthStrategies: map[vo.OAuthProvider]vo.OAuthStrategy{
			oauthStrategy.Provider(): oauthStrategy,
		},

		version: 0,
		isNew:   true,
		isDirty: true,
	}
}

func ReconstituteAuthentication(
	userID vo.UserID,
	localStrategy *vo.LocalStrategy,
	oauthStrategies []vo.OAuthStrategy,
	version uint32,
) *Authentication {
	a := &Authentication{
		userID:          userID,
		oauthStrategies: make(map[vo.OAuthProvider]vo.OAuthStrategy, len(oauthStrategies)),
		version:         version,
	}

	if localStrategy != nil {
		value := *localStrategy
		a.localStrategy = &value
	}
	for _, strategy := range oauthStrategies {
		a.oauthStrategies[strategy.Provider()] = strategy
	}

	return a
}

func (a *Authentication) UserID() vo.UserID {
	return a.userID
}

func (a *Authentication) LocalStrategy() *vo.LocalStrategy {
	if a.localStrategy == nil {
		return nil
	}

	value := *a.localStrategy
	return &value
}

func (a *Authentication) OAuthStrategies() []vo.OAuthStrategy {
	strategies := make([]vo.OAuthStrategy, 0, len(a.oauthStrategies))
	for _, strategy := range a.oauthStrategies {
		strategies = append(strategies, strategy)
	}

	slices.SortFunc(strategies, func(x, y vo.OAuthStrategy) int {
		return strings.Compare(x.Provider().String(), y.Provider().String())
	})

	return strategies
}

func (a *Authentication) HasLocalStrategy() bool {
	return a.localStrategy != nil
}

func (a *Authentication) HasOAuthStrategy(provider vo.OAuthProvider) bool {
	_, ok := a.oauthStrategies[provider]
	return ok
}

func (a *Authentication) StrategyCount() int {
	count := 0

	if a.localStrategy != nil {
		count++
	}
	count += len(a.oauthStrategies)

	return count
}

func (a *Authentication) SetLocalStrategy(localStrategy vo.LocalStrategy) error {
	if a.HasLocalStrategy() {
		return ErrLocalStrategyAlreadySet
	}

	value := localStrategy
	a.localStrategy = &value

	a.markDirty()

	return nil
}

func (a *Authentication) ChangeLocalStrategy(localStrategy vo.LocalStrategy) error {
	if !a.HasLocalStrategy() {
		return ErrLocalStrategyNotSet
	}

	value := localStrategy
	a.localStrategy = &value

	a.markDirty()

	return nil
}

func (a *Authentication) RemoveLocalStrategy() error {
	if !a.HasLocalStrategy() {
		return ErrLocalStrategyNotSet
	}
	if a.StrategyCount() == 1 {
		return ErrCannotRemoveLastStrategy
	}

	a.localStrategy = nil

	a.markDirty()

	return nil
}

func (a *Authentication) LinkOAuthStrategy(strategy vo.OAuthStrategy) error {
	if a.HasOAuthStrategy(strategy.Provider()) {
		return ErrOAuthStrategyAlreadySet
	}

	if a.oauthStrategies == nil {
		a.oauthStrategies = make(map[vo.OAuthProvider]vo.OAuthStrategy)
	}
	a.oauthStrategies[strategy.Provider()] = strategy

	a.markDirty()

	return nil
}

func (a *Authentication) UnlinkOAuthStrategy(provider vo.OAuthProvider) error {
	if !a.HasOAuthStrategy(provider) {
		return ErrOAuthStrategyNotSet
	}
	if a.StrategyCount() == 1 {
		return ErrCannotRemoveLastStrategy
	}

	delete(a.oauthStrategies, provider)

	a.markDirty()

	return nil
}

func (a *Authentication) Version() uint32 {
	return a.version
}

func (a *Authentication) IsNew() bool {
	return a.isNew
}

func (a *Authentication) IsDirty() bool {
	return a.isDirty
}

func (a *Authentication) markDirty() {
	if a.isDirty {
		return
	}

	a.isDirty = true
	a.version++
}

func (a *Authentication) MarkPersisted() {
	a.isNew = false
	a.isDirty = false
}
