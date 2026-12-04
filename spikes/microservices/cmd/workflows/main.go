package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strconv"
	"time"

	"area/spikes/microservices/internal/web"
)

var client = &http.Client{Timeout: 2 * time.Second}

var errUnknown = errors.New("utilisateur inconnu")

func main() {
	db := web.OpenDB()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", web.Health(db))

	mux.HandleFunc("POST /users/{id}/workflows", func(w http.ResponseWriter, r *http.Request) {
		withUser(w, r, func(ctx context.Context, user int64) {
			if !allowed(ctx, w, db, user) {
				return
			}
			var id int64
			err := db.QueryRowContext(ctx, "INSERT INTO workflows (user_id) VALUES ($1) RETURNING id", user).Scan(&id)
			if err != nil {
				web.Error(w, 503, "base indisponible")
				return
			}
			web.JSON(w, 201, map[string]int64{"id": id})
		})
	})

	mux.HandleFunc("GET /users/{id}/workflows", func(w http.ResponseWriter, r *http.Request) {
		withUser(w, r, func(ctx context.Context, user int64) {
			var count int
			err := db.QueryRowContext(ctx, "SELECT count(*) FROM workflows WHERE user_id = $1", user).Scan(&count)
			if err != nil {
				web.Error(w, 503, "base indisponible")
				return
			}
			web.JSON(w, 200, map[string]int{"workflows": count})
		})
	})

	mux.HandleFunc("DELETE /users/{id}/workflows", func(w http.ResponseWriter, r *http.Request) {
		withUser(w, r, func(ctx context.Context, user int64) {
			if _, err := db.ExecContext(ctx, "DELETE FROM workflows WHERE user_id = $1", user); err != nil {
				web.Error(w, 503, "base indisponible")
				return
			}
			web.JSON(w, 200, map[string]string{"status": "supprimés"})
		})
	})

	mux.HandleFunc("POST /users/{id}/run", func(w http.ResponseWriter, r *http.Request) {
		withUser(w, r, func(ctx context.Context, user int64) {
			if allowed(ctx, w, db, user) {
				web.JSON(w, 200, map[string]string{"status": "lancé"})
			}
		})
	})

	web.Serve(mux)
}

func withUser(w http.ResponseWriter, r *http.Request, next func(context.Context, int64)) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		web.Error(w, 400, "identifiant invalide")
		return
	}
	ctx, cancel := web.Context(r)
	defer cancel()
	next(ctx, id)
}

func allowed(ctx context.Context, w http.ResponseWriter, db *sql.DB, user int64) bool {
	disabled, err := isDisabled(ctx, db, user)
	switch {
	case errors.Is(err, errUnknown):
		web.Error(w, 404, "utilisateur inconnu")
	case err != nil:
		web.Error(w, 503, "impossible de vérifier l'utilisateur")
	case disabled:
		web.Error(w, 403, "utilisateur désactivé")
	default:
		return true
	}
	return false
}

func isDisabled(ctx context.Context, db *sql.DB, user int64) (bool, error) {
	if base := os.Getenv("COMPTES_URL"); base != "" {
		return askComptes(ctx, base, user)
	}
	var disabled bool
	err := db.QueryRowContext(ctx, "SELECT disabled FROM users WHERE id = $1", user).Scan(&disabled)
	if errors.Is(err, sql.ErrNoRows) {
		return false, errUnknown
	}
	return disabled, err
}

func askComptes(ctx context.Context, base string, user int64) (bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/users/"+strconv.FormatInt(user, 10), nil)
	if err != nil {
		return false, err
	}
	res, err := client.Do(req)
	if err != nil {
		return false, err
	}
	defer res.Body.Close()
	if res.StatusCode == 404 {
		return false, errUnknown
	}
	if res.StatusCode != 200 {
		return false, errors.New("réponse inattendue de comptes")
	}
	var body struct {
		Disabled bool `json:"disabled"`
	}
	err = json.NewDecoder(res.Body).Decode(&body)
	return body.Disabled, err
}
