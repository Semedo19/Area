package connectors

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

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
	// errCodeRejected: the service refuses the code (400 code_rejected).
	errCodeRejected = errors.New("the service refuses the code")
	// errProviderUnavailable: no answer, or one that cannot be read (502
	// provider_unavailable).
	errProviderUnavailable = errors.New("the service did not answer the exchange")
	// errClientRejected: the service refuses the client of this server, its
	// id, its secret or its callback address (503 service_not_configured).
	errClientRejected = errors.New("the service refuses the client of this server")
)

// clientErrors are the OAuth2 error codes that blame the client of this
// server, not the code: RFC 6749, and those that GitHub adds.
var clientErrors = []string{
	"invalid_client", "unauthorized_client", "incorrect_client_credentials", "redirect_uri_mismatch",
}

// tokenAnswer is the answer of a token endpoint (RFC 6749, sections 5.1 and
// 5.2). GitHub gives its errors with a 200 status, in the same object.
type tokenAnswer struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
	Error        string `json:"error"`
	// Guild is the server where the bot was added, in the answer of Discord
	// to a link that adds it. It alone counts: the guild_id of the callback
	// is only a hint (ADR 0019).
	Guild struct {
		ID string `json:"id"`
	} `json:"guild"`
}

// snowflake is a Discord id: a 64-bit integer written in decimal, 17 to 20
// digits since 2015.
var snowflake = regexp.MustCompile(`^[1-9][0-9]{16,19}$`)

// exchange trades code for the tokens of the user (RFC 6749, section 4.1.3),
// with the client secret, and the verifier when the service accepts PKCE.
// client is the bounded client of the calls to third-party services (#47).
// Its errors wrap the ones above, and never quote a token, the code or the
// secret.
func (p OAuth2Provider) exchange(ctx context.Context, client *http.Client, code, verifier, redirectURI string, now time.Time) (Tokens, error) {
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {redirectURI},
		"client_id":     {p.ClientID},
		"client_secret": {p.ClientSecret.Reveal()},
	}
	if p.PKCE {
		form.Set("code_verifier", verifier)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, p.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return Tokens{}, fmt.Errorf("token request: %w", err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Accept", "application/json")

	response, err := client.Do(request)
	if err != nil {
		// The error of the client names the address, never the form.
		return Tokens{}, fmt.Errorf("%w: %w", errProviderUnavailable, err)
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		return Tokens{}, fmt.Errorf("%w: read the answer: %w", errProviderUnavailable, err)
	}

	var answer tokenAnswer
	decodeErr := json.Unmarshal(body, &answer)
	switch {
	case response.StatusCode >= http.StatusInternalServerError:
		return Tokens{}, fmt.Errorf("%w: HTTP %d", errProviderUnavailable, response.StatusCode)
	case decodeErr != nil:
		return Tokens{}, fmt.Errorf("%w: HTTP %d, not JSON", errProviderUnavailable, response.StatusCode)
	case slices.Contains(clientErrors, answer.Error):
		return Tokens{}, fmt.Errorf("%w: %s", errClientRejected, answer.Error)
	case answer.Error != "" || response.StatusCode >= http.StatusBadRequest:
		return Tokens{}, fmt.Errorf("%w: HTTP %d %s", errCodeRejected, response.StatusCode, answer.Error)
	case p.AddsBot && !snowflake.MatchString(answer.Guild.ID):
		return Tokens{}, fmt.Errorf("%w: no server where the bot was added", errProviderUnavailable)
	case p.AddsBot:
		// The server alone is kept. The token of the user, if any, is dropped
		// here and never stored: an answer without one links all the same.
		return Tokens{Account: answer.Guild.ID}, nil
	case answer.AccessToken == "":
		return Tokens{}, fmt.Errorf("%w: no access token", errProviderUnavailable)
	}
	tokens := Tokens{Access: answer.AccessToken, Refresh: answer.RefreshToken}
	if answer.ExpiresIn > 0 {
		tokens.ExpiresAt = now.Add(time.Duration(answer.ExpiresIn) * time.Second)
	}
	return tokens, nil
}
