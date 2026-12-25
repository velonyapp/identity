package infrastructure

import (
	"github.com/velonyapp/identity/internal/infrastructure/auth"
	"github.com/velonyapp/identity/internal/infrastructure/data/mysql"
	"github.com/velonyapp/identity/internal/infrastructure/gateway/asset"
	"github.com/velonyapp/identity/internal/infrastructure/messaging/protobuf"

	"github.com/google/wire"
)

var ProviderSet = wire.NewSet(
	mysql.NewConnection,
	mysql.NewUnitOfWork,
	mysql.NewUserRepo,
	mysql.NewAuthenticationRepo,
	mysql.NewSessionRepo,
	mysql.NewAvatarRepo,
	mysql.NewUserQuery,
	mysql.NewAuthenticationQuery,
	mysql.NewSessionQuery,
	mysql.NewEventPublisher,
	mysql.NewJobPublisher,
	protobuf.NewEventEncoder,
	protobuf.NewJobEncoder,
	auth.NewPasswordManager,
	auth.NewEmailChangeRequestTokenManager,
	auth.NewAccessTokenManager,
	auth.NewSessionTokenManager,
	auth.NewOAuthClient,
	asset.NewClient,
	asset.NewService,
)
