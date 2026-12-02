package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

// TokenSource hands out an access token, renewing it when needed.
type TokenSource interface {
	Token(ctx context.Context) (string, error)
}

// Renewer is a TokenSource that can replace its access token before it
// expires. What an access token allows is fixed when it is issued (the
// organisations it lists, for one), so a change to that needs a new token.
type Renewer interface {
	Renew(ctx context.Context) error
}

// ErrTokenNotRenewable means the client holds an access token it was handed
// and cannot get another one itself.
var ErrTokenNotRenewable = errors.New("platform: the access token cannot be renewed by this client")

// ErrNotSignedIn means no usable credentials were configured.
var ErrNotSignedIn = errors.New("platform: not signed in")

// OAuth describes the identity provider the platform signs in with.
type OAuth struct {
	// Endpoint is the gateway's GraphQL endpoint. When set, whatever is left
	// empty below is read from the gateway's configuration document before
	// the defaults apply.
	Endpoint string
	TokenURL string
	// DeviceURL starts the device sign-in. Empty derives it from TokenURL.
	DeviceURL  string
	ClientID   string
	HTTPClient *http.Client
}

func (o OAuth) withDefaults() OAuth {
	if o.TokenURL == "" {
		o.TokenURL = DefaultTokenURL
	}
	if o.ClientID == "" {
		o.ClientID = DefaultClientID
	}
	if o.DeviceURL == "" {
		o.DeviceURL = strings.TrimSuffix(strings.TrimSuffix(o.TokenURL, "/"), "/token") + "/device/"
	}
	if o.HTTPClient == nil {
		o.HTTPClient = &http.Client{Timeout: 30 * time.Second}
	}
	return o
}

// TokenSet is what the identity provider hands out.
type TokenSet struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token,omitempty"`
	Expiry       time.Time `json:"expiry,omitempty"`
}

// Valid reports whether the access token can still be used for a request.
func (t TokenSet) Valid(now time.Time) bool {
	return t.AccessToken != "" && (t.Expiry.IsZero() || t.Expiry.Sub(now) > 30*time.Second)
}

// OAuthError is the identity provider refusing a token request.
type OAuthError struct {
	Status      int
	Code        string
	Description string
}

// Error implements error.
func (e *OAuthError) Error() string {
	switch {
	case e.Description != "":
		return fmt.Sprintf("sign-in refused: %s", e.Description)
	case e.Code != "":
		return fmt.Sprintf("sign-in refused: %s", e.Code)
	}
	return fmt.Sprintf("sign-in refused: the identity provider answered %d", e.Status)
}

func (o OAuth) post(ctx context.Context, target string, form url.Values, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := o.HTTPClient.Do(req)
	if err != nil {
		return fmt.Errorf("reaching the identity provider: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		refused := &OAuthError{Status: resp.StatusCode}
		var parsed struct {
			Error       string `json:"error"`
			Description string `json:"error_description"`
		}
		if json.Unmarshal(body, &parsed) == nil {
			refused.Code, refused.Description = parsed.Error, parsed.Description
		}
		return refused
	}
	return json.Unmarshal(body, out)
}

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
}

func (r tokenResponse) set(now time.Time) (TokenSet, error) {
	if r.AccessToken == "" {
		return TokenSet{}, errors.New("the identity provider returned no access token")
	}
	set := TokenSet{AccessToken: r.AccessToken, RefreshToken: r.RefreshToken}
	if r.ExpiresIn > 0 {
		set.Expiry = now.Add(time.Duration(r.ExpiresIn) * time.Second)
	}
	return set, nil
}

// ServiceAccount exchanges a service account's name and secret for a token.
func (o OAuth) ServiceAccount(ctx context.Context, name, secret string) (TokenSet, error) {
	o = o.resolve(ctx)
	var out tokenResponse
	err := o.post(ctx, o.TokenURL, url.Values{
		"grant_type": {"client_credentials"},
		"client_id":  {o.ClientID},
		"username":   {name},
		"password":   {secret},
		"scope":      {"profile"},
	}, &out)
	if err != nil {
		return TokenSet{}, err
	}
	return out.set(time.Now())
}

