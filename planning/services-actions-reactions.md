# Actions et REActions des services — proposition

**Statut** : proposition à valider en équipe (29/11).
**Services retenus par l'équipe** : GitHub, Gmail, Spotify, Discord, Google Calendar.

Seuils du sujet avec M = 4 : S ≥ 5, dont au moins 3 via OAuth2, et A + R ≥ 10, comptés sur le client le
**moins** complet. Une Action ou une REAction inachevée compte 0, et un élément sans cas d'usage réel n'est
pas valorisé (`docs/subject/project/area-project.pdf`).

## 1. Ce que contient la proposition

- Un socle de **12 éléments (6 Actions + 6 REActions)**, soit une marge de 2 sur le seuil de 10.
- Chaque service a au moins une Action et une REAction, donc chacun peut servir de trigger ou de réaction
  dans le builder.
- Une réserve pour la Should « plus de 10 Actions + REActions » (Lucas, `planning/moscow-features.md`).
- Les workflows qui justifient chaque élément (§3).

Les identifiants sont indicatifs : le schéma de `about.json` (ENG-EXT) n'est pas encore décidé.
La colonne « Clés publiées » donne ce que les nœuds suivants peuvent référencer par key path
(`{{ trigger.subject }}`, `{{ node_1.url }}`).

## 2. Socle

| # | Service | Type | Proposition | Paramètres | Clés publiées | API / détection |
|---|---|---|---|---|---|---|
| 1 | GitHub | Action | Nouvelle issue (`github.issue_opened`) | dépôt | `title`, `body`, `author`, `labels`, `url`, `number` | polling `GET /repos/{o}/{r}/issues` avec ETag (une réponse 304 ne consomme pas de quota), ou webhook `issues` |
| 2 | GitHub | Action | Run GitHub Actions en échec (`github.workflow_run_failed`) : `failure`, `timed_out` ou `startup_failure` | dépôt, branche (facultatif) | `workflow`, `title`, `branch`, `commit`, `author`, `conclusion`, `url`, `repo` | polling `GET /repos/{o}/{r}/actions/runs?status=completed&created=>=…` sur les 24 h avant le curseur, conclusion filtrée par le connecteur (#84) |
| 3 | GitHub | REAction | Créer une issue (`github.create_issue`) | dépôt, titre, corps, labels | `number`, `url`, `labels` (ceux réellement posés) | `POST /repos/{o}/{r}/issues` |
| 4 | GitHub | REAction | Commenter une issue ou une PR (`github.comment_issue`) | dépôt, numéro, texte | `comment_url` | `POST /repos/{o}/{r}/issues/{n}/comments` |
| 5 | Gmail | Action | Mail reçu qui correspond à un filtre (`gmail.email_received`) | filtre en syntaxe de recherche Gmail (`from:… subject:…`) | `from`, `subject`, `snippet`, `date`, `message_id` | polling `GET /users/me/messages?q=…` sur la recherche de l'utilisateur depuis le curseur, puis lecture des en-têtes de chaque mail (#86) |
| 6 | Gmail | REAction | Envoyer un mail (`gmail.send_email`) | destinataire, objet, corps | `message_id` | `users.messages.send` |
| 7 | Google Calendar | Action | Événement qui commence dans N minutes (`calendar.event_starting`) | agenda, N | `title`, `start`, `location`, `link`, `event_id` | polling `events.list` sur l'intervalle [maintenant, maintenant + N] |
| 8 | Google Calendar | REAction | Créer un événement (`calendar.create_event`) | agenda, titre, début, durée, description | `event_id`, `link` | `events.insert` |
| 9 | Spotify | Action | Nouveau titre liké (`spotify.track_saved`) | — | `track`, `artist`, `album`, `track_url`, `track_uri` | polling `GET /me/tracks` (curseur `added_at`) |
| 10 | Spotify | REAction | Ajouter un titre à une playlist (`spotify.add_to_playlist`) | playlist, titre (URI ou lien) | `snapshot_id` | `POST /playlists/{id}/items` (chemin en vigueur depuis 2026) |
| 11 | Discord | Action | Nouveau message dans un salon (`discord.message_posted`) | salon | `content`, `author`, `message_url` | bot, via la Gateway ou par polling `GET /channels/{id}/messages?after=` |
| 12 | Discord | REAction | Envoyer un message dans un salon (`discord.send_message`) | salon, texte | `message_url` | bot commun, `POST /channels/{id}/messages` (ADR 0019) |

**Déduplication des hooks.** Chaque Action a un identifiant naturel d'occurrence, donnée d'entrée pour l'ADR
sur les hooks :

| Action | Identifiant d'occurrence |
|---|---|
| Nouvelle issue | id de l'issue |
| Run en échec | id du run |
| Mail reçu | id du message Gmail |
| Événement qui commence | id de l'événement + heure de début (une occurrence d'événement récurrent a son propre id) |
| Titre liké | id du titre + `added_at` |
| Message Discord | id du message (croissant dans le temps, sert aussi de curseur) |

