# Spike Go

## DURÉE

- **Temps passé :** ~15 minutes
- **Timebox prévue :** 30 minutes

## OÙ J'EN ÉTAIS

Les trois points de la cible sont atteints :

- ✅ serveur en écoute sur le port 8080
- ✅ `GET /ping` répond exactement `{"status":"ok"}` (`Content-Type: application/json`, 15 octets, sans retour à la ligne final)
- ✅ port lu depuis la variable d'environnement `PORT` (8080 si elle est vide)

Vérifié avec `curl -i http://localhost:8080/ping` et `PORT=9090 go run .` puis `curl http://localhost:9090/ping`.

**Démarrage simple :**

- **Aucune dépendance :** la bibliothèque standard (`net/http`) suffit, pas de framework à installer. `go mod init` puis un seul fichier `main.go`.
- **Routage :** depuis Go 1.22, le routeur standard accepte la méthode dans le pattern (`"GET /ping"`). Un `POST /ping` renvoie donc 405 sans code supplémentaire.
- **Outillage fourni :** `gofmt` et `go vet` sont livrés avec le langage, pas de linter à configurer.

## CE QUI A PRIS LE PLUS DE TEMPS

**L'installation et l'environnement, pas le code.**

- Go n'est pas dans les dépôts Ubuntu dans sa version récente : on télécharge l'archive sur go.dev et on l'extrait dans `/usr/local/go`.
- `/usr/local/go/bin` n'est pas ajouté au `PATH` automatiquement → `go: command not found`. Correctif : `export PATH=$PATH:/usr/local/go/bin` dans `~/.zshrc`.
- **Le piège du body exact :** `json.NewEncoder(w).Encode(...)` ajoute un `\n` à la fin, donc le body n'est plus *exactement* `{"status":"ok"}`. Remplacé par l'écriture directe de la chaîne.

## POUR ALLER PLUS LOIN

- **Écrire le code « proprement » :** la réponse est une chaîne écrite à la main. Pour une vraie API, il faudrait un type dédié (`type PingResponse struct { Status string \`json:"status"\` }`) sérialisé avec `json.Marshal`, qui n'ajoute pas de `\n`.
- **Choisir entre stdlib et framework :** rester sur `net/http` ou passer à Gin / Echo / Chi pour les middlewares, la validation et le binding.
- **Pour l'AREA :** accès Postgres (`pgx` ou `database/sql`), OAuth2 (`golang.org/x/oauth2`), tests HTTP avec `net/http/httptest`, Dockerfile multi-stage (un seul binaire statique, image finale très légère).
