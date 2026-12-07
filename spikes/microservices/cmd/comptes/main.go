package main

import (
	"database/sql"
	"errors"
	"net/http"
	"os"
	"strconv"
	"time"

	"area/spikes/microservices/internal/web"
)

var client = &http.Client{Timeout: 2 * time.Second}

func main() {
	db := web.OpenDB()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", web.Health(db))

	mux.HandleFunc("POST /users", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := web.Context(r)
		defer cancel()
		var id int64
		err := db.QueryRowContext(ctx, "INSERT INTO users DEFAULT VALUES RETURNING id").Scan(&id)
		if err != nil {
			web.Error(w, 503, "base indisponible")
			return
		}
		web.JSON(w, 201, map[string]int64{"id": id})
	})

	mux.HandleFunc("GET /users/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			web.Error(w, 400, "identifiant invalide")
			return
		}
		ctx, cancel := web.Context(r)
		defer cancel()
		var disabled bool
		err = db.QueryRowContext(ctx, "SELECT disabled FROM users WHERE id = $1", id).Scan(&disabled)
		if errors.Is(err, sql.ErrNoRows) {
			web.Error(w, 404, "utilisateur inconnu")
			return
		}
		if err != nil {
			web.Error(w, 503, "base indisponible")
			return
		}
		web.JSON(w, 200, map[string]any{"id": id, "disabled": disabled})
	})

	mux.HandleFunc("POST /users/{id}/disable", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			web.Error(w, 400, "identifiant invalide")
			return
		}
		ctx, cancel := web.Context(r)
		defer cancel()
		if _, err := db.ExecContext(ctx, "UPDATE users SET disabled = true WHERE id = $1", id); err != nil {
			web.Error(w, 503, "base indisponible")
			return
		}
		web.JSON(w, 200, map[string]string{"status": "désactivé"})
	})

	mux.HandleFunc("DELETE /users/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			web.Error(w, 400, "identifiant invalide")
			return
		}
		if base := os.Getenv("WORKFLOWS_URL"); base != "" {
			if !deleteWorkflows(r, base, id) {
				web.Error(w, 502, "service workflows indisponible, rien n'a été supprimé dans comptes")
				return
			}
		}
		ctx, cancel := web.Context(r)
		defer cancel()
		if _, err := db.ExecContext(ctx, "DELETE FROM users WHERE id = $1", id); err != nil {
			web.Error(w, 503, "base indisponible")
			return
		}
		web.JSON(w, 200, map[string]string{"status": "supprimé"})
	})

	web.Serve(mux)
}

func deleteWorkflows(r *http.Request, base string, id int64) bool {
	url := base + "/users/" + strconv.FormatInt(id, 10) + "/workflows"
	req, err := http.NewRequestWithContext(r.Context(), http.MethodDelete, url, nil)
	if err != nil {
		return false
	}
	res, err := client.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	return res.StatusCode == 200
}