## 3. Workflows qui justifient la liste

| Workflow | Nœuds | Ce que ça fait gagner |
|---|---|---|
| **MVP (14/12)** | issue ouverte (1) → condition sur `{{ trigger.labels }}` → si `bug` : message Discord dans #bugs (12) + commentaire sur l'issue (4) ; sinon : commentaire seul (4) | Le tri des bugs est visible tout de suite par l'équipe. N'utilise que GitHub et Discord : ni limite d'utilisateurs, ni expiration de jeton (§5). |
| **Démo finale (4 réactions, 4 services)** | mail reçu `subject:bug` (5) → créer une issue (3) → message Discord avec `{{ node_1.url }}` (12) → créer l'événement « Traiter le bug » (8) → répondre à `{{ trigger.from }}` avec le lien de l'issue (6) | Un bug signalé par mail est pris en charge sans ressaisie. Montre le passage de données entre nœuds. |
| CI cassée | run en échec sur `main` (2) → créer une issue (3) + message Discord (12) | Utilisable sur notre propre dépôt dès que la CI existe (M2). |
| Bug signalé sur Discord | message dans #bugs (11) → créer une issue avec `{{ trigger.content }}` (3) → répondre dans le salon avec `{{ node_1.url }}` (12) | On signale un bug sans quitter Discord. |
| Réunion imminente | événement dans 10 min (7) → message Discord avec le lien de la visio (12) | Plus besoin de rappeler la réunion à la main. |
| Playlist d'équipe | titre liké (9) → ajout à la playlist commune (10) + partage sur Discord (12) | Une AREA courte qui couvre Spotify. |

## 4. Réserve

À puiser pour la Should « plus de 10 », ou pour remplacer un élément du socle qui casse :

| Service | Type | Proposition | Point d'attention |
|---|---|---|---|
| Google Calendar | Action | Nouvel événement ou invitation reçue | `events.list` avec `syncToken` |
| GitHub | Action | Nouvelle PR | — |
| Discord | REAction | Message privé à l'utilisateur | Le bot doit partager un serveur avec lui ; l'utilisateur peut refuser les messages privés. |
| Spotify | REAction | Ajouter un titre à la file d'attente | Il faut que l'utilisateur ait Premium et un appareil actif : fragile en démo. |
| Gmail | REAction | Libeller ou archiver un mail | Scope `gmail.modify`, restreint. |

**À éviter** : Spotify « nouvel album d'un artiste suivi ». `GET /browse/new-releases` a été retiré du mode
développement, il faudrait donc une requête par artiste suivi, ce qui coûte cher en quota.

## 5. Contraintes des API (vérifiées le 29/11/2026)

- **Spotify, mode développement durci en février 2026** :
  - 5 utilisateurs autorisés au maximum par app, donc les 4 membres plus une seule place, par exemple pour
    l'évaluateur. Corrigé le 23/12 : depuis décembre 2026, ce mode s'appelle *Personal tier*, et il ouvre l'app à son
    propriétaire **et** à 5 autres comptes ;
  - le propriétaire de l'app doit avoir Premium ;
  - plusieurs chemins ont changé : `/playlists/{id}/tracks` → `/playlists/{id}/items`,
    `POST /users/{id}/playlists` → `POST /me/playlists`, `PUT /me/tracks` → `PUT /me/library`.
    Les tutoriels écrits avant 2026 ne sont donc plus fiables ;
  - `GET /search` est limité à 10 résultats.
