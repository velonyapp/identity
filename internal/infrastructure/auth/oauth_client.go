package auth

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/velonyapp/identity/internal/application/port"
	"github.com/velonyapp/identity/internal/conf"
	"github.com/velonyapp/identity/internal/domain/vo"
	"golang.org/x/oauth2"
)

var _ port.OAuthClient = (*oauthClient)(nil)

const (
	googleIssuerURL  = "https://accounts.google.com"
	oauthHTTPTimeout = 10 * time.Second
)

type googleOAuthConfig struct {
	clientID            string
	clientSecret        string
	allowedRedirectURIs map[string]struct{}

	mu       sync.Mutex
	provider *oidc.Provider
	verifier *oidc.IDTokenVerifier
}

func (g *googleOAuthConfig) getProvider(ctx context.Context) (*oidc.Provider, *oidc.IDTokenVerifier, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.provider != nil && g.verifier != nil {
		return g.provider, g.verifier, nil
	}

	provider, err := oidc.NewProvider(ctx, googleIssuerURL)
	if err != nil {
		return nil, nil, err
	}

	g.provider = provider
	g.verifier = provider.Verifier(&oidc.Config{
		ClientID: g.clientID,
	})

	return g.provider, g.verifier, nil
}

type oauthClient struct {
	google     *googleOAuthConfig
	httpClient *http.Client
	log        *slog.Logger
}

func NewOAuthClient(
	c *conf.Auth,
	log *slog.Logger,
) port.OAuthClient {
	client := &oauthClient{
		httpClient: &http.Client{
			Timeout: oauthHTTPTimeout,
		},
		log: log,
	}

	if googleCfg := c.GetOauth().GetGoogle(); googleCfg != nil {
		allowed := make(map[string]struct{}, len(googleCfg.GetAllowedRedirectUris()))
		for _, uri := range googleCfg.GetAllowedRedirectUris() {
			allowed[uri] = struct{}{}
		}

		client.google = &googleOAuthConfig{
			clientID:            googleCfg.GetClientId(),
			clientSecret:        googleCfg.GetClientSecret(),
			allowedRedirectURIs: allowed,
		}
	}

	return client
}

func (c *oauthClient) ExchangeCode(
	ctx context.Context,
	provider vo.OAuthProvider,
	code string,
	redirectURI string,
	codeVerifier string,
) (port.OAuthIdentity, error) {
	switch provider {
	case vo.OAuthProviderGoogle:
		if c.google == nil {
			return port.OAuthIdentity{}, port.ErrUnsupportedOAuthProvider
		}
		return c.exchangeGoogleCode(ctx, code, redirectURI, codeVerifier)
	default:
		return port.OAuthIdentity{}, port.ErrUnsupportedOAuthProvider
	}
}

func (c *oauthClient) exchangeGoogleCode(
	ctx context.Context,
	code string,
	redirectURI string,
	codeVerifier string,
) (port.OAuthIdentity, error) {
	if _, ok := c.google.allowedRedirectURIs[redirectURI]; !ok {
		return port.OAuthIdentity{}, port.ErrInvalidOAuthRedirectURI
	}
	if code == "" {
		return port.OAuthIdentity{}, port.ErrInvalidOAuthCode
	}

	httpCtx := oidc.ClientContext(ctx, c.httpClient)

	provider, verifier, err := c.google.getProvider(httpCtx)
	if err != nil {
		c.log.ErrorContext(ctx,
			"failed to initialize Google OIDC provider",
			slog.Any("error", err),
		)
		return port.OAuthIdentity{}, err
	}

	oauth2Config := oauth2.Config{
		ClientID:     c.google.clientID,
		ClientSecret: c.google.clientSecret,
		Endpoint:     provider.Endpoint(),
		RedirectURL:  redirectURI,
	}

	var opts []oauth2.AuthCodeOption
	if codeVerifier != "" {
		opts = append(opts, oauth2.VerifierOption(codeVerifier))
	}

	token, err := oauth2Config.Exchange(httpCtx, code, opts...)
	if err != nil {
		var retrieveErr *oauth2.RetrieveError
		if errors.As(err, &retrieveErr) && (retrieveErr.ErrorCode == "invalid_grant" || retrieveErr.ErrorCode == "invalid_request") {
			return port.OAuthIdentity{}, port.ErrInvalidOAuthCode
		}

		c.log.ErrorContext(ctx,
			"failed to exchange Google OAuth authorization code",
			slog.Any("error", err),
		)
		return port.OAuthIdentity{}, err
	}

	rawIDToken, ok := token.Extra("id_token").(string)
	if !ok || rawIDToken == "" {
		return port.OAuthIdentity{}, port.ErrInvalidOAuthCode
	}

	idToken, err := verifier.Verify(httpCtx, rawIDToken)
	if err != nil {
		c.log.WarnContext(ctx,
			"failed to verify Google ID token",
			slog.Any("error", err),
		)
		return port.OAuthIdentity{}, port.ErrInvalidOAuthCode
	}
	if idToken.Subject == "" {
		return port.OAuthIdentity{}, port.ErrInvalidOAuthCode
	}

	return port.OAuthIdentity{
		Provider: vo.OAuthProviderGoogle,
		Subject:  idToken.Subject,
	}, nil
}
