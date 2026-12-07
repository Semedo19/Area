// Package connector définit ce que le worker et le faux connecteur s'échangent : une requête d'exécution, et une
// erreur déjà classée par le connecteur (ADR 0013, « Classement des erreurs »).
package connector

import "fmt"

// Request demande l'exécution d'une REAction.
type Request struct {
	RunID          int64             `json:"run_id"`
	NodeID         string            `json:"node_id"`
	SubscriptionID int               `json:"subscription_id"`
	Params         map[string]string `json:"params"`
}

// Response est la réponse d'une REAction réussie : les clés qu'elle publie.
type Response struct {
	Output map[string]string `json:"output"`
}

// Error est la réponse d'une REAction en échec. Retryable est décidé par le connecteur, pas par le worker.
type Error struct {
	Code      string `json:"code"`
	Retryable bool   `json:"retryable"`
	Message   string `json:"message"`
}

func (e *Error) Error() string {
	return fmt.Sprintf("%s (retryable=%t) : %s", e.Code, e.Retryable, e.Message)
}

// Codes d'erreur. Les deux premiers mettent le run en attente au lieu de l'arrêter (ADR 0013, « Jeton refusé en plein run »).
const (
	CodeTokenRevoked         = "token_revoked"             // le fournisseur refuse le jeton (invalid_grant)
	CodeSubscriptionToReconn = "subscription_to_reconnect" // déjà « à reconnecter » : le fournisseur n'est pas appelé

	CodeServiceUnavailable = "service_unavailable" // 5xx
	CodeRateLimited        = "rate_limited"        // 429, ou la limite propre au service
	CodeBadRequest         = "bad_request"         // 400
	CodeForbidden          = "forbidden"           // 403
	CodeNotFound           = "not_found"           // 404
	CodeUnprocessable      = "unprocessable"       // 422

	// Erreurs vues par le worker seul, quand le connecteur ne répond pas.
	CodeTimeout     = "timeout"
	CodeUnreachable = "connector_unreachable"
	// Posé par cmd/cli sweep sur un run dont la tâche River a disparu.
	CodeWorkerLost = "worker_lost"
	// Posé par le worker quand le nœud en échec d'un run en attente a été supprimé avant la reprise.
	CodeNodeRemoved = "node_removed"
)

// NeedsReconnect dit si l'erreur met le run en attente de la reconnexion.
func (e *Error) NeedsReconnect() bool {
	return e.Code == CodeTokenRevoked || e.Code == CodeSubscriptionToReconn
}
