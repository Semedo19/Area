package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"
)

// fakeProvider imite un fournisseur OAuth2 strict : jeton d'accès court, refresh token à usage unique (chaque
// renouvellement invalide le précédent, comme une GitHub App) et révocation à la demande.
type fakeProvider struct {
	mu        sync.Mutex
	accessTTL time.Duration
	access    map[string]time.Time // jeton d'accès → expiration
	refresh   string               // seul refresh token encore valide
	revoked   bool
	stats     providerStats
}

type providerStats struct {
	TokenCalls int // appels à /token, accordés ou non
	Refreshes  int // renouvellements accordés
	Reuses     int // refresh token déjà utilisé, présenté une seconde fois
	APICalls   int
}

func (s providerStats) minus(o providerStats) providerStats {
	return providerStats{s.TokenCalls - o.TokenCalls, s.Refreshes - o.Refreshes, s.Reuses - o.Reuses, s.APICalls - o.APICalls}
}

type tokenSet struct {
	Access    string
	Refresh   string
	ExpiresAt time.Time
}

// newFakeProvider renvoie le fournisseur et les jetons obtenus au consentement initial.
func newFakeProvider(ttl time.Duration) (*fakeProvider, tokenSet) {
	p := &fakeProvider{accessTTL: ttl, access: map[string]time.Time{}}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p, p.issueLocked()
}

func (p *fakeProvider) issueLocked() tokenSet {
	t := tokenSet{Access: randomToken(), Refresh: randomToken(), ExpiresAt: time.Now().Add(p.accessTTL)}
	p.access[t.Access] = t.ExpiresAt
	p.refresh = t.Refresh
	return t
}

func (p *fakeProvider) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", p.token)
	mux.HandleFunc("GET /api", p.api)
	return mux
}

func (p *fakeProvider) token(w http.ResponseWriter, r *http.Request) {
	presented := r.FormValue("refresh_token")
	p.mu.Lock()
	defer p.mu.Unlock()
	p.stats.TokenCalls++
	if p.revoked || presented != p.refresh {
		if !p.revoked {
			p.stats.Reuses++
		}
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_grant"})
		return
	}
	p.stats.Refreshes++
	t := p.issueLocked()
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token":  t.Access,
		"refresh_token": t.Refresh,
		"token_type":    "Bearer",
		"expires_in":    int(p.accessTTL / time.Second),
	})
}

func (p *fakeProvider) api(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	p.mu.Lock()
	defer p.mu.Unlock()
	p.stats.APICalls++
	expires, known := p.access[token]
	if p.revoked || !known || time.Now().After(expires) {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	w.WriteHeader(http.StatusOK)
}

// revoke imite l'utilisateur qui retire l'accès depuis les réglages du service.
func (p *fakeProvider) revoke() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.revoked = true
}

func (p *fakeProvider) snapshot() providerStats {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.stats
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func randomToken() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
