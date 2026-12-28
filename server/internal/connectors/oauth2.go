package connectors

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"area/server/internal/connectors/discord"
	"area/server/internal/secret"
)

// OAuth2Provider is how a service is linked through OAuth2 (ADR 0016): the
// endpoints and scopes of the service, and the client of this server there.
type OAuth2Provider struct {
	AuthorizeURL string
	TokenURL     string
	Scopes       []string
	// PKCE is true when the service accepts a code challenge (RFC 7636).
	PKCE bool
	// AddsBot is true when the link adds the bot of the application to a
	// server of the user (Discord, ADR 0019). The answer of the exchange
	// names that server, which becomes the account of the Subscription, and
	// the token of the user is not kept: the nodes act with the bot's.
	AddsBot bool
	// PartialGrant is true when the consent page lets the user grant only some
	// of the Scopes, as Google does past one. The link is then refused:
	// otherwise the nodes that need the others would fail at each run.
	PartialGrant bool
	// ClientID and ClientSecret come from the environment. Without them, the
	// service cannot be linked on this server.
	ClientID     string
	ClientSecret secret.Value
}

// configured reports whether the client of this server is set.
func (p OAuth2Provider) configured() bool {
	return p.ClientID != "" && p.ClientSecret.Reveal() != ""
}

// consentURL is the address of the consent page (RFC 6749, section 4.1.1),
// with the S256 challenge when the service accepts PKCE.
func (p OAuth2Provider) consentURL(state, challenge, redirectURI string) (string, error) {
	address, err := url.Parse(p.AuthorizeURL)
	if err != nil {
		return "", fmt.Errorf("authorize URL of the provider: %w", err)
	}
	query := address.Query()
	query.Set("response_type", "code")
	query.Set("client_id", p.ClientID)
	query.Set("redirect_uri", redirectURI)
	query.Set("scope", strings.Join(p.Scopes, " "))
	query.Set("state", state)
	if p.PKCE {
		query.Set("code_challenge", challenge)
		query.Set("code_challenge_method", "S256")
	}
	address.RawQuery = query.Encode()
	return address.String(), nil
}

// Tokens are what a service gives at the end of a link: the delegated tokens
// of a user (ADR 0008), or the account that the link names (ADR 0019).
type Tokens struct {
	// Access is empty when the service is linked without a user token, such
	// as the bot of Discord.
	Access string
	// Refresh is empty when the service gives none.
	Refresh string
	// ExpiresAt is zero when the access token does not expire.
	ExpiresAt time.Time
	// Account is the id, in the service, of what the link names: the Discord
	// server where the bot was added. Empty for the other services.
	Account string
}

// The ways an exchange fails, each one an answer of the internal contract.
var (
	// errCodeRejected: the service refuses the code (400 code_rejected), or
	// the refresh token, for good (token_rejected, ADR 0008).
	errCodeRejected = errors.New("the service refuses the grant")
	// errScopeMissing: the user did not grant every scope. It is answered as a
	// code refused, since linking again and granting them all sets it right.
	errScopeMissing = fmt.Errorf("%w: a scope was not granted", errCodeRejected)
	// errProviderUnavailable: no answer, or one that cannot be read (502
	// provider_unavailable).
	errProviderUnavailable = errors.New("the service did not answer the exchange")
	// errClientRejected: the service refuses the client of this server, its
	// id, its secret or its callback address (503 service_not_configured).
	errClientRejected = errors.New("the service refuses the client of this server")
	// errRequestRejected: the service finds the request of this server
	// malformed, invalid_request or unsupported_grant_type. Linking again
	// would not help.
	errRequestRejected = errors.New("the service refuses the request of this server")
	// errRateLimited: the service limits the calls of this server, 429. The
	// grant is not refused: a later try may succeed.
	errRateLimited = errors.New("the service limits the calls of this server")
)

// clientErrors are the OAuth2 error codes that blame the client of this
// server, not the code nor the refresh token: RFC 6749, and those that GitHub adds.
var clientErrors = []string{
	"invalid_client", "unauthorized_client", "incorrect_client_credentials", "redirect_uri_mismatch",
}

// requestErrors are the OAuth2 error codes that blame the request that this
// server built, not the grant it carries (RFC 6749, section 5.2).
var requestErrors = []string{"invalid_request", "unsupported_grant_type"}

// tokenAnswer is the answer of a token endpoint (RFC 6749, sections 5.1 and
// 5.2). GitHub gives its errors with a 200 status, in the same object.
type tokenAnswer struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
	// Scope lists what the user granted, separated by spaces. A service may
	// leave it out when it is what was asked for (RFC 6749, section 5.1).
	Scope string `json:"scope"`
	Error string `json:"error"`
	// Guild is the server where the bot was added, in the answer of Discord
	// to a link that adds it. It alone counts: the guild_id of the callback
	// is only a hint (ADR 0019).
	Guild struct {
		ID string `json:"id"`
	} `json:"guild"`
}

