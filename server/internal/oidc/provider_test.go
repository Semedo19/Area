package oidc_test

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"

	"area/server/internal/config"
	"area/server/internal/oidc"
	"area/server/internal/secret"
)

// The real provider against a fake one over HTTPS: discovery document, keys
// and token endpoint, with ID tokens signed as a provider does.

const (
	clientID     = "client-1"
	clientSecret = "client-secret-do-not-print"
	redirectURL  = "http://localhost:8080/api/auth/oidc/callback"
	code         = "the-code"
	nonce        = "nonce-of-the-login"
	keyID        = "key-1"
)

// verifier is a PKCE verifier of the allowed length.
var verifier = strings.Repeat("v", 43)

// fakeIdP is an OIDC provider whose answers each test may change.
type fakeIdP struct {
	*httptest.Server
	key *rsa.PrivateKey
	// signer signs the ID tokens; another key makes them invalid.
	signer *rsa.PrivateKey
	// claims are changed by a test before the token endpoint answers.
	claims func(map[string]any)
	// status of each endpoint; 0 answers normally.
	discoveryStatus, keysStatus, tokenStatus int
	// noIDToken drops the ID token from the answer of the token endpoint.
	noIDToken      bool
	discoveryCalls atomic.Int32
}

func newFakeIdP(t *testing.T) *fakeIdP {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	idp := &fakeIdP{key: key, signer: key, claims: func(map[string]any) {}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/openid-configuration", idp.discovery)
	mux.HandleFunc("GET /keys", idp.keys)
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) { idp.token(t, w, r) })
	idp.Server = httptest.NewTLSServer(mux)
	t.Cleanup(idp.Close)
	return idp
}

func (idp *fakeIdP) discovery(w http.ResponseWriter, _ *http.Request) {
	idp.discoveryCalls.Add(1)
	if idp.discoveryStatus != 0 {
		w.WriteHeader(idp.discoveryStatus)
		return
	}
	writeJSON(w, map[string]any{
		"issuer":                 idp.URL,
		"authorization_endpoint": idp.URL + "/authorize",
		"token_endpoint":         idp.URL + "/token",
		"jwks_uri":               idp.URL + "/keys",
	})
}

func (idp *fakeIdP) keys(w http.ResponseWriter, _ *http.Request) {
	if idp.keysStatus != 0 {
		w.WriteHeader(idp.keysStatus)
		return
	}
	writeJSON(w, jose.JSONWebKeySet{Keys: []jose.JSONWebKey{
		{Key: &idp.key.PublicKey, KeyID: keyID, Algorithm: string(jose.RS256), Use: "sig"},
	}})
}

func (idp *fakeIdP) token(t *testing.T, w http.ResponseWriter, r *http.Request) {
	if idp.tokenStatus != 0 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(idp.tokenStatus)
		_, _ = w.Write([]byte(`{"error":"invalid_grant","error_description":"bad code the-code"}`))
		return
	}
	if err := r.ParseForm(); err != nil {
		t.Errorf("token endpoint: %v", err)
	}
	id, password, _ := r.BasicAuth()
	if id == "" {
		id, password = r.PostForm.Get("client_id"), r.PostForm.Get("client_secret")
	}
	form := r.PostForm
	if id != clientID || password != clientSecret || form.Get("code") != code ||
		form.Get("code_verifier") != verifier || form.Get("redirect_uri") != redirectURL ||
		form.Get("grant_type") != "authorization_code" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
		return
	}
	answer := map[string]any{"access_token": "access", "token_type": "Bearer", "expires_in": 3600}
	if !idp.noIDToken {
		answer["id_token"] = idp.idToken(t)
	}
	writeJSON(w, answer)
}

