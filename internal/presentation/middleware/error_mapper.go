package middleware

import (
	"context"
	"errors"

	apiv1 "github.com/velonyapp/identity/gen/api/v1"
	applicationcommand "github.com/velonyapp/identity/internal/application/command"
	applicationcommon "github.com/velonyapp/identity/internal/application/common"
	presentationservice "github.com/velonyapp/identity/internal/presentation/service"

	kerrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/go-kratos/kratos/v3/middleware"
)

type ErrorMapper middleware.Middleware

func NewErrorMapper() ErrorMapper {
	return ErrorMapper(
		func(next middleware.Handler) middleware.Handler {
			return func(ctx context.Context, req any) (any, error) {
				reply, err := next(ctx, req)
				if err == nil {
					return reply, nil
				}

				var kratosErr *kerrors.Error
				if errors.As(err, &kratosErr) && kratosErr.Code < 500 {
					return reply, err
				}

				switch {
				// Presentation Service
				case errors.Is(err, presentationservice.ErrInvalidUserResourceName):
					return reply, kerrors.BadRequest("",
						presentationservice.ErrInvalidUserResourceName.Error(),
					)
				case errors.Is(err, presentationservice.ErrInvalidSessionResourceName):
					return reply, kerrors.BadRequest("",
						presentationservice.ErrInvalidSessionResourceName.Error(),
					)
				case errors.Is(err, presentationservice.ErrSessionParentMismatch):
					return reply, kerrors.BadRequest("",
						presentationservice.ErrSessionParentMismatch.Error(),
					)
				case errors.Is(err, presentationservice.ErrInvalidUserBatchSize):
					return reply, kerrors.BadRequest("",
						presentationservice.ErrInvalidUserBatchSize.Error(),
					)
				case errors.Is(err, presentationservice.ErrInvalidAuthenticationResourceName):
					return reply, kerrors.BadRequest("",
						presentationservice.ErrInvalidAuthenticationResourceName.Error(),
					)
				case errors.Is(err, presentationservice.ErrUnauthenticated):
					return reply, kerrors.Unauthorized("",
						presentationservice.ErrUnauthenticated.Error(),
					)
				case errors.Is(err, presentationservice.ErrForbidden):
					return reply, kerrors.Forbidden("",
						presentationservice.ErrForbidden.Error(),
					)

				// Application Command
				case errors.Is(err, applicationcommand.ErrInvalidCredentials):
					return reply, kerrors.Unauthorized("",
						applicationcommand.ErrInvalidCredentials.Error(),
					)
				case errors.Is(err, applicationcommand.ErrInvalidRefreshToken):
					return reply, kerrors.Unauthorized("",
						applicationcommand.ErrInvalidRefreshToken.Error(),
					)

				// Application Common
				case errors.Is(err, applicationcommon.ErrUsernameAlreadyExists):
					return reply, kerrors.Conflict(apiv1.ErrorReason_USERNAME_ALREADY_EXISTS.String(),
						applicationcommon.ErrUsernameAlreadyExists.Error(),
					)
				case errors.Is(err, applicationcommon.ErrEmailAlreadyExists):
					return reply, kerrors.Conflict(apiv1.ErrorReason_EMAIL_ALREADY_EXISTS.String(),
						applicationcommon.ErrEmailAlreadyExists.Error(),
					)
				case errors.Is(err, applicationcommon.ErrRateLimitExceeded):
					return reply, kerrors.New(429, "",
						applicationcommon.ErrRateLimitExceeded.Error(),
					)
				case errors.Is(err, applicationcommon.ErrVersionConflict):
					return reply, kerrors.Conflict(apiv1.ErrorReason_VERSION_CONFLICT.String(),
						applicationcommon.ErrVersionConflict.Error(),
					)
				case errors.Is(err, applicationcommon.ErrChangeNotRequested):
					return reply, kerrors.BadRequest(apiv1.ErrorReason_CHANGE_NOT_REQUESTED.String(),
						applicationcommon.ErrChangeNotRequested.Error(),
					)
				case errors.Is(err, applicationcommon.ErrChangeRequestExpired):
					return reply, kerrors.BadRequest(apiv1.ErrorReason_CHANGE_REQUEST_EXPIRED.String(),
						applicationcommon.ErrChangeRequestExpired.Error(),
					)
				case errors.Is(err, applicationcommon.ErrUserNotFound):
					return reply, kerrors.NotFound("",
						applicationcommon.ErrUserNotFound.Error(),
					)
				case errors.Is(err, applicationcommon.ErrSessionNotFound):
					return reply, kerrors.NotFound("",
						applicationcommon.ErrSessionNotFound.Error(),
					)
				case errors.Is(err, applicationcommon.ErrInvalidUsername):
					return reply, kerrors.BadRequest(apiv1.ErrorReason_USERNAME_INVALID.String(),
						applicationcommon.ErrInvalidUsername.Error(),
					)
				case errors.Is(err, applicationcommon.ErrInvalidEmail):
					return reply, kerrors.BadRequest("",
						applicationcommon.ErrInvalidEmail.Error(),
					)
				case errors.Is(err, applicationcommon.ErrInvalidPassword):
					return reply, kerrors.BadRequest(apiv1.ErrorReason_PASSWORD_INVALID.String(),
						applicationcommon.ErrInvalidPassword.Error(),
					)
				case errors.Is(err, applicationcommon.ErrInvalidCurrentPassword):
					return reply, kerrors.BadRequest(apiv1.ErrorReason_CURRENT_PASSWORD_INVALID.String(),
						applicationcommon.ErrInvalidCurrentPassword.Error(),
					)
				case errors.Is(err, applicationcommon.ErrPasswordAlreadySet):
					return reply, kerrors.Conflict("",
						applicationcommon.ErrPasswordAlreadySet.Error(),
					)
				case errors.Is(err, applicationcommon.ErrPasswordNotSet):
					return reply, kerrors.BadRequest("",
						applicationcommon.ErrPasswordNotSet.Error(),
					)
				case errors.Is(err, applicationcommon.ErrCannotRemoveLastAuthStrategy):
					return reply, kerrors.BadRequest(apiv1.ErrorReason_CANNOT_REMOVE_LAST_AUTH_STRATEGY.String(),
						applicationcommon.ErrCannotRemoveLastAuthStrategy.Error(),
					)
				case errors.Is(err, applicationcommon.ErrInvalidRequestToken):
					return reply, kerrors.BadRequest(apiv1.ErrorReason_REQUEST_TOKEN_INVALID.String(),
						applicationcommon.ErrInvalidRequestToken.Error(),
					)
				case errors.Is(err, applicationcommon.ErrInvalidOAuthProvider):
					return reply, kerrors.BadRequest("",
						applicationcommon.ErrInvalidOAuthProvider.Error(),
					)
				case errors.Is(err, applicationcommon.ErrInvalidOAuthCode):
					return reply, kerrors.BadRequest("",
						applicationcommon.ErrInvalidOAuthCode.Error(),
					)
				case errors.Is(err, applicationcommon.ErrInvalidOAuthRedirectURI):
					return reply, kerrors.BadRequest("",
						applicationcommon.ErrInvalidOAuthRedirectURI.Error(),
					)
				case errors.Is(err, applicationcommon.ErrOAuthProviderAlreadyLinked):
					return reply, kerrors.Conflict(apiv1.ErrorReason_OAUTH_PROVIDER_ALREADY_LINKED.String(),
						applicationcommon.ErrOAuthProviderAlreadyLinked.Error(),
					)
				case errors.Is(err, applicationcommon.ErrOAuthProviderNotLinked):
					return reply, kerrors.BadRequest("",
						applicationcommon.ErrOAuthProviderNotLinked.Error(),
					)
				case errors.Is(err, applicationcommon.ErrOAuthAccountAlreadyExists):
					return reply, kerrors.Conflict(apiv1.ErrorReason_OAUTH_ACCOUNT_ALREADY_EXISTS.String(),
						applicationcommon.ErrOAuthAccountAlreadyExists.Error(),
					)

				default:
					return reply, kerrors.InternalServer("",
						"internal server error",
					).WithCause(err)
				}
			}
		},
	)
}

func (m ErrorMapper) Middleware() middleware.Middleware {
	return middleware.Middleware(m)
}
