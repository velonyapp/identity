package command

import (
	"context"
	"errors"

	"github.com/velonyapp/identity/internal/application/common"
	"github.com/velonyapp/identity/internal/application/port"
	"github.com/velonyapp/identity/internal/domain/entity"
	"github.com/velonyapp/identity/internal/domain/repo"
	"github.com/velonyapp/identity/internal/domain/vo"
)

type LinkOAuthProvider struct {
	UserID       string
	Provider     string
	Code         string
	RedirectURI  string
	CodeVerifier string
}

type LinkOAuthProviderResult struct {
	Authentication common.UserAuthenticationResult
}

func (LinkOAuthProvider) resultType() LinkOAuthProviderResult {
	return LinkOAuthProviderResult{}
}

type LinkOAuthProviderHandler Handler[LinkOAuthProvider, LinkOAuthProviderResult]

type linkOAuthProviderHandler struct {
	userRepo    repo.User
	unitOfWork  port.UnitOfWork
	oauthClient port.OAuthClient
}

func NewLinkOAuthProviderHandler(
	userRepo repo.User,
	unitOfWork port.UnitOfWork,
	oauthClient port.OAuthClient,
) LinkOAuthProviderHandler {
	return &linkOAuthProviderHandler{
		userRepo:    userRepo,
		unitOfWork:  unitOfWork,
		oauthClient: oauthClient,
	}
}

func (h *linkOAuthProviderHandler) Handle(
	ctx context.Context,
	cmd LinkOAuthProvider,
) (LinkOAuthProviderResult, error) {
	userID, _ := vo.NewUserID(cmd.UserID)

	provider, err := vo.NewOAuthProvider(cmd.Provider)
	if err != nil {
		return LinkOAuthProviderResult{}, common.ErrInvalidOAuthProvider
	}

	user, err := h.userRepo.FindByID(ctx, userID)
	if err != nil {
		return LinkOAuthProviderResult{}, err
	}
	if user == nil {
		return LinkOAuthProviderResult{}, common.ErrUserNotFound
	}
	if user.HasOAuthAuthStrategy(provider) {
		return LinkOAuthProviderResult{}, common.ErrOAuthProviderAlreadyLinked
	}

	identity, err := h.oauthClient.ExchangeCode(
		ctx,
		provider,
		cmd.Code,
		cmd.RedirectURI,
		cmd.CodeVerifier,
	)
	if err != nil {
		if errors.Is(err, port.ErrUnsupportedOAuthProvider) {
			return LinkOAuthProviderResult{}, common.ErrInvalidOAuthProvider
		}
		if errors.Is(err, port.ErrInvalidOAuthRedirectURI) {
			return LinkOAuthProviderResult{}, common.ErrInvalidOAuthRedirectURI
		}
		if errors.Is(err, port.ErrInvalidOAuthCode) {
			return LinkOAuthProviderResult{}, common.ErrInvalidOAuthCode
		}

		return LinkOAuthProviderResult{}, err
	}

	oauthStrategy, err := vo.NewOAuthAuthStrategy(identity.Provider, identity.Subject)
	if err != nil {
		return LinkOAuthProviderResult{}, common.ErrInvalidOAuthCode
	}

	if err := user.LinkOAuthAuthStrategy(oauthStrategy); err != nil {
		if errors.Is(err, entity.ErrOAuthAuthStrategyAlreadySet) {
			return LinkOAuthProviderResult{}, common.ErrOAuthProviderAlreadyLinked
		}

		return LinkOAuthProviderResult{}, err
	}

	if err := h.unitOfWork.Do(ctx, func(ctx context.Context) error {
		if err := h.userRepo.Save(ctx, user); err != nil {
			if errors.Is(err, repo.ErrOAuthAccountAlreadyExists) {
				return common.ErrOAuthAccountAlreadyExists
			}
			if errors.Is(err, repo.ErrUserVersionConflict) {
				return common.ErrVersionConflict
			}

			return err
		}

		return nil
	}); err != nil {
		return LinkOAuthProviderResult{}, err
	}

	oauthStrategies := user.OAuthAuthStrategies()
	oauthProviders := make([]string, len(oauthStrategies))
	for i, s := range oauthStrategies {
		oauthProviders[i] = s.Provider().String()
	}

	return LinkOAuthProviderResult{
		Authentication: common.UserAuthenticationResult{
			UserID:         user.ID().String(),
			PasswordSet:    user.HasLocalAuthStrategy(),
			OAuthProviders: oauthProviders,
		},
	}, nil
}
