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
	Authentication common.AuthenticationResult
}

func (LinkOAuthProvider) resultType() LinkOAuthProviderResult {
	return LinkOAuthProviderResult{}
}

type LinkOAuthProviderHandler Handler[LinkOAuthProvider, LinkOAuthProviderResult]

type linkOAuthProviderHandler struct {
	authenticationRepo repo.Authentication
	unitOfWork         port.UnitOfWork
	oauthClient        port.OAuthClient
}

func NewLinkOAuthProviderHandler(
	authenticationRepo repo.Authentication,
	unitOfWork port.UnitOfWork,
	oauthClient port.OAuthClient,
) LinkOAuthProviderHandler {
	return &linkOAuthProviderHandler{
		authenticationRepo: authenticationRepo,
		unitOfWork:         unitOfWork,
		oauthClient:        oauthClient,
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

	authentication, err := h.authenticationRepo.FindByUserID(ctx, userID)
	if err != nil {
		return LinkOAuthProviderResult{}, err
	}
	if authentication == nil {
		return LinkOAuthProviderResult{}, common.ErrUserNotFound
	}
	if authentication.HasOAuthStrategy(provider) {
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

	oauthStrategy, err := vo.NewOAuthStrategy(identity.Provider, identity.Subject)
	if err != nil {
		return LinkOAuthProviderResult{}, common.ErrInvalidOAuthCode
	}

	if err := authentication.LinkOAuthStrategy(oauthStrategy); err != nil {
		if errors.Is(err, entity.ErrOAuthStrategyAlreadySet) {
			return LinkOAuthProviderResult{}, common.ErrOAuthProviderAlreadyLinked
		}

		return LinkOAuthProviderResult{}, err
	}

	if err := h.unitOfWork.Do(ctx, func(ctx context.Context) error {
		if err := h.authenticationRepo.Save(ctx, authentication); err != nil {
			if errors.Is(err, repo.ErrOAuthAccountAlreadyExists) {
				return common.ErrOAuthAccountAlreadyExists
			}
			if errors.Is(err, repo.ErrAuthenticationVersionConflict) {
				return common.ErrVersionConflict
			}

			return err
		}

		return nil
	}); err != nil {
		return LinkOAuthProviderResult{}, err
	}

	oauthStrategies := authentication.OAuthStrategies()
	oauthProviders := make([]string, len(oauthStrategies))
	for i, s := range oauthStrategies {
		oauthProviders[i] = s.Provider().String()
	}

	return LinkOAuthProviderResult{
		Authentication: common.AuthenticationResult{
			UserID:         authentication.UserID().String(),
			PasswordSet:    authentication.HasLocalStrategy(),
			OAuthProviders: oauthProviders,
		},
	}, nil
}
