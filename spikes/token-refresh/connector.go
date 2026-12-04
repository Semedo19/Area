package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var (
	errNeedsReconnect = errors.New("subscription à reconnecter")
	errInvalidGrant   = errors.New("invalid_grant")
	errRunFailed      = errors.New("appel refusé malgré un renouvellement")
)

type lockMode int

const (
	withLock lockMode = iota
	withoutLock
)

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// connector joue un exemplaire du service connecteurs : il appelle le service tiers pour une Subscription, et
// renouvelle le jeton d'accès quand il le faut.
type connector struct {
	conn     *pgx.Conn
	client   *http.Client
	baseURL  string
	mode     lockMode
	detected func() // appelé quand la Subscription passe « à reconnecter »
}

// callService fait un appel au service tiers. Après un 401, il renouvelle une fois et réessaie une fois.
func (c *connector) callService(ctx context.Context) error {
	token, err := c.validToken(ctx, "")
	if err != nil {
		return err
	}
	if c.get(ctx, token) == http.StatusOK {
		return nil
	}
	token, err = c.validToken(ctx, token)
	if err != nil {
		return err
	}
	if c.get(ctx, token) == http.StatusOK {
		return nil
	}
	return errRunFailed
}

// validToken renvoie un jeton d'accès utilisable. Avec withLock, la ligne de la Subscription reste verrouillée
// pendant tout le renouvellement : un second exemplaire attend, puis relit le jeton neuf au lieu de renouveler.
func (c *connector) validToken(ctx context.Context, rejected string) (string, error) {
	if c.mode == withoutLock {
		return c.renewIfNeeded(ctx, c.conn, "", rejected)
	}
	tx, err := c.conn.Begin(ctx)
	if err != nil {
		return "", fmt.Errorf("début de transaction : %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	token, err := c.renewIfNeeded(ctx, tx, " FOR UPDATE", rejected)
	if err != nil && !errors.Is(err, errNeedsReconnect) {
		return "", err
	}
	if commitErr := tx.Commit(ctx); commitErr != nil {
		return "", fmt.Errorf("fin de transaction : %w", commitErr)
	}
	return token, err
}

// renewIfNeeded renouvelle si le jeton expire dans moins de refreshMargin, ou si rejected (le jeton qu'une API
// vient de refuser) est encore celui en base. Un invalid_grant fait passer la Subscription « à reconnecter ».
func (c *connector) renewIfNeeded(ctx context.Context, q querier, lock, rejected string) (string, error) {
	var cur tokenSet
	var status string
	err := q.QueryRow(ctx, "SELECT access_token, refresh_token, expires_at, status FROM subscription WHERE id = 1"+lock).
		Scan(&cur.Access, &cur.Refresh, &cur.ExpiresAt, &status)
	if err != nil {
		return "", fmt.Errorf("lecture de la Subscription : %w", err)
	}
	if status != "active" {
		return "", errNeedsReconnect
	}
	if time.Until(cur.ExpiresAt) >= refreshMargin && cur.Access != rejected {
		return cur.Access, nil
	}
	next, err := c.refresh(ctx, cur.Refresh)
	if errors.Is(err, errInvalidGrant) {
		if _, err := q.Exec(ctx, "UPDATE subscription SET status = 'needs_reconnect' WHERE id = 1"); err != nil {
			return "", fmt.Errorf("passage « à reconnecter » : %w", err)
		}
		c.detected()
		return "", errNeedsReconnect
	}
	if err != nil {
		return "", fmt.Errorf("renouvellement : %w", err)
	}
	_, err = q.Exec(ctx, "UPDATE subscription SET access_token = $1, refresh_token = $2, expires_at = $3 WHERE id = 1",
		next.Access, next.Refresh, next.ExpiresAt)
	if err != nil {
		return "", fmt.Errorf("enregistrement des jetons renouvelés : %w", err)
	}
	return next.Access, nil
}

func (c *connector) refresh(ctx context.Context, refreshToken string) (tokenSet, error) {
	form := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refreshToken}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/token", strings.NewReader(form.Encode()))
	if err != nil {
		return tokenSet{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.client.Do(req)
	if err != nil {
		return tokenSet{}, fmt.Errorf("appel à /token : %w", err)
	}
	defer resp.Body.Close()
	var body struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int    `json:"expires_in"`
		Error        string `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return tokenSet{}, fmt.Errorf("réponse de /token illisible : %w", err)
	}
	if body.Error == "invalid_grant" {
		return tokenSet{}, errInvalidGrant
	}
	if resp.StatusCode != http.StatusOK {
		return tokenSet{}, fmt.Errorf("renouvellement refusé : HTTP %d", resp.StatusCode)
	}
	expires := time.Now().Add(time.Duration(body.ExpiresIn) * time.Second)
	return tokenSet{Access: body.AccessToken, Refresh: body.RefreshToken, ExpiresAt: expires}, nil
}

// get renvoie le code HTTP de l'appel au service tiers, ou 0 si l'appel n'a pas abouti.
func (c *connector) get(ctx context.Context, token string) int {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/api", nil)
	if err != nil {
		return 0
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := c.client.Do(req)
	if err != nil {
		return 0
	}
	resp.Body.Close()
	return resp.StatusCode
}
