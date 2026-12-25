package auth

import (
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/golang-jwt/jwt/v5"
	"github.com/velonyapp/identity/internal/application/port"
	"github.com/velonyapp/identity/internal/conf"
	"github.com/velonyapp/identity/internal/domain/vo"
	"golang.org/x/oauth2"
)

var _ port.OAuthClient = (*oauthClient)(nil)

const (
	googleIssuerURL = "https://accounts.google.com"

	appleIssuerURL       = "https://appleid.apple.com"
	appleClientSecretTTL = 5 * time.Minute

	metaIssuerURL = "https://www.facebook.com"
	metaAuthURL   = "https://www.facebook.com/v22.0/dialog/oauth"
	metaTokenURL  = "https://graph.facebook.com/v22.0/oauth/access_token"
	metaJWKSURL   = "https://www.facebook.com/.well-known/oauth/openid/jwks/"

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

func (g *googleOAuthConfig) getProvider(httpClient *http.Client) (*oidc.Provider, *oidc.IDTokenVerifier, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.provider != nil && g.verifier != nil {
		return g.provider, g.verifier, nil
	}

	provider, err := oidc.NewProvider(oidc.ClientContext(context.Background(), httpClient), googleIssuerURL)
	if err != nil {
		return nil, nil, err
	}

	g.provider = provider
	g.verifier = provider.Verifier(&oidc.Config{
		ClientID: g.clientID,
	})

	return g.provider, g.verifier, nil
}

type appleOAuthConfig struct {
	clientID            string
	teamID              string
	keyID               string
	privateKey          *ecdsa.PrivateKey
	allowedRedirectURIs map[string]struct{}

	mu       sync.Mutex
	provider *oidc.Provider
	verifier *oidc.IDTokenVerifier
}

func (a *appleOAuthConfig) getProvider(httpClient *http.Client) (*oidc.Provider, *oidc.IDTokenVerifier, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.provider != nil && a.verifier != nil {
		return a.provider, a.verifier, nil
	}

	provider, err := oidc.NewProvider(oidc.ClientContext(context.Background(), httpClient), appleIssuerURL)
	if err != nil {
		return nil, nil, err
	}

	a.provider = provider
	a.verifier = provider.Verifier(&oidc.Config{
		ClientID: a.clientID,
	})

	return a.provider, a.verifier, nil
}

func (a *appleOAuthConfig) clientSecret() (string, error) {
	now := time.Now().UTC()

	token := jwt.NewWithClaims(jwt.SigningMethodES256, jwt.MapClaims{
		"iss": a.teamID,
		"iat": now.Unix(),
		"exp": now.Add(appleClientSecretTTL).Unix(),
		"aud": appleIssuerURL,
		"sub": a.clientID,
	})
	token.Header["kid"] = a.keyID

	return token.SignedString(a.privateKey)
}

type metaOAuthConfig struct {
	clientID            string
	clientSecret        string
	allowedRedirectURIs map[string]struct{}
	verifier            *oidc.IDTokenVerifier
}

type metaErrorResponse struct {
	Error struct {
		Type string `json:"type"`
		Code int    `json:"code"`
	} `json:"error"`
}

type oauthClient struct {
	google     *googleOAuthConfig
	apple      *appleOAuthConfig
	meta       *metaOAuthConfig
	httpClient *http.Client
	log        *slog.Logger
}

func NewOAuthClient(
	c *conf.Auth,
	log *slog.Logger,
) (port.OAuthClient, error) {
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

	if appleCfg := c.GetOauth().GetApple(); appleCfg != nil {
		privateKey, err := jwt.ParseECPrivateKeyFromPEM([]byte(appleCfg.GetPrivateKey()))
		if err != nil {
			return nil, fmt.Errorf("failed to parse Apple OAuth private key: %w", err)
		}

		allowed := make(map[string]struct{}, len(appleCfg.GetAllowedRedirectUris()))
		for _, uri := range appleCfg.GetAllowedRedirectUris() {
			allowed[uri] = struct{}{}
		}

		client.apple = &appleOAuthConfig{
			clientID:            appleCfg.GetClientId(),
			teamID:              appleCfg.GetTeamId(),
			keyID:               appleCfg.GetKeyId(),
			privateKey:          privateKey,
			allowedRedirectURIs: allowed,
		}
	}

	if metaCfg := c.GetOauth().GetMeta(); metaCfg != nil {
		allowed := make(map[string]struct{}, len(metaCfg.GetAllowedRedirectUris()))
		for _, uri := range metaCfg.GetAllowedRedirectUris() {
			allowed[uri] = struct{}{}
		}

		keySet := oidc.NewRemoteKeySet(oidc.ClientContext(context.Background(), client.httpClient), metaJWKSURL)
		verifier := oidc.NewVerifier(metaIssuerURL, keySet, &oidc.Config{
			ClientID: metaCfg.GetClientId(),
		})

		client.meta = &metaOAuthConfig{
			clientID:            metaCfg.GetClientId(),
			clientSecret:        metaCfg.GetClientSecret(),
			allowedRedirectURIs: allowed,
			verifier:            verifier,
		}
	}

	return client, nil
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
	case vo.OAuthProviderApple:
		if c.apple == nil {
			return port.OAuthIdentity{}, port.ErrUnsupportedOAuthProvider
		}
		return c.exchangeAppleCode(ctx, code, redirectURI, codeVerifier)
	case vo.OAuthProviderMeta:
		if c.meta == nil {
			return port.OAuthIdentity{}, port.ErrUnsupportedOAuthProvider
		}
		return c.exchangeMetaCode(ctx, code, redirectURI, codeVerifier)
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

	provider, verifier, err := c.google.getProvider(c.httpClient)
	if err != nil {
		c.log.ErrorContext(ctx,
			"failed to initialize Google OIDC provider",
			slog.Any("error", err),
		)
		return port.OAuthIdentity{}, err
	}

	httpCtx := oidc.ClientContext(ctx, c.httpClient)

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

func (c *oauthClient) exchangeAppleCode(
	ctx context.Context,
	code string,
	redirectURI string,
	codeVerifier string,
) (port.OAuthIdentity, error) {
	if _, ok := c.apple.allowedRedirectURIs[redirectURI]; !ok {
		return port.OAuthIdentity{}, port.ErrInvalidOAuthRedirectURI
	}
	if code == "" {
		return port.OAuthIdentity{}, port.ErrInvalidOAuthCode
	}

	provider, verifier, err := c.apple.getProvider(c.httpClient)
	if err != nil {
		c.log.ErrorContext(ctx,
			"failed to initialize Apple OIDC provider",
			slog.Any("error", err),
		)
		return port.OAuthIdentity{}, err
	}

	clientSecret, err := c.apple.clientSecret()
	if err != nil {
		c.log.ErrorContext(ctx,
			"failed to generate Apple OAuth client secret",
			slog.Any("error", err),
		)
		return port.OAuthIdentity{}, err
	}

	httpCtx := oidc.ClientContext(ctx, c.httpClient)

	endpoint := provider.Endpoint()
	endpoint.AuthStyle = oauth2.AuthStyleInParams

	oauth2Config := oauth2.Config{
		ClientID:     c.apple.clientID,
		ClientSecret: clientSecret,
		Endpoint:     endpoint,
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
			"failed to exchange Apple OAuth authorization code",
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
			"failed to verify Apple ID token",
			slog.Any("error", err),
		)
		return port.OAuthIdentity{}, port.ErrInvalidOAuthCode
	}
	if idToken.Subject == "" {
		return port.OAuthIdentity{}, port.ErrInvalidOAuthCode
	}

	return port.OAuthIdentity{
		Provider: vo.OAuthProviderApple,
		Subject:  idToken.Subject,
	}, nil
}

func (c *oauthClient) exchangeMetaCode(
	ctx context.Context,
	code string,
	redirectURI string,
	codeVerifier string,
) (port.OAuthIdentity, error) {
	if _, ok := c.meta.allowedRedirectURIs[redirectURI]; !ok {
		return port.OAuthIdentity{}, port.ErrInvalidOAuthRedirectURI
	}
	if code == "" {
		return port.OAuthIdentity{}, port.ErrInvalidOAuthCode
	}

	httpCtx := oidc.ClientContext(ctx, c.httpClient)

	oauth2Config := oauth2.Config{
		ClientID:     c.meta.clientID,
		ClientSecret: c.meta.clientSecret,
		Endpoint: oauth2.Endpoint{
			AuthURL:   metaAuthURL,
			TokenURL:  metaTokenURL,
			AuthStyle: oauth2.AuthStyleInParams,
		},
		RedirectURL: redirectURI,
	}

	var opts []oauth2.AuthCodeOption
	if codeVerifier != "" {
		opts = append(opts, oauth2.VerifierOption(codeVerifier))
	}

	token, err := oauth2Config.Exchange(httpCtx, code, opts...)
	if err != nil {
		var retrieveErr *oauth2.RetrieveError
		if errors.As(err, &retrieveErr) {
			if retrieveErr.ErrorCode == "invalid_grant" || retrieveErr.ErrorCode == "invalid_request" {
				return port.OAuthIdentity{}, port.ErrInvalidOAuthCode
			}

			var metaErr metaErrorResponse
			if json.Unmarshal(retrieveErr.Body, &metaErr) == nil &&
				metaErr.Error.Type == "OAuthException" &&
				(metaErr.Error.Code == 100 || metaErr.Error.Code == 190) {
				return port.OAuthIdentity{}, port.ErrInvalidOAuthCode
			}
		}

		c.log.ErrorContext(ctx,
			"failed to exchange Meta OAuth authorization code",
			slog.Any("error", err),
		)
		return port.OAuthIdentity{}, err
	}

	rawIDToken, ok := token.Extra("id_token").(string)
	if !ok || rawIDToken == "" {
		return port.OAuthIdentity{}, port.ErrInvalidOAuthCode
	}

	idToken, err := c.meta.verifier.Verify(httpCtx, rawIDToken)
	if err != nil {
		c.log.WarnContext(ctx,
			"failed to verify Meta ID token",
			slog.Any("error", err),
		)
		return port.OAuthIdentity{}, port.ErrInvalidOAuthCode
	}
	if idToken.Subject == "" {
		return port.OAuthIdentity{}, port.ErrInvalidOAuthCode
	}

	return port.OAuthIdentity{
		Provider: vo.OAuthProviderMeta,
		Subject:  idToken.Subject,
	}, nil
}
