package query

import (
	"context"

	"github.com/velonyapp/identity/internal/application/common"
	"github.com/velonyapp/identity/internal/domain/vo"
)

type GetAuthentication struct {
	UserID string
}

type GetAuthenticationResult struct {
	Authentication common.AuthenticationResult
}

func (GetAuthentication) resultType() GetAuthenticationResult {
	return GetAuthenticationResult{}
}

type GetAuthenticationHandler Handler[GetAuthentication, GetAuthenticationResult]

type getAuthenticationHandler struct {
	authenticationQuery Authentication
}

func NewGetAuthenticationHandler(
	authenticationQuery Authentication,
) GetAuthenticationHandler {
	return &getAuthenticationHandler{
		authenticationQuery: authenticationQuery,
	}
}

func (h *getAuthenticationHandler) Handle(
	ctx context.Context,
	qry GetAuthentication,
) (GetAuthenticationResult, error) {
	userID, _ := vo.NewUserID(qry.UserID)

	authentication, err := h.authenticationQuery.Find(ctx,
		AuthenticationScope{
			UserID: userID,
		},
	)
	if err != nil {
		return GetAuthenticationResult{}, err
	}
	if authentication == nil {
		return GetAuthenticationResult{}, common.ErrUserNotFound
	}

	return GetAuthenticationResult{
		Authentication: *authentication,
	}, nil
}
