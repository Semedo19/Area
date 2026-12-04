// PoC du renouvellement des jetons délégués (ADR 0008) : plusieurs exemplaires du service connecteurs utilisent
// la même Subscription, auprès d'un fournisseur dont le refresh token est à usage unique.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
)

// Durées ramenées à l'échelle du PoC : un jeton d'accès de 3 s au lieu d'une heure, un renouvellement 1 s avant
// l'expiration au lieu d'une minute.
const (
	accessTTL     = 3 * time.Second
	refreshMargin = 1 * time.Second
	replicas      = 8
	callEvery     = 20 * time.Millisecond
	runFor        = 20 * time.Second
	revokeAfter   = 5 * time.Second
	revokeRunFor  = 8 * time.Second
	httpTimeout   = 5 * time.Second
)

type scenario struct {
	name        string
	mode        lockMode
	duration    time.Duration
	revokeAfter time.Duration // 0 : pas de révocation
}

type result struct {
	scenario
	ok, failed     int64
	stats          providerStats
	status         string
	detectedAfter  time.Duration // 0 : la Subscription est restée active
	afterDetection providerStats // appels au fournisseur après la détection
}

func main() {
	ctx := context.Background()
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		log.Fatal("DATABASE_URL manquant")
	}
	scenarios := []scenario{
		{"verrou", withLock, runFor, 0},
		{"sans verrou (contrôle)", withoutLock, runFor, 0},
		{"verrou, puis révocation", withLock, revokeRunFor, revokeAfter},
	}
	var results []result
	for _, s := range scenarios {
		r, err := run(ctx, dbURL, s)
		if err != nil {
			log.Fatalf("scénario %q : %v", s.name, err)
		}
		report(r)
		results = append(results, r)
	}
	if problems := check(results); len(problems) > 0 {
		for _, p := range problems {
			fmt.Println("ÉCART :", p)
		}
		os.Exit(1)
	}
	fmt.Println("Tous les scénarios se comportent comme annoncé.")
}

func run(ctx context.Context, dbURL string, s scenario) (result, error) {
	provider, initial := newFakeProvider(accessTTL)
	srv := httptest.NewServer(provider.handler())
	defer srv.Close()
	if err := resetSubscription(ctx, dbURL, initial); err != nil {
		return result{}, fmt.Errorf("préparation de la base : %w", err)
	}
	start := time.Now()
	var once sync.Once
	var detectedAfter time.Duration
	var atDetection providerStats
	onDetect := func() {
		once.Do(func() { detectedAfter, atDetection = time.Since(start), provider.snapshot() })
	}
	if s.revokeAfter > 0 {
		time.AfterFunc(s.revokeAfter, provider.revoke)
	}
	runCtx, cancel := context.WithTimeout(ctx, s.duration)
	defer cancel()
	var ok, failed atomic.Int64
	var wg sync.WaitGroup
	for range replicas {
		conn, err := pgx.Connect(ctx, dbURL)
		if err != nil {
			return result{}, fmt.Errorf("connexion d'un exemplaire : %w", err)
		}
		c := &connector{conn, &http.Client{Timeout: httpTimeout}, srv.URL, s.mode, onDetect}
		wg.Go(func() {
			defer conn.Close(ctx)
			c.loop(runCtx, &ok, &failed)
		})
	}
	wg.Wait()
	r := result{scenario: s, ok: ok.Load(), failed: failed.Load(), stats: provider.snapshot()}
	if detectedAfter > 0 {
		r.detectedAfter, r.afterDetection = detectedAfter, r.stats.minus(atDetection)
	}
	status, err := readStatus(ctx, dbURL)
	r.status = status
	return r, err
}

// loop appelle le service tiers à intervalle régulier. Une Subscription « à reconnecter » arrête les appels,
// comme le planificateur qui ignore ses workflows.
func (c *connector) loop(ctx context.Context, ok, failed *atomic.Int64) {
	for ctx.Err() == nil {
		err := c.callService(ctx)
		switch {
		case err == nil:
			ok.Add(1)
		case errors.Is(err, errNeedsReconnect):
			return
		case ctx.Err() != nil:
			return
		default:
			failed.Add(1)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(callEvery):
		}
	}
}

func resetSubscription(ctx context.Context, dbURL string, t tokenSet) error {
	conn, err := pgx.Connect(ctx, dbURL)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	_, err = conn.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS subscription (
		  id            INT PRIMARY KEY,
		  access_token  TEXT NOT NULL,
		  refresh_token TEXT NOT NULL,
		  expires_at    TIMESTAMPTZ NOT NULL,
		  status        TEXT NOT NULL CHECK (status IN ('active', 'needs_reconnect'))
		);
		TRUNCATE subscription;`)
	if err != nil {
		return err
	}
	_, err = conn.Exec(ctx, "INSERT INTO subscription VALUES (1, $1, $2, $3, 'active')", t.Access, t.Refresh, t.ExpiresAt)
	return err
}

func readStatus(ctx context.Context, dbURL string) (string, error) {
	conn, err := pgx.Connect(ctx, dbURL)
	if err != nil {
		return "", fmt.Errorf("lecture de l'état final : %w", err)
	}
	defer conn.Close(ctx)
	var status string
	err = conn.QueryRow(ctx, "SELECT status FROM subscription WHERE id = 1").Scan(&status)
	return status, err
}

func report(r result) {
	fmt.Printf("== %s : %d exemplaires, %s, jeton d'accès de %s, renouvelé %s avant l'expiration\n",
		r.name, replicas, r.duration, accessTTL, refreshMargin)
	fmt.Printf("   appels au service réussis         %d\n", r.ok)
	fmt.Printf("   appels en échec                   %d\n", r.failed)
	fmt.Printf("   renouvellements accordés          %d\n", r.stats.Refreshes)
	fmt.Printf("   refresh token présenté deux fois  %d\n", r.stats.Reuses)
	fmt.Printf("   état final de la Subscription     %s\n", r.status)
	if r.detectedAfter > 0 {
		fmt.Printf("   passée « à reconnecter » après    %s\n", r.detectedAfter.Round(time.Millisecond))
		fmt.Printf("   appels au fournisseur ensuite     %d à /token, %d à l'API\n",
			r.afterDetection.TokenCalls, r.afterDetection.APICalls)
	}
}

// check compare chaque scénario à ce que l'ADR annonce.
func check(results []result) []string {
	var problems []string
	for _, r := range results {
		switch {
		case r.revokeAfter > 0:
			delay := r.detectedAfter - r.revokeAfter
			if r.status != "needs_reconnect" || delay < 0 || delay > time.Second {
				problems = append(problems, r.name+" : révocation non détectée dans la seconde")
			}
			if r.afterDetection.TokenCalls > 0 || r.afterDetection.APICalls > replicas || r.failed > 0 {
				problems = append(problems, r.name+" : des appels ont continué après la détection")
			}
		case r.mode == withLock:
			if r.failed > 0 || r.stats.Reuses > 0 || r.status != "active" {
				problems = append(problems, r.name+" : échec, réutilisation ou Subscription perdue")
			}
		default:
			if r.status != "needs_reconnect" {
				problems = append(problems, r.name+" : la course n'a pas été reproduite")
			}
		}
	}
	return problems
}
