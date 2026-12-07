// Faux connecteur : il joue à la fois le connecteur et le service extérieur qu'il appelle (un service de messages).
//
// Le service extérieur est simulé : un « effet » est une ligne dans fake_effects (un message réellement posté).
// Le scénario programme ses pannes dans fake_script ; chaque appel consomme la première :
//
//	ok, 503, 429, 403, 403rl (limite de requêtes signalée par un 403, comme GitHub), 404,
//	timeout (poste le message, puis répond trop tard), hang (ne répond jamais).
//
// Le salon « deleted » n'existe pas : 404 à chaque appel.
//
// Le connecteur classe chaque erreur, temporaire ou définitive, avant de répondre au worker (ADR 0013, « Classement des erreurs »).
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"area/spikes/node-failure/internal/connector"
	"area/spikes/node-failure/internal/db"
)

type server struct{ pool *pgxpool.Pool }

func main() {
	ctx := context.Background()
	pool, err := db.Connect(ctx)
	if err != nil {
		log.Fatalf("base : %v", err)
	}
	s := &server{pool: pool}
	http.HandleFunc("POST /execute", s.execute)
	log.Print("connecteur prêt sur :8080")
	log.Fatal(http.ListenAndServe(":8080", nil))
}

func (s *server) execute(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var req connector.Request
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "requête illisible", http.StatusBadRequest)
		return
	}

	// Jetons (ADR 0008) : une Subscription déjà « à reconnecter » n'appelle pas le fournisseur ; un refus du
	// fournisseur la fait passer « à reconnecter ».
	var state string
	var revoked bool
	if err := s.pool.QueryRow(ctx, `SELECT state, provider_revoked FROM subscriptions WHERE id = $1`,
		req.SubscriptionID).Scan(&state, &revoked); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if state == "to_reconnect" {
		writeError(w, &connector.Error{Code: connector.CodeSubscriptionToReconn, Message: "Subscription à reconnecter"})
		return
	}
	if revoked {
		_, _ = s.pool.Exec(ctx, `UPDATE subscriptions SET state = 'to_reconnect' WHERE id = $1`, req.SubscriptionID)
		writeError(w, &connector.Error{Code: connector.CodeTokenRevoked, Message: "jeton refusé par le fournisseur"})
		return
	}

	status, rateLimited, output := s.callService(ctx, req, s.nextOutcome(ctx, req.NodeID))
	if status == http.StatusOK {
		_ = json.NewEncoder(w).Encode(connector.Response{Output: output})
		return
	}
	writeError(w, classify(status, rateLimited))
}

// classify est la table par défaut de l'ADR 0013, avec une surcharge propre au service : un 403 qui signale la
// limite de requêtes est temporaire, alors qu'un 403 ordinaire est définitif (ADR 0013, « Classement des erreurs »).
func classify(status int, rateLimited bool) *connector.Error {
	msg := fmt.Sprintf("le service a répondu %d", status)
	switch {
	case status >= 500:
		return &connector.Error{Code: connector.CodeServiceUnavailable, Retryable: true, Message: msg}
	case status == http.StatusTooManyRequests, status == http.StatusForbidden && rateLimited:
		return &connector.Error{Code: connector.CodeRateLimited, Retryable: true, Message: msg}
	case status == http.StatusBadRequest:
		return &connector.Error{Code: connector.CodeBadRequest, Message: msg}
	case status == http.StatusForbidden:
		return &connector.Error{Code: connector.CodeForbidden, Message: msg}
	case status == http.StatusNotFound:
		return &connector.Error{Code: connector.CodeNotFound, Message: msg}
	default:
		return &connector.Error{Code: connector.CodeUnprocessable, Message: msg}
	}
}

// callService simule le service extérieur. Il rend le statut HTTP, l'indication de limite de requêtes, et les
// clés publiées en cas de succès.
func (s *server) callService(ctx context.Context, req connector.Request, outcome string) (int, bool, map[string]string) {
	switch outcome {
	case "503":
		return http.StatusServiceUnavailable, false, nil
	case "429":
		return http.StatusTooManyRequests, false, nil
	case "403":
		return http.StatusForbidden, false, nil
	case "403rl":
		return http.StatusForbidden, true, nil
	case "404":
		return http.StatusNotFound, false, nil
	case "hang":
		<-ctx.Done() // le worker abandonne ou meurt avant
		return http.StatusServiceUnavailable, false, nil
	}
	if req.Params["channel"] == "deleted" {
		return http.StatusNotFound, false, nil
	}
	// Le message est posté. Avec « timeout », la réponse arrive après le délai du worker : il ne sait pas que
	// l'effet a eu lieu.
	if _, err := s.pool.Exec(context.WithoutCancel(ctx),
		`INSERT INTO fake_effects (run_id, node_id, channel) VALUES ($1, $2, $3)`,
		req.RunID, req.NodeID, req.Params["channel"]); err != nil {
		return http.StatusInternalServerError, false, nil
	}
	if outcome == "timeout" {
		time.Sleep(4 * time.Second)
	}
	return http.StatusOK, false, map[string]string{"message_id": fmt.Sprintf("msg-%d-%s", req.RunID, req.NodeID)}
}

// nextOutcome consomme la première panne programmée pour ce nœud ; « ok » s'il n'y en a plus.
func (s *server) nextOutcome(ctx context.Context, nodeID string) string {
	var first *string
	err := s.pool.QueryRow(ctx, `
		UPDATE fake_script f SET outcomes = f.outcomes[2:]
		FROM (SELECT node_id, outcomes[1] AS first FROM fake_script WHERE node_id = $1 FOR UPDATE) old
		WHERE f.node_id = old.node_id
		RETURNING old.first`, nodeID).Scan(&first)
	if err != nil || first == nil {
		return "ok"
	}
	return *first
}

func writeError(w http.ResponseWriter, e *connector.Error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadGateway)
	_ = json.NewEncoder(w).Encode(e)
}
