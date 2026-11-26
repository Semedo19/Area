# Distance parcourue — comparaison des spikes

Quatre technologies, une timebox identique de **30 minutes** chacune :
C# / ASP.NET Core, Go (`net/http`), Ruby (socket brut), Rust (axum).

## Ce que « distance parcourue » veut dire ici

Les quatre spikes annoncent la cible atteinte (3/3). Compter les critères cochés
donnerait donc la même note à tout le monde et ne nous apprendrait rien.

Pour l'AREA, la vraie question est : **à quelle distance d'un backend utilisable
se trouve ce qui a été produit en 30 minutes, et combien de ces minutes ont servi à
avancer plutôt qu'à se battre contre l'outil ?** On mesure donc trois choses :

1. **Cible** : les trois critères du sujet. C'est une condition d'entrée, pas un score.
2. **Vitesse** : le temps pour atteindre la cible, rapporté à la timebox, et ce qui a
   le plus freiné (installation, configuration ou code).
3. **Acquis pour l'AREA** : ce que la techno apportait *déjà* à la fin de la timebox.
   Ce sont cinq points dont l'AREA aura besoin (API REST, webhooks et polling
   concurrents, déploiement Docker) :
   - routage avec de vrais statuts (404 / 405)
   - plusieurs requêtes traitées en parallèle
   - JSON produit par sérialisation, pas écrit à la main
   - écoute sur toutes les interfaces (joignable depuis Docker)
   - erreur claire si `PORT` est absent ou invalide

### Règles

- **Source unique : les `SPIKE.md`.** La comparaison se fait sur ce que chaque membre a
  écrit dans son compte rendu, sans relire le code des autres.
- **Non documenté = 0.** Un point que le `SPIKE.md` ne mentionne pas ne rapporte rien,
  comme le dit le sujet : une décision qu'on ne peut pas montrer est une décision qu'on
  n'a pas prise.
- **Seul l'état à la fin du timer compte.** Les corrections faites après (section
  « Modifications après la timebox » du spike Rust) sont exclues.

## 1. Cible

| Critère | C# | Go | Ruby | Rust |
| ------- | -- | -- | ---- | ---- |
| Port 8080 | ✅ | ✅ | ✅ | ✅ |
| `GET /ping` → `{"status":"ok"}` | ✅ | ✅ | ✅ | ✅ |
| Port lu depuis l'environnement | ✅ `ASPNETCORE_HTTP_PORTS` | ✅ `PORT` | ✅ `PORT` | ✅ `PORT` |

Les quatre atteignent la cible. C# est le seul à lire une variable propre à son
framework plutôt que `PORT`.

## 2. Vitesse

| | C# | Go | Ruby | Rust |
| - | -- | -- | ---- | ---- |
| Temps jusqu'à la cible | ~10 min | ~15 min | ~20 min | ≤ 30 min (moment exact non noté) |
| % de la timebox | ~33 % | ~50 % | ~67 % | ≤ 100 % |
| Principal frein | priorité des sources de config du port (`ASPNETCORE_URLS` > `HTTP_PORTS`) | installation manuelle + `PATH` | écrire le protocole HTTP à la main (`\r\n`, `Content-Length`, statuts) | installation d'axum (~15 min sur 30) |
| Type de frein | configuration | environnement | code | environnement |
| Installation | `apt`, 1 commande | archive go.dev + `PATH` | `apt`, 1 commande | rustup + crates |

## 3. Acquis pour l'AREA en fin de timebox

| | C# | Go | Ruby | Rust |
| - | -- | -- | ---- | ---- |
| Routage 404 / 405 automatique | ✅ ASP.NET Core | ✅ routeur Go 1.22 | ⚠️ 404 codé à la main, pas de 405 | ✅ axum |
| Requêtes en parallèle | ✅ Kestrel | ✅ une goroutine par requête | ❌ « une par une » | ✅ tokio |
| JSON sérialisé | ✅ objet `new { status = "ok" }` | ❌ chaîne en dur | ❌ chaîne en dur | ✅ serde_json |
| Écoute sur toutes les interfaces | ✅ `ASPNETCORE_HTTP_PORTS` | ✅ `:PORT` | — non documenté | ❌ `127.0.0.1` |
| Erreur claire si `PORT` absent / invalide | — non documenté | ⚠️ défaut 8080 ; port invalide → `log.Fatal` | ✅ `ENV.fetch('PORT')` lève une erreur qui nomme `PORT` | ❌ `PORT` invalide → retombe sur 8080 sans prévenir ; `.unwrap()` |
| Dépendances externes | framework inclus au SDK | aucune (stdlib) | aucune (stdlib) | axum, tokio, serde_json |
| **Score (sur 5)** | **4** | **3,5** | **1,5** | **3** |

✅ = 1, ⚠️ = 0,5, ❌ = 0, — non documenté = 0.

D'où viennent les cases :
- **C#** : ASP.NET Core minimal API (`dotnet new web`) et l'objet anonyme renvoyé, cités
  dans son `SPIKE.md`. Le routage, Kestrel et l'écoute sur toutes les interfaces sont le
  comportement par défaut du framework.
- **Ruby** : socket brut, 404 ajouté au `Router`, requêtes traitées une par une, JSON écrit
  à la main et `ENV.fetch('PORT')` sont tous écrits dans son `SPIKE.md`.
- **Rust** : `serde_json` figure dans les versions utilisées. Les deux ❌ viennent de sa
  section « Modifications après la timebox » : `127.0.0.1` et `.unwrap()` n'ont été
  corrigés qu'après le timer.

## Lecture

- **C#** va le plus loin : le plus rapide (~10 min) et le mieux équipé (4/5), grâce à un
  framework complet installé avec le SDK. Son coût : une configuration du port en
  plusieurs couches, peu intuitive.
- **Go** arrive juste derrière (3,5/5) sans aucune dépendance. Son frein était
  l'installation, pas le code.
- **Rust** a les mêmes atouts qu'un framework complet (axum + tokio), mais a perdu la
  moitié de sa timebox à installer axum et finit avec un serveur pas encore joignable
  depuis Docker.
- **Ruby** atteint la cible, mais c'est le plus court chemin parcouru vers l'AREA. Sans
  framework, tout le protocole HTTP est écrit à la main et le serveur ne traite qu'une
  requête à la fois. Ce n'est pas Ruby qui est en cause mais le choix du socket brut :
  un spike avec Sinatra ou Rack serait plus comparable aux trois autres.
- Dans trois spikes sur quatre, le frein principal n'était **pas le code**, mais
  l'installation ou la configuration. C'est un coût qu'on paiera à nouveau à chaque
  nouveau membre et dans la CI.
- **Même point de départ pour tous** : chaque membre était débutant sur sa techno, c'est
  ce qui a guidé le choix des technologies, comme le demande le sujet. Les écarts mesurés
  viennent donc de la techno et de sa prise en main, pas d'une différence d'expérience.
  Reste un biais : chaque techno a été testée par une personne différente.