// Workload exchanges a signed token that identifies a workload, such as a
// Kubernetes service-account token projected for the identity provider, for
// an access token (client credentials with a JWT client assertion, RFC
// 7523). No secret is stored anywhere. scope may be empty.
func (o OAuth) Workload(ctx context.Context, assertion, scope string) (TokenSet, error) {
	o = o.resolve(ctx)
	form := url.Values{
		"grant_type":            {"client_credentials"},
		"client_id":             {o.ClientID},
		"client_assertion_type": {"urn:ietf:params:oauth:client-assertion-type:jwt-bearer"},
		"client_assertion":      {assertion},
	}
	if scope != "" {
		form.Set("scope", scope)
	}
	var out tokenResponse
	if err := o.post(ctx, o.TokenURL, form, &out); err != nil {
		return TokenSet{}, err
	}
	return out.set(time.Now())
}

// Refresh trades a refresh token for a new token set.
func (o OAuth) Refresh(ctx context.Context, refreshToken string) (TokenSet, error) {
	o = o.resolve(ctx)
	var out tokenResponse
	err := o.post(ctx, o.TokenURL, url.Values{
		"grant_type":    {"refresh_token"},
		"client_id":     {o.ClientID},
		"refresh_token": {refreshToken},
	}, &out)
	if err != nil {
		return TokenSet{}, err
	}
	set, err := out.set(time.Now())
	if err == nil && set.RefreshToken == "" {
		set.RefreshToken = refreshToken
	}
	return set, err
}

// DeviceCode is a pending device sign-in: the person opens VerificationURI
// in a browser and confirms UserCode there.
type DeviceCode struct {
	DeviceCode              string `json:"device_code"`
	UserCode                string `json:"user_code"`
	VerificationURI         string `json:"verification_uri"`
	VerificationURIComplete string `json:"verification_uri_complete"`
	ExpiresIn               int    `json:"expires_in"`
	Interval                int    `json:"interval"`
}

// deviceScopes asks for the profile the platform reads and for a refresh
// token, so a person signs in once and not every few minutes.
const deviceScopes = "openid profile email offline_access"

// StartDevice begins a device sign-in.
func (o OAuth) StartDevice(ctx context.Context) (DeviceCode, error) {
	o = o.resolve(ctx)
	var out DeviceCode
	err := o.post(ctx, o.DeviceURL, url.Values{"client_id": {o.ClientID}, "scope": {deviceScopes}}, &out)
	if err != nil {
		return DeviceCode{}, err
	}
	if out.DeviceCode == "" || out.VerificationURI == "" {
		return DeviceCode{}, errors.New("the identity provider does not offer device sign-in")
	}
	return out, nil
}

// WaitDevice polls until the person has confirmed the sign-in, refused it,
// or the code has expired.
func (o OAuth) WaitDevice(ctx context.Context, code DeviceCode) (TokenSet, error) {
	o = o.resolve(ctx)
	interval := time.Duration(code.Interval) * time.Second
	if interval <= 0 {
		interval = 5 * time.Second
	}
	deadline := time.Now().Add(time.Duration(code.ExpiresIn) * time.Second)
	if code.ExpiresIn <= 0 {
		deadline = time.Now().Add(10 * time.Minute)
	}
	for {
		var out tokenResponse
		err := o.post(ctx, o.TokenURL, url.Values{
			"grant_type":  {"urn:ietf:params:oauth:grant-type:device_code"},
			"client_id":   {o.ClientID},
			"device_code": {code.DeviceCode},
		}, &out)
		if err == nil {
			return out.set(time.Now())
		}
		var refused *OAuthError
		if !errors.As(err, &refused) {
			return TokenSet{}, err
		}
		switch refused.Code {
		case "authorization_pending":
		case "slow_down":
			interval += 5 * time.Second
		case "expired_token":
			return TokenSet{}, errors.New("the sign-in code expired before it was confirmed")
		case "access_denied":
			return TokenSet{}, errors.New("the sign-in was refused in the browser")
		default:
			return TokenSet{}, err
		}
		if time.Now().Add(interval).After(deadline) {
			return TokenSet{}, errors.New("the sign-in code expired before it was confirmed")
		}
		select {
		case <-ctx.Done():
			return TokenSet{}, ctx.Err()
		case <-time.After(interval):
		}
	}
}