// idToken signs the claims of a login of bob, as changed by idp.claims.
func (idp *fakeIdP) idToken(t *testing.T) string {
	now := time.Now()
	claims := map[string]any{
		"iss": idp.URL, "sub": "bob-sub", "aud": clientID, "email": "bob@example.com", "email_verified": true,
		"nonce": nonce, "iat": now.Unix(), "exp": now.Add(time.Hour).Unix(),
	}
	idp.claims(claims)
	signer, err := jose.NewSigner(
		jose.SigningKey{Algorithm: jose.RS256, Key: jose.JSONWebKey{Key: idp.signer, KeyID: keyID}},
		(&jose.SignerOptions{}).WithType("JWT"))
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(claims)
	signed, err := signer.Sign(payload)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := signed.CompactSerialize()
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func writeJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}

func (idp *fakeIdP) provider() *oidc.Provider {
	cfg := config.OIDC{Issuer: idp.URL, ClientID: clientID, ClientSecret: secret.New(clientSecret)}
	return oidc.NewProvider(cfg, redirectURL, idp.Client())
}

func TestProviderSendsTheUserToItsLoginPage(t *testing.T) {
	idp := newFakeIdP(t)

	address, err := idp.provider().AuthorizationURL(t.Context(), "the-state", nonce, verifier)
	if err != nil {
		t.Fatalf("AuthorizationURL: %v", err)
	}

	u, err := url.Parse(address)
	if err != nil || u.Scheme+"://"+u.Host+u.Path != idp.URL+"/authorize" {
		t.Fatalf("address = %q, want the authorization endpoint (%v)", address, err)
	}
	sum := sha256.Sum256([]byte(verifier))
	want := url.Values{
		"client_id": {clientID}, "redirect_uri": {redirectURL}, "response_type": {"code"},
		"scope": {"openid email profile"}, "state": {"the-state"}, "nonce": {nonce},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"},
	}
	for key, values := range want {
		if got := u.Query().Get(key); got != values[0] {
			t.Errorf("%s = %q, want %q", key, got, values[0])
		}
	}
	if strings.Contains(address, clientSecret) || strings.Contains(address, verifier) {
		t.Fatalf("address %q holds the client secret or the verifier", address)
	}
}

func TestProviderIdentifiesTheUser(t *testing.T) {
	idp := newFakeIdP(t)

	claims, err := idp.provider().Identify(t.Context(), code, verifier, nonce)

	if err != nil {
		t.Fatalf("Identify: %v", err)
	}
	if claims != (oidc.Claims{Subject: "bob-sub", Email: "bob@example.com"}) {
		t.Fatalf("claims = %+v", claims)
	}
}

func TestProviderRefusesALoginThatFailsACheck(t *testing.T) {
	other, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name   string
		change func(*fakeIdP)
		code   string
		nonce  string
	}{
		{"a code the provider refuses", func(*fakeIdP) {}, "another-code", nonce},
		{"a token endpoint answering 400", func(idp *fakeIdP) { idp.tokenStatus = http.StatusBadRequest }, code, nonce},
		{"no ID token", func(idp *fakeIdP) { idp.noIDToken = true }, code, nonce},
		{"a token signed by another key", func(idp *fakeIdP) { idp.signer = other }, code, nonce},
		{"another nonce", func(*fakeIdP) {}, code, "nonce-of-another-login"},
		{"another audience", func(idp *fakeIdP) { idp.claims = func(c map[string]any) { c["aud"] = "other-client" } }, code, nonce},
		{"another issuer", func(idp *fakeIdP) {
			idp.claims = func(c map[string]any) { c["iss"] = "https://other.example" }
		}, code, nonce},
		{"an expired token", func(idp *fakeIdP) {
			idp.claims = func(c map[string]any) { c["exp"] = time.Now().Add(-time.Hour).Unix() }
		}, code, nonce},
		{"no address", func(idp *fakeIdP) { idp.claims = func(c map[string]any) { delete(c, "email") } }, code, nonce},
		{"an address not verified", func(idp *fakeIdP) {
			idp.claims = func(c map[string]any) { c["email_verified"] = false }
		}, code, nonce},
		{"no email_verified", func(idp *fakeIdP) {
			idp.claims = func(c map[string]any) { delete(c, "email_verified") }
		}, code, nonce},
		{"an email_verified that is not a boolean", func(idp *fakeIdP) {
			idp.claims = func(c map[string]any) { c["email_verified"] = "true" }
		}, code, nonce},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			idp := newFakeIdP(t)
			tt.change(idp)

			_, err := idp.provider().Identify(t.Context(), tt.code, verifier, tt.nonce)

			if !errors.Is(err, oidc.ErrRejected) {
				t.Fatalf("got %v, want ErrRejected", err)
			}
			if strings.Contains(err.Error(), clientSecret) || strings.Contains(err.Error(), code) {
				t.Fatalf("error holds a secret: %v", err)
			}
		})
	}
}

