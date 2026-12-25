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
	userQuery User
}

func NewGetAuthenticationHandler(
	userQuery User,
) GetAuthenticationHandler {
	return &getAuthenticationHandler{
		userQuery: userQuery,
	}
}

func (h *getAuthenticationHandler) Handle(
	ctx context.Context,
	qry GetAuthentication,
) (GetAuthenticationResult, error) {
	userID, _ := vo.NewUserID(qry.UserID)

	authentication, err := h.userQuery.FindAuthentication(ctx, userID)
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