// StaticToken is a ready access token that is used until it stops working.
type StaticToken string

// Token implements TokenSource.
func (t StaticToken) Token(context.Context) (string, error) {
	if t == "" {
		return "", ErrNotSignedIn
	}
	return string(t), nil
}

// ServiceAccountSource signs in as a service account and renews the token
// shortly before it expires.
type ServiceAccountSource struct {
	OAuth  OAuth
	Name   string
	Secret string

	mu      sync.Mutex
	current TokenSet
}

// Token implements TokenSource.
func (s *ServiceAccountSource) Token(ctx context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current.Valid(time.Now()) {
		return s.current.AccessToken, nil
	}
	set, err := s.OAuth.ServiceAccount(ctx, s.Name, s.Secret)
	if err != nil {
		return "", err
	}
	s.current = set
	return set.AccessToken, nil
}

// Renew implements Renewer: it signs in again now.
func (s *ServiceAccountSource) Renew(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	set, err := s.OAuth.ServiceAccount(ctx, s.Name, s.Secret)
	if err != nil {
		return err
	}
	s.current = set
	return nil
}

// WorkloadIdentitySource signs in with the token in TokenFile and renews
// the access token shortly before it expires. The file is read again for
// every exchange, because whoever projects it also rotates it.
type WorkloadIdentitySource struct {
	OAuth OAuth
	// TokenFile holds the workload's signed token, for example a projected
	// Kubernetes service-account token whose audience is the identity
	// provider.
	TokenFile string
	// Scope is sent with the exchange when it is not empty.
	Scope string

	mu      sync.Mutex
	current TokenSet
}

// Token implements TokenSource.
func (s *WorkloadIdentitySource) Token(ctx context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current.Valid(time.Now()) {
		return s.current.AccessToken, nil
	}
	if s.TokenFile == "" {
		return "", fmt.Errorf("%w: no workload token file is set", ErrNotSignedIn)
	}
	raw, err := os.ReadFile(s.TokenFile)
	if err != nil {
		return "", fmt.Errorf("platform: reading the workload token: %w", err)
	}
	assertion := strings.TrimSpace(string(raw))
	if assertion == "" {
		return "", fmt.Errorf("%w: the workload token file %s is empty", ErrNotSignedIn, s.TokenFile)
	}
	set, err := s.OAuth.Workload(ctx, assertion, s.Scope)
	if err != nil {
		return "", err
	}
	s.current = set
	return set.AccessToken, nil
}

// RefreshingSource uses a stored token set and renews it with its refresh
// token. Save, when set, is told about every renewed set so it can be kept.
type RefreshingSource struct {
	OAuth OAuth
	Set   TokenSet
	Save  func(TokenSet) error

	mu sync.Mutex
}

// Token implements TokenSource.
func (s *RefreshingSource) Token(ctx context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Set.Valid(time.Now()) {
		return s.Set.AccessToken, nil
	}
	if s.Set.RefreshToken == "" {
		if s.Set.AccessToken == "" {
			return "", ErrNotSignedIn
		}
		return "", ErrSessionExpired
	}
	set, err := s.OAuth.Refresh(ctx, s.Set.RefreshToken)
	if err != nil {
		var refused *OAuthError
		if errors.As(err, &refused) {
			return "", ErrSessionExpired
		}
		return "", err
	}
	s.Set = set
	if s.Save != nil {
		// A token that could not be saved still works for this run.
		_ = s.Save(set)
	}
	return set.AccessToken, nil
}

// Renew implements Renewer: it trades the refresh token for a new set now.
func (s *RefreshingSource) Renew(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Set.RefreshToken == "" {
		return ErrTokenNotRenewable
	}
	set, err := s.OAuth.Refresh(ctx, s.Set.RefreshToken)
	if err != nil {
		var refused *OAuthError
		if errors.As(err, &refused) {
			return ErrSessionExpired
		}
		return err
	}
	s.Set = set
	if s.Save != nil {
		_ = s.Save(set)
	}
	return nil
}

// ErrSessionExpired means the stored sign-in can no longer be renewed.
var ErrSessionExpired = fmt.Errorf("%w: the session has expired", ErrNotSignedIn)