func TestProviderUnavailable(t *testing.T) {
	tests := []struct {
		name   string
		change func(*fakeIdP)
	}{
		{"discovery answering 503", func(idp *fakeIdP) { idp.discoveryStatus = http.StatusServiceUnavailable }},
		{"keys answering 500", func(idp *fakeIdP) { idp.keysStatus = http.StatusInternalServerError }},
		{"token endpoint answering 502", func(idp *fakeIdP) { idp.tokenStatus = http.StatusBadGateway }},
		{"token endpoint answering 429", func(idp *fakeIdP) { idp.tokenStatus = http.StatusTooManyRequests }},
		{"provider down", func(idp *fakeIdP) { idp.Close() }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			idp := newFakeIdP(t)
			tt.change(idp)

			_, err := idp.provider().Identify(t.Context(), code, verifier, nonce)

			if !errors.Is(err, oidc.ErrUnavailable) {
				t.Fatalf("got %v, want ErrUnavailable", err)
			}
		})
	}
}

// A failed discovery is not kept: the provider is read again at the next
// login. A successful one is: logins do not read it again.
func TestProviderReadsTheDiscoveryDocumentUntilItSucceeds(t *testing.T) {
	idp := newFakeIdP(t)
	provider := idp.provider()
	idp.discoveryStatus = http.StatusServiceUnavailable
	if _, err := provider.AuthorizationURL(t.Context(), "s", nonce, verifier); !errors.Is(err, oidc.ErrUnavailable) {
		t.Fatalf("provider down: got %v, want ErrUnavailable", err)
	}

	idp.discoveryStatus = 0
	for range 2 {
		if _, err := provider.AuthorizationURL(t.Context(), "s", nonce, verifier); err != nil {
			t.Fatalf("provider back: %v", err)
		}
	}
	if got := idp.discoveryCalls.Load(); got != 2 {
		t.Fatalf("discovery read %d times, want 2: once failed, once kept", got)
	}
}

// The probe of /health reads the discovery document at each check, even once
// the logins have kept it (ADR 0026, ADR 0029).
func TestProviderProbeReadsTheDiscoveryDocumentEachTime(t *testing.T) {
	idp := newFakeIdP(t)
	provider := idp.provider()
	if _, err := provider.AuthorizationURL(t.Context(), "s", nonce, verifier); err != nil {
		t.Fatal(err)
	}

	if err := provider.Probe(t.Context()); err != nil {
		t.Fatalf("Probe: %v", err)
	}
	idp.discoveryStatus = http.StatusInternalServerError
	if err := provider.Probe(t.Context()); err == nil {
		t.Fatal("Probe of a provider answering 500: no error")
	}
	if got := idp.discoveryCalls.Load(); got != 3 {
		t.Fatalf("discovery read %d times, want 3", got)
	}
}

func TestProviderProbeRefusesAnotherIssuer(t *testing.T) {
	idp := newFakeIdP(t)
	cfg := config.OIDC{Issuer: idp.URL + "/tenant", ClientID: clientID, ClientSecret: secret.New(clientSecret)}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /tenant/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, map[string]string{"issuer": idp.URL})
	})
	idp.Config.Handler = mux

	if err := oidc.NewProvider(cfg, redirectURL, idp.Client()).Probe(t.Context()); err == nil {
		t.Fatal("Probe of a document of another issuer: no error")
	}
}