// exchange trades code for the tokens of the user (RFC 6749, section 4.1.3),
// with the client secret, and the verifier when the service accepts PKCE.
// client is the bounded client of the calls to third-party services (#47).
// Its errors wrap the ones above, and never quote a token, the code or the
// secret.
func (p OAuth2Provider) exchange(ctx context.Context, client *http.Client, code, verifier, redirectURI string, now time.Time) (Tokens, error) {
	form := url.Values{
		"grant_type":   {"authorization_code"},
		"code":         {code},
		"redirect_uri": {redirectURI},
	}
	if p.PKCE {
		form.Set("code_verifier", verifier)
	}
	answer, err := p.postToken(ctx, client, form)
	switch {
	case err != nil:
		return Tokens{}, err
	case p.AddsBot && !discord.IsID(answer.Guild.ID):
		return Tokens{}, fmt.Errorf("%w: no server where the bot was added", errProviderUnavailable)
	case p.AddsBot:
		// The server alone is kept. The token of the user, if any, is dropped
		// here and never stored: an answer without one links all the same.
		return Tokens{Account: answer.Guild.ID}, nil
	case p.PartialGrant && !answer.grants(p.Scopes):
		return Tokens{}, errScopeMissing
	}
	return answer.tokens(now)
}

// refresh trades the refresh token of a user for a new access token
// (RFC 6749, section 6), with the client secret. The answer may hold a new
// refresh token, which replaces the old one: a GitHub App gives one at each
// refresh, and the old one stops working. Google gives none, and the old one
// stays. Its errors wrap the ones above: errCodeRejected is a refresh token
// that the service refuses for good, invalid_grant or invalid_scope, which a
// new link may set right (ADR 0008).
func (p OAuth2Provider) refresh(ctx context.Context, client *http.Client, refreshToken secret.Value, now time.Time) (Tokens, error) {
	answer, err := p.postToken(ctx, client, url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {refreshToken.Reveal()},
	})
	if err != nil {
		return Tokens{}, err
	}
	return answer.tokens(now)
}

// postToken posts form to the token endpoint of the service, with the client
// of this server, and reads the answer. Its errors wrap the ones above, and
// never quote the form, which holds a code or a token, and the secret.
func (p OAuth2Provider) postToken(ctx context.Context, client *http.Client, form url.Values) (tokenAnswer, error) {
	form.Set("client_id", p.ClientID)
	form.Set("client_secret", p.ClientSecret.Reveal())
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, p.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return tokenAnswer{}, fmt.Errorf("token request: %w", err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Accept", "application/json")

	response, err := client.Do(request)
	if err != nil {
		// The error of the client names the address, never the form.
		return tokenAnswer{}, fmt.Errorf("%w: %w", errProviderUnavailable, err)
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		return tokenAnswer{}, fmt.Errorf("%w: read the answer: %w", errProviderUnavailable, err)
	}

	var answer tokenAnswer
	decodeErr := json.Unmarshal(body, &answer)
	switch {
	case response.StatusCode >= http.StatusInternalServerError:
		return tokenAnswer{}, fmt.Errorf("%w: HTTP %d", errProviderUnavailable, response.StatusCode)
	case response.StatusCode == http.StatusTooManyRequests:
		// Before the OAuth2 error of the body: a limit is not a refusal.
		return tokenAnswer{}, fmt.Errorf("%w: HTTP %d %s", errRateLimited, response.StatusCode, answer.Error)
	case decodeErr != nil:
		return tokenAnswer{}, fmt.Errorf("%w: HTTP %d, not JSON", errProviderUnavailable, response.StatusCode)
	case slices.Contains(clientErrors, answer.Error):
		return tokenAnswer{}, fmt.Errorf("%w: %s", errClientRejected, answer.Error)
	case slices.Contains(requestErrors, answer.Error):
		return tokenAnswer{}, fmt.Errorf("%w: %s", errRequestRejected, answer.Error)
	case answer.Error != "" || response.StatusCode >= http.StatusBadRequest:
		return tokenAnswer{}, fmt.Errorf("%w: HTTP %d %s", errCodeRejected, response.StatusCode, answer.Error)
	}
	return answer, nil
}

// grants reports whether the user granted every one of scopes.
func (a tokenAnswer) grants(scopes []string) bool {
	granted := strings.Fields(a.Scope)
	return len(granted) == 0 || !slices.ContainsFunc(scopes, func(scope string) bool { return !slices.Contains(granted, scope) })
}

// tokens returns the tokens of the answer, received at now.
func (a tokenAnswer) tokens(now time.Time) (Tokens, error) {
	if a.AccessToken == "" {
		return Tokens{}, fmt.Errorf("%w: no access token", errProviderUnavailable)
	}
	tokens := Tokens{Access: a.AccessToken, Refresh: a.RefreshToken}
	if a.ExpiresIn > 0 {
		tokens.ExpiresAt = now.Add(time.Duration(a.ExpiresIn) * time.Second)
	}
	return tokens, nil
}
