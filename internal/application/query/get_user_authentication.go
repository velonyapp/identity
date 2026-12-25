package query

import (
	"context"

	"github.com/velonyapp/identity/internal/application/common"
	"github.com/velonyapp/identity/internal/domain/vo"
)

type GetUserAuthentication struct {
	UserID string
}

type GetUserAuthenticationResult struct {
	Authentication common.UserAuthenticationResult
}

func (GetUserAuthentication) resultType() GetUserAuthenticationResult {
	return GetUserAuthenticationResult{}
}

type GetUserAuthenticationHandler Handler[GetUserAuthentication, GetUserAuthenticationResult]

type getUserAuthenticationHandler struct {
	userQuery User
}

func NewGetUserAuthenticationHandler(
	userQuery User,
) GetUserAuthenticationHandler {
	return &getUserAuthenticationHandler{
		userQuery: userQuery,
	}
}

func (h *getUserAuthenticationHandler) Handle(
	ctx context.Context,
	qry GetUserAuthentication,
) (GetUserAuthenticationResult, error) {
	userID, _ := vo.NewUserID(qry.UserID)

	authentication, err := h.userQuery.FindAuthentication(ctx, userID)
	if err != nil {
		return GetUserAuthenticationResult{}, err
	}
	if authentication == nil {
		return GetUserAuthenticationResult{}, common.ErrUserNotFound
	}

	return GetUserAuthenticationResult{
		Authentication: *authentication,
	}, nil
}
