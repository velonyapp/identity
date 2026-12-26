package application

import (
	"github.com/velonyapp/identity/internal/application/command"
	"github.com/velonyapp/identity/internal/application/domainevent"
	"github.com/velonyapp/identity/internal/application/query"

	"github.com/google/wire"
)

var ProviderSet = wire.NewSet(
	command.NewBus,
	command.NewChangeUsernameHandler,
	command.NewRequestEmailChangeHandler,
	command.NewConfirmEmailChangeHandler,
	command.NewRemoveEmailHandler,
	command.NewRequestAvatarChangeHandler,
	command.NewConfirmAvatarChangeHandler,
	command.NewRemoveAvatarHandler,
	command.NewSetPasswordHandler,
	command.NewChangePasswordHandler,
	command.NewRemovePasswordHandler,
	command.NewLinkOAuthProviderHandler,
	command.NewUnlinkOAuthProviderHandler,
	command.NewDeleteUserHandler,
	command.NewRegisterHandler,
	command.NewLoginHandler,
	command.NewAuthenticateHandler,
	command.NewLogoutHandler,
	command.NewRefreshSessionHandler,
	command.NewRevokeSessionHandler,
	command.NewBatchRevokeSessionsHandler,
	query.NewBus,
	query.NewGetUserHandler,
	query.NewBatchGetUsersHandler,
	query.NewLookupUsersHandler,
	query.NewGetAuthenticationHandler,
	query.NewGetSessionHandler,
	query.NewListSessionsHandler,
	domainevent.NewDispatcher,
	domainevent.NewUserCreatedHandler,
	domainevent.NewUserUpdatedHandler,
	domainevent.NewUserDeletedHandler,
)
