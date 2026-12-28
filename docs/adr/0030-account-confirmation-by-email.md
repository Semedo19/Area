# 0030. Confirmation d'un compte par un lien envoyé par e-mail

- **Statut :** Accepté le 2026-12-26 (#289) ; complété par l'ADR 0032 : limite des e-mails envoyés
- **Date :** 2026-12-23
- **Décideurs :** Orion (proposition et choix, #79), à valider par Thiago (base, compose), Guillaume (client web) et
  Lucas (client mobile)
- **Pourquoi un ADR :** le sujet exige la « création et confirmation de compte ». L'API parle pour la première fois à un
  serveur d'e-mails : le choix fixe qui envoie, ce qui se perd en cas de panne, un service de plus dans le compose et
  des variables obligatoires. Il décide aussi à qui appartient une adresse tant que personne ne l'a confirmée.
- **Relations :** cet ADR **tranche** la confirmation des comptes locaux, laissée ouverte par l'ADR 0008. Il
  **complète** l'ADR 0029 : un compte créé par OIDC est confirmé dès sa création. Il applique l'ADR 0014 (droits
  dans la migration) et l'ADR 0015 (stdlib d'abord, aucun secret dans les logs), et **s'écarte** de la file River de
  l'ADR 0010 pour les e-mails. L'ADR 0028 demande cette confirmation avant la mise en ligne publique.

## Contexte

- Le contrat décrivait déjà le parcours : `POST /auth/register` envoie `<adresse du web>/confirm#token=<jeton>`,
  `POST /auth/confirm` consomme le jeton, `POST /auth/confirm/resend` en envoie un nouveau et répond toujours `204` pour
  ne rien révéler. La connexion répond `403 account_not_confirmed` après un mot de passe correct. Les deux clients
  affichent ces cas.
- Jusqu'ici, un compte se connectait dès l'inscription, avec n'importe quelle adresse.
- Le produit n'a pas de réinitialisation de mot de passe. Si une inscription bloque une adresse, son vrai
  propriétaire ne peut pas la reprendre.
- Un évaluateur lance le produit avec `.env.example`, sans fournisseur d'e-mails : il doit pouvoir confirmer un compte.
- Le sujet demande deux langues sur tout le parcours, inscription comprise. Le corps de l'inscription ne porte pas la
  langue de l'interface.

## Options envisagées

### Envoi

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **L'API, en arrière-plan** | la réponse n'attend pas le serveur SMTP, et sa durée ne révèle rien ; aucun rôle ni service nouveau | un envoi en cours quand l'API tombe est perdu |
| File River, exécutée par le worker | envoi durable, réessayé après un redémarrage | le worker reçoit les accès SMTP ; le jeton en clair passe par `river_job`, alors que la base n'en garde sinon que l'empreinte |
| L'API, pendant la requête | le plus simple ; l'échec se voit tout de suite | la durée du renvoi révèle qu'un compte attend sa confirmation ; un SMTP lent ralentit l'inscription |

### Client SMTP

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **`net/smtp` et `mime` de la stdlib** | aucune dépendance à suivre (ADR 0015, SEC-DEPS) ; suffit pour un message en texte brut | paquet gelé : corrigé, mais sans nouveauté ; en-têtes, délais et réessais écrits par nous |
| `wneessen/go-mail` | TLS, authentification, MIME et HTML déjà écrits | une dépendance pour un seul message |

### Langue du message

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **En-tête `Accept-Language`** | en-tête standard, envoyé par tout navigateur ; un message dans une seule langue | celle du navigateur, pas toujours celle choisie dans l'interface |
| Un message en français et en anglais | rien à transmettre | message deux fois plus long |
| Champ `language` dans le corps | la langue exacte de l'interface | champ obligatoire de plus, et un changement dans le client web avant toute confirmation |

### Inscription avec l'adresse d'un compte jamais confirmé

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Remplacer l'inscription (`201`)** | personne n'empêche un autre de s'inscrire avec sa propre adresse ; une faute dans le mot de passe se corrige en s'inscrivant de nouveau | la dernière inscription gagne, quel que soit son auteur |
| Garder `409` | contrat inchangé | adresse bloquée pour toujours, sans moyen de la reprendre |
| Remplacer après expiration du lien | protège la première inscription pendant 24 h | son propriétaire attend, et chaque renvoi du lien prolonge le blocage |

### Preuve demandée pour confirmer

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Le lien et le mot de passe de l'inscription** | la même personne lit l'e-mail et a choisi le mot de passe : un tiers ne prend pas l'adresse | une saisie de plus ; la page `/confirm` du web change |
| Le lien seul | un clic suffit | un tiers s'inscrit avec l'adresse d'Alice avant qu'elle confirme ; elle demande un nouveau lien, l'ouvre, et confirme le mot de passe du tiers. Il se connecte, elle non, et l'adresse est perdue pour elle |

## Décision

> Un compte local ne se connecte qu'après avoir ouvert un lien **à usage unique, valable 24 heures**, et **redonné
> le mot de passe** de l'inscription. L'API envoie ce lien **en arrière-plan**, avec `net/smtp`, dans la langue
> d'`Accept-Language`. Une inscription **remplace** un compte de même adresse jamais confirmé. En local, le compose
> lance **Mailpit**, qui montre les e-mails sans les envoyer.

### Le lien

- Jeton de 32 octets aléatoires, comme une session (ADR 0008). La base n'en garde que le SHA-256, dans
  `account_confirmation` : une ligne par compte au plus, donc un nouveau lien annule l'ancien.
- Le mot de passe est comparé à celui de la dernière inscription. Incorrect, il reçoit `401 invalid_credentials` et le
  lien reste valable. Une inscription qui remplace le compte entre-temps remplace aussi le lien : il est alors refusé.
- Confirmer supprime la ligne et date `user_account.confirmed_at`, en une seule instruction SQL. Un jeton inconnu,
  expiré, remplacé ou déjà utilisé reçoit la même réponse, `400 invalid_confirmation_token`.
- Le jeton est dans le fragment de l'adresse, que le navigateur n'envoie à aucun serveur, et la page du web confirme par
  un `POST` : un antivirus qui visite les liens d'un e-mail ne consomme pas celui-ci.
- 24 heures : assez pour un e-mail lu le lendemain, et un lien oublié dans une boîte ne vaut plus rien ensuite.

### L'envoi

- `internal/background` : 4 tâches à la fois, 100 en attente. Au-delà, la tâche est abandonnée et journalisée : une
  rafale d'inscriptions n'épuise ni la mémoire ni les connexions.
- Le renvoi du lien fait **tout** en arrière-plan, recherche du compte comprise : la réponse prend le même temps, que le
  compte existe ou non.
- Un essai dure 10 s au plus. Une erreur temporaire (réseau, code SMTP `4xx`) est réessayée après 1 s, puis 5 s ; un
  refus définitif (`5xx`) ne l'est pas.
- À l'arrêt, l'API laisse 4 s aux derniers envois, après les 8 s des requêtes en cours. `stop_grace_period` passe à
  15 s.
- Le texte d'un refus SMTP cite souvent l'adresse du destinataire : seul son code est journalisé.
- Le message ne reprend rien de ce que l'utilisateur a saisi : n'importe qui peut le faire envoyer à n'importe quelle
  adresse, et ne doit pas en choisir le contenu.

### Configuration

- `SMTP_HOST` et `SMTP_FROM` sont obligatoires : sans elles, l'API créerait des comptes que personne ne peut confirmer.
- `SMTP_TLS` vaut `starttls` par défaut, et l'API refuse d'envoyer en clair si le serveur ne le propose pas. `none` est
  réservé à Mailpit, et refusé avec un mot de passe.
- Mailpit est dans `compose.yaml`, et non dans `compose.dev.yaml` : un clone neuf doit pouvoir confirmer un compte.
  Sa page n'est publiée que sur `127.0.0.1` : qui lit ces e-mails peut confirmer les comptes.

### Comptes existants et comptes OIDC

- La migration 00021 marque confirmés les comptes déjà créés, à la date de leur création : ils se connectaient déjà.
- Un compte créé par OIDC est confirmé dès sa création (ADR 0029).

### Preuve

- `server/internal/auth/confirmation_test.go` : `TestALinkNeverConfirmsThePasswordOfSomeoneElse` rejoue l'inscription
  d'un tiers avec l'adresse d'un autre, et `TestAWrongPasswordKeepsTheLink` le mot de passe incorrect.
- `server/internal/auth/postgres_confirmation_test.go`, sur PostgreSQL : lien rejoué, expiré ou remplacé refusé, y
  compris quand une inscription le remplace pendant qu'on l'ouvre.
- `server/internal/mail/smtp_test.go`, contre un serveur SMTP lancé par le test : réessais, refus définitif sans
  l'adresse dans l'erreur, STARTTLS exigé, certificat inconnu refusé.
- `.github/workflows/fresh-clone.yml`, sur le compose : connexion refusée, lien lu dans Mailpit, mauvais mot de
  passe refusé, compte confirmé, lien rejoué refusé, jeton absent des logs.

## Conséquences

- **Positives :**
  - une adresse confirmée appartient à quelqu'un qui en lit les messages ;
  - personne ne prend l'adresse d'un autre en s'inscrivant avec : le tiers ne reçoit pas le lien, et le propriétaire
    ne peut pas confirmer le mot de passe du tiers. Le propriétaire peut toujours s'inscrire avec un mot de passe,
    mais pas se connecter avec Google (voir plus bas) ;
  - le parcours complet se rejoue sur un clone neuf, sans compte chez un fournisseur.
- **Négatives :**
  - **un e-mail peut se perdre en silence.** API arrêtée brutalement, file pleine ou serveur SMTP en panne :
    l'inscription a répondu `201` et rien n'arrive. L'échec est journalisé, et l'utilisateur doit demander un
    nouveau lien. Nous l'acceptons : ce geste existe déjà dans le client web, et la file durable coûterait un secret
    de plus au worker.
  - **la dernière inscription gagne.** Si un tiers s'inscrit avec l'adresse de quelqu'un juste après lui, le lien du
    propriétaire ne vaut plus, et son mot de passe est refusé avec un nouveau lien : il doit s'inscrire de nouveau. Un
    tiers qui recommence peut donc le gêner, dans la limite de 10 inscriptions par heure et par adresse (ADR 0032).
  - **un compte jamais confirmé bloque la connexion avec Google.** Si un tiers s'inscrit avec l'adresse de quelqu'un
    sans la confirmer, la première connexion du propriétaire avec Google reçoit `409 email_already_registered` (ADR
    0029), et le message lui parle d'un mot de passe qu'il n'a pas choisi. Il s'en sort en s'inscrivant lui-même. Ce
    que doit faire Google dans ce cas relève de #81.
  - **une étape de plus** : le mot de passe est saisi à l'inscription, à la confirmation, puis à la connexion.
  - **n'importe qui peut faire envoyer des e-mails** à une adresse non confirmée, dans la limite de 30 par heure
    (ADR 0032).
  - **une langue parfois fausse** : celle du navigateur, si le client web n'envoie pas celle de son interface.
  - **deux variables de plus à donner** : un `.env` écrit avant cet ADR ne lance plus la stack, `docker compose`
    nomme la variable absente.
- **Neutres :**
  - Mailpit démarre aussi en production, où il ne reçoit rien si `SMTP_HOST` désigne un vrai serveur. Le choix du
    fournisseur revient à #113 ;
  - une panne SMTP n'apparaît pas dans `/health` (ADR 0026) : le produit tourne, seules les inscriptions attendent ;
  - rien ne purge encore les comptes jamais confirmés : durée à fixer avec l'inventaire SEC-GDPR (#126).

## Sources

- RFC 5321 (SMTP, codes de réponse), RFC 8314 (TLS pour l'envoi), RFC 9110 § 12.5.4 (`Accept-Language`).
- Paquet `net/smtp` : <https://pkg.go.dev/net/smtp> (« frozen »).
- Mailpit : <https://mailpit.axllent.org/docs/>.
