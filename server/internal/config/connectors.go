package config

import (
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"area/server/internal/secret"
)

// Environment variables of the internal API of the connectors (ADR 0022).
const (
	// Read by the connectors service: the token of each calling service.
	EnvConnectorsTokenAPI       = "CONNECTORS_TOKEN_API"
	EnvConnectorsTokenScheduler = "CONNECTORS_TOKEN_SCHEDULER"
	EnvConnectorsTokenWorker    = "CONNECTORS_TOKEN_WORKER"
	// Read by a calling service: where the internal API is, and its own token.
	EnvConnectorsURL   = "CONNECTORS_URL"
	EnvConnectorsToken = "CONNECTORS_TOKEN"
)

// minCallerTokenLength is the shortest token a calling service may have.
// `openssl rand -hex 32` gives 64 characters.
const minCallerTokenLength = 32

// CallerTokens are the tokens of the services that call the connectors
// (ADR 0022). Each one tells the connectors which service is calling.
type CallerTokens struct {
	API       secret.Value
	Scheduler secret.Value
	Worker    secret.Value
}

// EnvDiscordBotToken is read by LoadConnectors only.
const EnvDiscordBotToken = "DISCORD_BOT_TOKEN" //nolint:gosec // the name of a variable, not a credential

// EnvTokenEncryptionKey is the key of the delegated tokens at rest
// (SEC-CRYPTO, ADR 0027), read by LoadConnectors only.
const EnvTokenEncryptionKey = "TOKEN_ENCRYPTION_KEY"

// EnvTokenEncryptionKeyPrevious is the key that EnvTokenEncryptionKey
// replaces, set only while the key is rotated (ADR 0031): it opens the tokens
// already stored, and seals none. Read by LoadConnectors only.
const EnvTokenEncryptionKeyPrevious = "TOKEN_ENCRYPTION_KEY_PREVIOUS"

// tokenKeySize is the size of the key of the tokens, in bytes: AES-256.
// `openssl rand -hex 32` writes it as 64 hexadecimal characters.
const tokenKeySize = 32

// Connectors holds the settings of the connectors service: the shared ones,
// and the secrets that only this service may read (ADR 0005).
type Connectors struct {
	Config
	CallerTokens CallerTokens
	// GitHub is the OAuth App through which users link GitHub; unset, they
	// cannot.
	GitHub GitHub
	// Discord is the application through which users add the bot to their
	// server; unset, they cannot.
	Discord Discord
	// Spotify is the app through which users link Spotify; unset, they
	// cannot.
	Spotify Spotify
	// Google is the client through which users link Gmail and Google Calendar;
	// unset, they cannot.
	Google Google
	// DiscordBotToken is the token of the bot shared by every user
	// (ADR 0019). Empty, the Discord nodes fail: Discord refuses their calls.
	DiscordBotToken secret.Value
	// TokenKey holds the 32 bytes of the key that encrypts the delegated
	// tokens in the database (ADR 0027), decoded from hexadecimal.
	TokenKey secret.Value
	// PreviousTokenKey holds the key that TokenKey replaces, in the same form,
	// while the key is rotated (ADR 0031). Empty the rest of the time.
	PreviousTokenKey secret.Value
}

// LoadConnectors reads the configuration of the connectors service through
// lookup. Like Load, it reports every invalid variable at once.
// DISCORD_BOT_TOKEN is optional, so that the service starts without a
// Discord bot. TOKEN_ENCRYPTION_KEY is required: without it, no token could
// be stored nor read.
func LoadConnectors(lookup LookupFunc) (Connectors, error) {
	cfg, sharedErr := parseShared(lookup)
	tokens, tokensErr := parseCallerTokens(lookup)
	gitHub, gitHubErr := parseGitHub(lookup)
	discord, discordErr := parseDiscord(lookup)
	spotify, spotifyErr := parseSpotify(lookup)
	google, googleErr := parseGoogle(lookup)
	tokenKey, previousTokenKey, tokenKeyErr := parseTokenKeys(lookup)
	if err := errors.Join(sharedErr, tokensErr, gitHubErr, discordErr, spotifyErr, googleErr, tokenKeyErr); err != nil {
		return Connectors{}, invalid(err)
	}
	bot, _ := read(lookup, EnvDiscordBotToken)
	return Connectors{Config: cfg, CallerTokens: tokens, GitHub: gitHub, Discord: discord, Spotify: spotify, Google: google,
		DiscordBotToken: secret.New(cleanBotToken(bot)), TokenKey: tokenKey, PreviousTokenKey: previousTokenKey}, nil
}

