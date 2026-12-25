package query

import (
	"context"
	"fmt"
	"reflect"
	"sync"
)

func NewBus(
	getUserHandler GetUserHandler,
	batchGetUsersHandler BatchGetUsersHandler,
	lookupUsersHandler LookupUsersHandler,
	getUserAuthenticationHandler GetUserAuthenticationHandler,
	getSessionHandler GetSessionHandler,
	listSessionsHandler ListSessionsHandler,
) *Bus {
	bus := &Bus{}

	register(bus, getUserHandler)
	register(bus, batchGetUsersHandler)
	register(bus, lookupUsersHandler)
	register(bus, getUserAuthenticationHandler)
	register(bus, getSessionHandler)
	register(bus, listSessionsHandler)

	return bus
}

type Bus struct {
	handlers sync.Map
}

func Send[R any, Q Query[R]](ctx context.Context, bus *Bus, query Q) (R, error) {
	var zero R

	raw, ok := bus.handlers.Load(typeOf[Q]())
	if !ok {
		return zero, fmt.Errorf("no handler registered for %T", query)
	}

	result, err := raw.(erasedHandler)(ctx, query)
	if err != nil {
		return zero, err
	}

	return result.(R), nil
}

func register[R any, Q Query[R]](bus *Bus, handler Handler[Q, R]) {
	t := typeOf[Q]()

	bus.handlers.Store(t, erasedHandler(func(ctx context.Context, query any) (any, error) {
		return handler.Handle(ctx, query.(Q))
	}))
}

func typeOf[T any]() reflect.Type {
	return reflect.TypeOf((*T)(nil)).Elem()
}

type erasedHandler func(context.Context, any) (any, error)
