package auth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

type IdentityClaims struct {
	Subject       string   `json:"sub"`
	Email         string   `json:"email"`
	EmailVerified bool     `json:"email_verified"`
	Name          string   `json:"name"`
	Groups        []string `json:"groups,omitempty"`
}

type AuthStrength struct {
	Provider string    `json:"provider,omitempty"`
	ACR      string    `json:"acr,omitempty"`
	AMR      []string  `json:"amr,omitempty"`
	AuthTime time.Time `json:"authTime,omitempty"`
	SID      string    `json:"sid,omitempty"`
	StepUpAt time.Time `json:"stepUpAt,omitempty"`
}

type OIDCIdentity struct {
	Claims       IdentityClaims
	RawIDToken   string
	AuthStrength AuthStrength
}

type OIDCClient struct {
	provider *oidc.Provider
	verifier *oidc.IDTokenVerifier
	config   *oauth2.Config
}

func NewOIDCClient(ctx context.Context, issuer, clientID, clientSecret, redirectURI, scopes string) (*OIDCClient, error) {
	provider, err := oidc.NewProvider(ctx, issuer)
	if err != nil {
		return nil, fmt.Errorf("discover oidc provider: %w", err)
	}

	oauthScopes := strings.Fields(scopes)
	if len(oauthScopes) == 0 {
		oauthScopes = []string{oidc.ScopeOpenID, "profile", "email"}
	}

	return &OIDCClient{
		provider: provider,
		verifier: provider.Verifier(&oidc.Config{ClientID: clientID}),
		config: &oauth2.Config{
			ClientID:     clientID,
			ClientSecret: clientSecret,
			Endpoint:     provider.Endpoint(),
			RedirectURL:  redirectURI,
			Scopes:       oauthScopes,
		},
	}, nil
}

type AuthorizeOptions struct {
	LoginHint string
	StepUp    bool
	ACRValues string
}

func (c *OIDCClient) AuthorizeURL(state, nonce, codeVerifier string, opts AuthorizeOptions) string {
	options := []oauth2.AuthCodeOption{
		oidc.Nonce(nonce),
		oauth2.SetAuthURLParam("code_challenge", pkceS256(codeVerifier)),
		oauth2.SetAuthURLParam("code_challenge_method", "S256"),
	}
	if strings.TrimSpace(opts.LoginHint) != "" {
		options = append(options, oauth2.SetAuthURLParam("login_hint", strings.TrimSpace(opts.LoginHint)))
	}
	if opts.StepUp {
		options = append(options, oauth2.SetAuthURLParam("prompt", "login"), oauth2.SetAuthURLParam("max_age", "0"))
		if strings.TrimSpace(opts.ACRValues) != "" {
			options = append(options, oauth2.SetAuthURLParam("acr_values", strings.TrimSpace(opts.ACRValues)))
		}
	}
	return c.config.AuthCodeURL(state, options...)
}

func (c *OIDCClient) ExchangeCode(ctx context.Context, code, codeVerifier, expectedNonce string) (OIDCIdentity, error) {
	token, err := c.config.Exchange(ctx, code, oauth2.SetAuthURLParam("code_verifier", codeVerifier))
	if err != nil {
		return OIDCIdentity{}, fmt.Errorf("exchange authorization code: %w", err)
	}

	rawIDToken, ok := token.Extra("id_token").(string)
	if !ok || rawIDToken == "" {
		return OIDCIdentity{}, fmt.Errorf("id_token missing from token response")
	}

	idToken, err := c.verifier.Verify(ctx, rawIDToken)
	if err != nil {
		return OIDCIdentity{}, fmt.Errorf("verify id token: %w", err)
	}

	var verified struct {
		Subject  string   `json:"sub"`
		Nonce    string   `json:"nonce"`
		ACR      string   `json:"acr"`
		AMR      []string `json:"amr"`
		AuthTime int64    `json:"auth_time"`
		SID      string   `json:"sid"`
	}
	if err := idToken.Claims(&verified); err != nil {
		return OIDCIdentity{}, fmt.Errorf("decode id token claims: %w", err)
	}
	if verified.Nonce != expectedNonce {
		return OIDCIdentity{}, fmt.Errorf("oidc nonce mismatch")
	}

	userInfo, err := c.provider.UserInfo(ctx, oauth2.StaticTokenSource(token))
	if err != nil {
		return OIDCIdentity{}, fmt.Errorf("fetch userinfo: %w", err)
	}

	var claims IdentityClaims
	if err := userInfo.Claims(&claims); err != nil {
		return OIDCIdentity{}, fmt.Errorf("decode userinfo claims: %w", err)
	}

	claims.Subject = verified.Subject
	strength := AuthStrength{
		Provider: "zitadel",
		ACR:      verified.ACR,
		AMR:      verified.AMR,
		SID:      verified.SID,
		StepUpAt: time.Now().UTC(),
	}
	if verified.AuthTime > 0 {
		strength.AuthTime = time.Unix(verified.AuthTime, 0).UTC()
	}
	return OIDCIdentity{
		Claims:       claims,
		RawIDToken:   rawIDToken,
		AuthStrength: strength,
	}, nil
}

func pkceS256(codeVerifier string) string {
	hash := sha256.Sum256([]byte(codeVerifier))
	return base64.RawURLEncoding.EncodeToString(hash[:])
}