// parseTokenKeys reads the key of the tokens, required, and the one that it
// replaces, empty outside a rotation. The two must differ: the same key twice
// means that the new one was never put in place. Its errors name the
// variables, never a value.
func parseTokenKeys(lookup LookupFunc) (current, previous secret.Value, err error) {
	value, ok := read(lookup, EnvTokenEncryptionKey)
	if !ok {
		err = fmt.Errorf("%s must be set: generate it with openssl rand -hex 32", EnvTokenEncryptionKey)
	} else {
		current, err = decodeTokenKey(EnvTokenEncryptionKey, value)
	}
	value, ok = read(lookup, EnvTokenEncryptionKeyPrevious)
	if !ok {
		return current, secret.Value{}, err
	}
	previous, previousErr := decodeTokenKey(EnvTokenEncryptionKeyPrevious, value)
	if err = errors.Join(err, previousErr); err != nil {
		return secret.Value{}, secret.Value{}, err
	}
	if current == previous {
		return secret.Value{}, secret.Value{}, fmt.Errorf("%s and %s must differ", EnvTokenEncryptionKey, EnvTokenEncryptionKeyPrevious)
	}
	return current, previous, nil
}

// decodeTokenKey decodes value, the key of the variable name: 32 bytes in
// hexadecimal.
func decodeTokenKey(name, value string) (secret.Value, error) {
	key, err := hex.DecodeString(value)
	if err != nil || len(key) != tokenKeySize {
		return secret.Value{}, fmt.Errorf("%s must be %d bytes written in hexadecimal (%d characters), such as the output of openssl rand -hex 32",
			name, tokenKeySize, 2*tokenKeySize)
	}
	return secret.New(string(key)), nil
}

// cleanBotToken removes what a token copied from the Discord portal or from
// an Authorization header often carries: spaces, a final line break, and the
// "Bot " scheme, which the bot client adds itself. Left in place, they would
// only show as a 401 from Discord.
func cleanBotToken(raw string) string {
	token := strings.TrimSpace(raw)
	if scheme, rest, ok := strings.Cut(token, " "); ok && strings.EqualFold(scheme, "Bot") {
		token = strings.TrimSpace(rest)
	}
	return token
}

// DiscordConfigured reports whether the bot token is set.
func (c Connectors) DiscordConfigured() bool { return c.DiscordBotToken.Reveal() != "" }

// parseCallerTokens reads the three tokens. Each one is required and long
// enough, and no two are equal: two callers with the same token could not be
// told apart. The errors name the variables, never a token.
func parseCallerTokens(lookup LookupFunc) (CallerTokens, error) {
	keys := []string{EnvConnectorsTokenAPI, EnvConnectorsTokenScheduler, EnvConnectorsTokenWorker}
	values := make([]string, len(keys))
	var errs []error
	for i, key := range keys {
		value, err := parseToken(lookup, key)
		values[i] = value
		errs = append(errs, err)
	}
	for i := range keys {
		for j := i + 1; j < len(keys); j++ {
			if values[i] != "" && values[i] == values[j] {
				errs = append(errs, fmt.Errorf("%s and %s must differ", keys[i], keys[j]))
			}
		}
	}
	tokens := CallerTokens{API: secret.New(values[0]), Scheduler: secret.New(values[1]), Worker: secret.New(values[2])}
	return tokens, errors.Join(errs...)
}

// parseToken reads a required token of at least minCallerTokenLength
// characters. On error, it returns an empty token.
func parseToken(lookup LookupFunc, key string) (string, error) {
	value, ok := read(lookup, key)
	if !ok {
		return "", fmt.Errorf("%s must be set", key)
	}
	if len(value) < minCallerTokenLength {
		return "", fmt.Errorf("%s must be at least %d characters long", key, minCallerTokenLength)
	}
	return value, nil
}
