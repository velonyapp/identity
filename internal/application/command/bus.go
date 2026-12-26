package command

import (
	"context"
	"fmt"
	"reflect"
	"sync"
)

func NewBus(
	changeUsernameHandler ChangeUsernameHandler,
	requestEmailChangeHandler RequestEmailChangeHandler,
	confirmEmailChangeHandler ConfirmEmailChangeHandler,
	removeEmailHandler RemoveEmailHandler,
	requestAvatarChangeHandler RequestAvatarChangeHandler,
	confirmAvatarChangeHandler ConfirmAvatarChangeHandler,
	removeAvatarHandler RemoveAvatarHandler,
	setPasswordHandler SetPasswordHandler,
	changePasswordHandler ChangePasswordHandler,
	removePasswordHandler RemovePasswordHandler,
	linkOAuthProviderHandler LinkOAuthProviderHandler,
	unlinkOAuthProviderHandler UnlinkOAuthProviderHandler,
	deleteUserHandler DeleteUserHandler,
	registerHandler RegisterHandler,
	loginHandler LoginHandler,
	authenticateHandler AuthenticateHandler,
	logoutHandler LogoutHandler,
	refreshSessionHandler RefreshSessionHandler,
	revokeSessionHandler RevokeSessionHandler,
	batchRevokeSessionsHandler BatchRevokeSessionsHandler,
) *Bus {
	bus := &Bus{}

	register(bus, changeUsernameHandler)
	register(bus, requestEmailChangeHandler)
	register(bus, confirmEmailChangeHandler)
	register(bus, removeEmailHandler)
	register(bus, requestAvatarChangeHandler)
	register(bus, confirmAvatarChangeHandler)
	register(bus, removeAvatarHandler)
	register(bus, setPasswordHandler)
	register(bus, changePasswordHandler)
	register(bus, removePasswordHandler)
	register(bus, linkOAuthProviderHandler)
	register(bus, unlinkOAuthProviderHandler)
	register(bus, deleteUserHandler)
	register(bus, registerHandler)
	register(bus, loginHandler)
	register(bus, authenticateHandler)
	register(bus, logoutHandler)
	register(bus, refreshSessionHandler)
	register(bus, revokeSessionHandler)
	register(bus, batchRevokeSessionsHandler)

	return bus
}

type Bus struct {
	handlers sync.Map
}

func Send[R any, C Command[R]](ctx context.Context, bus *Bus, cmd C) (R, error) {
	var zero R

	raw, ok := bus.handlers.Load(typeOf[C]())
	if !ok {
		return zero, fmt.Errorf("no handler registered for %T", cmd)
	}

	result, err := raw.(erasedHandler)(ctx, cmd)
	if err != nil {
		return zero, err
	}

	return result.(R), nil
}

func register[R any, C Command[R]](bus *Bus, handler Handler[C, R]) {
	t := typeOf[C]()

	bus.handlers.Store(t, erasedHandler(func(ctx context.Context, cmd any) (any, error) {
		return handler.Handle(ctx, cmd.(C))
	}))
}

func typeOf[T any]() reflect.Type {
	return reflect.TypeOf((*T)(nil)).Elem()
}

type erasedHandler func(context.Context, any) (any, error)