- **Google (Gmail et Calendar)** :
  - tant que l'app est en statut « Test », le refresh token expire 7 jours après le consentement, et les hooks
    s'arrêtent alors sans prévenir. Il faut relier les comptes moins de 7 jours avant chaque jalon, ou passer
    l'app en production non validée (comportement à vérifier par POC) ;
  - lire les mails demande `gmail.readonly`, un scope restreint dont la validation par Google n'est pas
    réaliste pour nous. `gmail.send` et le scope des événements Calendar sont seulement sensibles.
- **Discord** :
  - l'Action exige un bot, avec l'intent Message Content : privilégié, mais activable sans revue tant que le bot
    est sur moins de 100 serveurs ;
  - le jeton du bot appartient à l'app, pas à l'utilisateur. On ne compte donc pas Discord dans la moitié
    OAuth2 : GitHub, Gmail, Calendar et Spotify font déjà 4, au-dessus des 3 demandés.
- **Webhooks et push** (GitHub, Pub/Sub pour Gmail, watch pour Calendar) : ils demandent une URL HTTPS
  publique, que le Docker Compose local n'a pas. Les 6 Actions du socle peuvent toutes être détectées par
  polling. Le choix revient à l'ADR sur l'exécution des hooks (ENG-ASYNC, Thiago).

## 6. Questions à trancher en équipe

1. **Gmail et Calendar** font 2 services mais un seul client OAuth Google. Une Subscription par service (deux
   consentements) ou une par fournisseur ? Lié à la question du sujet sur le cycle de vie des jetons délégués.
   **Tranché le 04/12 (ADR 0008)** : une Subscription par service, donc deux consentements, avec les seuls scopes de
   chaque service. Gmail la met en œuvre (#86).
2. **GitHub** : OAuth App ou GitHub App ? L'OAuth App impose le scope `repo`, qui donne un accès complet aux
   dépôts privés. La GitHub App a des permissions fines, mais elle s'installe dépôt par dépôt. Touche aussi
   SEC-CRYPTO (jetons stockés).
   **Tranché le 09/12 (ADR 0019)** : OAuth App limitée au scope `public_repo`, sans accès aux dépôts privés.
3. **Spotify** : qui possède l'app (il faut un compte Premium), et qui occupe les 5 places ?
   **Tranché le 23/12 (#89)** : l'app est celle de Lucas, qui a Premium. Depuis décembre 2026, le *Personal tier*
   ouvre l'app à son propriétaire et à 5 autres comptes : les 3 autres membres en prennent 3, et il en reste 2, dont
   une pour l'évaluateur (README).
4. **Discord** : le bot est partagé, alors comment un utilisateur « s'abonne »-t-il ? Par exemple en ajoutant
   le bot à son serveur.
   **Tranché le 09/12 (ADR 0019)** : il ajoute le bot commun à son serveur par OAuth2 ; la Subscription retient ce
   serveur, et chaque envoi vérifie que le salon lui appartient.

## Sources

- [Spotify – February 2026 migration guide](https://developer.spotify.com/documentation/web-api/tutorials/february-2026-migration-guide)
- [Spotify – Web API quota updates (juillet 2026)](https://developer.spotify.com/blog/2026-07-23-web-api-quota-updates)
- [Spotify – Changelog juillet 2026](https://developer.spotify.com/documentation/web-api/references/changes/july-2026)
- [Google – OAuth production readiness](https://developers.google.com/identity/protocols/oauth2/production-readiness/overview)
- [Google Cloud – statut de publication de l'écran de consentement](https://support.google.com/cloud/answer/15549945)
- [Discord – OAuth2](https://docs.discord.com/developers/topics/oauth2)
- [Discord – Privileged intents](https://docs.discord.com/developers/gateway/getting-started-with-privileged-intent-review)
