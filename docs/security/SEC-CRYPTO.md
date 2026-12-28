# SEC-CRYPTO : chiffrement au repos

Note de preuve de la feature SEC-CRYPTO, au format de `docs/subject/project/area-security_evidence.pdf`. Elle se
complète tâche par tâche : #74 montre ce que la base exposait avant le chiffrement, #75 chiffre les jetons, #107 outille
la rotation de clé et contrôle les logs d'un run, #108 termine la note.

État au 28/12/2026 : sections 1 à 4 écrites sur l'état avant chiffrement (#74), sections 5 et 6 sur le chiffrement
(#75), rotation (§5.2, §6.6) et contrôle des logs (§6.7) écrits par #107 ; limites (§7) à venir avec #108.

## 1. Feature

- **Identifiant :** SEC-CRYPTO (Must, porteur Orion).
- **Affirmation démontrée :** une copie de la base ne donne aucun jeton délégué utilisable. Les jetons des services
  tiers y sont chiffrés par un chiffrement authentifié, avec une clé qui n'est ni dans le code, ni dans le dépôt, ni
  dans la base, et un jeton altéré est refusé.

Critères d'acceptation du sujet (`area-additional_features.pdf`) et où les observer :

| Critère | Où | État |
| ------- | -- | ---- |
| Ce qu'un dump exposait avant le chiffrement, données sensibles identifiées | §3, §4 | fait (#74) |
| Jetons tiers chiffrés au repos par un chiffrement authentifié ; l'évaluateur lit du chiffré en base | §5, §6.1 à §6.2 | fait (#75) |
| Clé hors du code, du dépôt et de la base ; sa mise en place documentée | §5.1, §6.5 | fait (#75) |
| Aucun jeton, en clair ou chiffré, dans les logs d'un run complet | §6.7 | fait (#107) |
| Rotation de clé documentée, avec le sort des données chiffrées par l'ancienne clé | §5.2, §6.6 | fait (#107) |
| Un jeton dont l'évaluateur modifie un octet est détecté et refusé | §5, §6.3 | fait (#75) |

## 2. Scénario d'attaque

- **Attaquant et point de départ :** il a obtenu une copie de la base, et rien d'autre : une sauvegarde volée
  (SYS-BACKUP), un `pg_dump` oublié sur un poste, le volume `pgdata` copié, ou un accès en lecture à PostgreSQL. Il n'a
  ni les variables d'environnement des services, ni accès à leurs conteneurs.
- **Cible :** les jetons délégués des services tiers, `subscription.access_token` et `subscription.refresh_token`
  (§4.2). Ce sont les seules données de la base qui ouvrent un accès sans autre secret.
- **Action :** lire le dump, décoder les colonnes `bytea` des jetons, puis appeler l'API du service avec le jeton.
- **Impact sans protection :** l'attaquant agit sur GitHub au nom de chaque utilisateur relié, avec le scope
  `public_repo` : écriture sur le code, les issues et les commentaires de ses dépôts publics (ADR 0019). Le jeton de
  notre OAuth App GitHub n'expire pas (limites : ADR 0019) : l'accès dure jusqu'à ce que l'utilisateur retire
  l'application, ou que GitHub le révoque après un an sans usage. Les services de M3 (Gmail, Google Calendar, Spotify)
  ajouteront des jetons de renouvellement, qui donnent de nouveaux jetons d'accès sans limite de durée.

## 3. Reproduction

### 3.1 État avant chiffrement

Tout commit antérieur au merge de #75. La preuve du §4 a été relevée sur `7ecc33f` (`main` et `dev` du 14/12/2026).

1. Partir de ce commit, dans un dossier à part pour garder une base séparée :

   ```bash
   git worktree add ../area-avant 7ecc33f && cd ../area-avant
   ```

2. `cp .env.example .env`, puis y renseigner `GITHUB_CLIENT_ID` et `GITHUB_CLIENT_SECRET` d'une OAuth App GitHub
   (README, « Configuration »). Lancer ce qui sert à relier un service :

   ```bash
   docker compose up -d --wait db migrate api connectors web
   ```

3. Sur http://localhost:4200, créer un compte avec une adresse factice, puis relier GitHub depuis l'écran des services
   et accepter sur github.com.

### 3.2 Attaque

Depuis le dossier du compose, en se plaçant comme l'attaquant qui a obtenu la base :

```bash
dump="$(mktemp -d)/area.sql"
docker compose exec -T db sh -c 'pg_dump -U "$POSTGRES_USER" -d "$POSTGRES_DB"' > "$dump"
grep -A3 '^COPY public.subscription ' "$dump"
```

Une colonne `bytea` s'écrit en hexadécimal dans le dump. Un jeton GitHub commence par `gho_`, `67686f5f` en
hexadécimal : il suffit de chercher ce préfixe, sans connaître le schéma, puis de rejouer le jeton auprès de GitHub.
L'`echo` n'affiche que le début et la longueur du jeton, pour qu'une démonstration filmée ne le montre pas.

```bash
grep -o '67686f5f[0-9a-f]*' "$dump" | wc -l
token=$(grep -o '67686f5f[0-9a-f]*' "$dump" | head -n 1 | xxd -r -p)
echo "${token:0:4}… ${#token} caractères"
curl -sS -D - -o /dev/null -H "Authorization: Bearer $token" https://api.github.com/user \
  | grep -i -E '^HTTP|^x-oauth-scopes'
```

À l'inverse, les secrets de l'environnement ne sont pas dans la base. Ces commandes comptent les lignes du dump qui
contiennent l'un d'eux, et doivent afficher `0`. Elles écartent les valeurs vides, comme `DISCORD_BOT_TOKEN=` sans
Discord configuré : pour `grep -F`, un motif vide correspond à toutes les lignes.

```bash
secrets='POSTGRES_PASSWORD|DB_[A-Z]+_PASSWORD|CONNECTORS_TOKEN_[A-Z]+'
secrets="$secrets|GITHUB_CLIENT_SECRET|DISCORD_(CLIENT_SECRET|BOT_TOKEN)"
grep -E "^($secrets)=" .env | cut -d= -f2- | grep -v '^$' | grep -c -F -f - "$dump"
```

Supprimer le dump après usage (`rm "$dump"`) : il contient un jeton valide.

## 4. Preuve observée

### 4.1 Dump avant chiffrement

Relevé le 16/12/2026 par la procédure du §3, au commit `7ecc33f` : un compte créé sur le web, GitHub relié par une
OAuth App de test. Dans les extraits, `…` remplace le jeton, l'adresse e-mail, le sel et le haché du mot de passe, et
la fin de l'empreinte de session. Le dump complet n'est pas versionné.

Tables du dump qui contiennent des lignes, hors version des migrations : `subscription`, `user_account` et
`user_session`, une ligne chacune. `oauth_state` est vide : la liaison terminée a supprimé son `state`.

```text
COPY public.subscription (id, user_id, service, state, reconnected_at, access_token, refresh_token, access_token_expires_at, account) FROM stdin;
61feb4fc-f385-4f6f-bd7c-ae7f25cb1130	9873df73-3971-4161-9610-924f54f50ab1	github	active	\N	\\x67686f5f…	\N	\N	\N
\.

COPY public.user_account (id, email, password_hash, created_at) FROM stdin;
9873df73-3971-4161-9610-924f54f50ab1	…	$argon2id$v=19$m=19456,t=2,p=1$…	2026-12-15 23:04:33.182995+00
\.

COPY public.user_session (token_hash, user_id, created_at, last_seen_at) FROM stdin;
\\xe5471244…	9873df73-3971-4161-9610-924f54f50ab1	2026-12-15 23:04:39.866296+00	2026-12-15 23:04:39.866296+00
\.
```

Décodage du jeton et rejeu auprès de GitHub, par les commandes du §3.2 :

```text
$ grep -o '67686f5f[0-9a-f]*' "$dump" | wc -l
1
$ token=$(grep -o '67686f5f[0-9a-f]*' "$dump" | head -n 1 | xxd -r -p)
$ echo "${token:0:4}… ${#token} caractères"
gho_… 40 caractères
$ curl -sS -D - -o /dev/null -H "Authorization: Bearer $token" https://api.github.com/user \
  | grep -i -E '^HTTP|^x-oauth-scopes'
HTTP/2 200
x-oauth-scopes: public_repo
```

Contrôle des secrets de l'environnement, sur les 10 valeurs que les commandes du §3.2 lisent dans `.env` (Discord
n'était pas configuré) : `0` ligne du dump ne contient l'une d'elles.

Ce que montre le relevé :

- `access_token` contient les octets du jeton, sans transformation : le dump les écrit en hexadécimal, et `xxd -r -p`
  rend le jeton tel que GitHub l'a donné. Il n'y a rien à casser.
- Chercher `67686f5f` (`gho_`) trouve tous les jetons GitHub de la base, sans connaître le schéma.
- Rejoué hors de l'application, sans session AREA ni secret de l'environnement, le jeton est accepté : GitHub répond
  `200` avec le scope `public_repo`, et le corps de la réponse, non reproduit ici, est le compte GitHub de
  l'utilisateur. Le dump suffit pour agir en son nom.
- `refresh_token` et `access_token_expires_at` sont vides : une OAuth App GitHub ne donne ni jeton de renouvellement ni
  date d'expiration (ADR 0019).
- Le mot de passe n'y est que haché par Argon2id, et la session que par l'empreinte de son jeton.

### 4.2 Données sensibles du dump

Les colonnes de la base au commit `7ecc33f` qui portent un secret ou une donnée personnelle. Les autres (identifiants,
dates, états, types du catalogue) ne révèlent rien d'utile sans elles.

| Table et colonne | Contenu | Dans le dump | Ce qu'un attaquant en fait | Traitement |
| ---------------- | ------- | ------------ | -------------------------- | ---------- |
| `subscription.access_token` | jeton d'accès délégué (`gho_…` pour GitHub) ; vide pour Discord, relié par le bot | en clair, en hexadécimal | appeler l'API du service au nom de l'utilisateur, sans autre secret | chiffré par SEC-CRYPTO (#75) |
| `subscription.refresh_token` | jeton de renouvellement ; vide pour GitHub, rempli par les services Google et Spotify de M3 | en clair, en hexadécimal | obtenir de nouveaux jetons d'accès, sans limite de durée | chiffré par SEC-CRYPTO (#75) |
| `subscription.account` | identifiant du serveur Discord relié (ADR 0019) | en clair | savoir où écrit le bot ; aucun accès sans le jeton du bot, qui n'est pas en base | non chiffré : un identifiant, pas un secret |
| `user_account.password_hash` | haché Argon2id, format PHC (ADR 0020) | haché | attaque par dictionnaire hors ligne, ralentie par Argon2id (19 MiB, 2 passes par essai) | déjà protégé (ADR 0020) |
| `user_session.token_hash` | SHA-256 d'un jeton de session de 32 octets aléatoires | empreinte | rien : retrouver un jeton de 256 bits depuis son empreinte est hors de portée | déjà protégé (ADR 0008) |
| `oauth_state.state_hash` | SHA-256 du `state` d'une liaison en cours, 10 min au plus | empreinte | rien, pour la même raison | déjà protégé (ADR 0016) |
| `oauth_state.code_verifier` | vérificateur PKCE d'une liaison en cours, 10 min au plus | en clair | rien seul : l'échange du code exige aussi le code d'autorisation de cette liaison et le secret du client, qui n'est pas en base | accepté : durée de vie courte |
| `user_account.email` | adresse e-mail du compte | en clair | donnée personnelle : hameçonnage, recoupement avec d'autres fuites | hors SEC-CRYPTO : lue en clair à chaque connexion (index sur `lower(email)`) ; SEC-GDPR |
| `workflow.name`, `workflow_node.params` | nom et paramètres saisis par l'utilisateur : dépôt, salon, texte d'un message | en clair | donnée personnelle ; un secret si l'utilisateur en colle un dans un texte | hors SEC-CRYPTO ; SEC-GDPR |
| `watch.params` | copie des paramètres du trigger, sous la forme canonique que l'API enregistre (ADR 0010) | en clair | la même donnée que `workflow_node.params` | hors SEC-CRYPTO ; SEC-GDPR. Autre cycle de vie : supprimée avec la Subscription, ou par le planificateur au cycle qui suit la désactivation ou la suppression du dernier workflow actif qui l'utilise, pas par la cascade du workflow |
| `run.trigger_outputs`, `run_step.outputs` | données publiées par les services : titre, texte et auteur d'une issue, message envoyé | en clair | données personnelles de l'utilisateur et de tiers | hors SEC-CRYPTO ; SEC-GDPR (rétention, suppression) |
| `run_step.error_message`, `river_job.errors` | message d'erreur d'un nœud, erreurs des essais d'une tâche River | en clair | rien, s'ils ne portent ni jeton ni secret : c'est la règle de `run_step` (migration 00015) | vérifié sur un run complet, avec les logs (#107) |

La file River (`river_job.args`) ne porte que l'identifiant du run (ADR 0010).

Ne sont pas dans la base, donc pas dans le dump : le secret des OAuth Apps (`GITHUB_CLIENT_SECRET`,
`DISCORD_CLIENT_SECRET`), le jeton du bot Discord (`DISCORD_BOT_TOKEN`), les jetons de l'API interne des connecteurs
(`CONNECTORS_TOKEN_*`) et la future clé de chiffrement de #75. Tous passent par l'environnement des services (ADR 0015,
SYS-SECRETS). Les mots de passe des rôles PostgreSQL ne sont pas non plus dans un `pg_dump`, qui ne copie qu'une base :
ils sont dans le catalogue du cluster, sous forme de vérificateurs SCRAM, que donnent `pg_dumpall` ou une copie du
volume.

**Conclusion :** dans le dump, seuls les jetons délégués donnent un accès sans autre secret. SEC-CRYPTO chiffre ces
deux colonnes. Les autres données sensibles sont déjà hachées, sans usage seules (vérificateur PKCE, identifiant du
serveur Discord), ou des données personnelles que SEC-GDPR traite.

## 5. Protection

Décision et options écartées : ADR 0027.

- **Chiffrement authentifié** : les connecteurs chiffrent `access_token` et `refresh_token` par AES-256-GCM juste avant
  de les écrire, et les déchiffrent à la lecture (`server/internal/tokencrypt`, appelé par `PostgresStore.Link` et
  `PostgresStore.Find` dans `server/internal/connectors/store.go`). Ils sont le seul service qui reçoit la clé et lit
  ces colonnes (ADR 0005, ADR 0014) : l'API, le planificateur et le worker ne les voient pas.
- **Format** : `01 ‖ identifiant de clé (4 octets) ‖ nonce (12) ‖ chiffré ‖ tag (16)`, soit 33 octets de plus que le
  jeton. Le nonce est tiré au hasard à chaque liaison : deux utilisateurs qui auraient le même jeton n'ont pas le même
  chiffré.
- **Lié à sa place** : l'en-tête, l'utilisateur, le service et la colonne sont authentifiés avec le jeton (données
  associées de GCM). Un chiffré copié dans la ligne d'un autre utilisateur ou dans l'autre colonne ne s'ouvre pas.
- **Altération refusée** : un tag qui ne correspond plus fait échouer le nœud en `token_rejected`, sans appel au
  service, et met la Subscription « à reconnecter » ; seule une nouvelle liaison lui redonne un jeton
  (`server/internal/connectors/calls.go`, ADR 0013 complété par l'ADR 0027). Un identifiant de clé modifié l'est
  aussi : la clé qui a chiffré le jeton l'ouvre encore avec son propre identifiant. Un chiffré qu'aucune clé configurée
  n'ouvre est une erreur des connecteurs (`500`), qui ne met rien en pause.
- **Rien en clair** : la migration 00018 efface les jetons écrits en clair avant elle, et ses contraintes
  `subscription_access_token_sealed` et `subscription_refresh_token_sealed` refusent toute valeur qui n'a pas la forme
  d'un chiffré. Aucun chemin du code ne lit un jeton en clair.

### 5.1 Mise en place de la clé

La clé est 32 octets aléatoires, écrits en hexadécimal dans la variable `TOKEN_ENCRYPTION_KEY` du `.env`. Elle n'est
ni dans le code, ni dans le dépôt (`.env` est ignoré par git, `.env.example` n'a qu'une valeur publique pour essayer
le produit), ni dans la base. Le compose ne la passe qu'au service `connectors`. Pour la créer :

```bash
key=$(openssl rand -hex 32)
sed -i "s/^TOKEN_ENCRYPTION_KEY=.*/TOKEN_ENCRYPTION_KEY=$key/" .env && unset key
docker compose up -d --wait connectors
docker compose logs connectors | grep 'delegated tokens encrypted'
```

La dernière commande montre l'identifiant de la clé (`key_id`), jamais la clé. Sans clé, ou avec une valeur qui n'est
pas 32 octets en hexadécimal, les connecteurs refusent de démarrer (§6.5).

La clé se garde à part de la base, jamais avec ses sauvegardes. Perdue, aucun jeton ne se relit : chaque utilisateur
doit relier ses services. Changée à la main, les jetons écrits avec l'ancienne deviennent illisibles, sans
qu'aucune Subscription soit touchée : le planificateur reprend seul quand l'ancienne clé revient. Les runs, eux,
échouent en `connectors_unavailable`, sont réessayés environ 6 minutes, puis partent en dead letter (ADR 0013) : passé
ce délai, ils se rejouent un par un.

### 5.2 Rotation de la clé

Décision et options écartées : ADR 0031. La clé se remplace sans arrêter les connecteurs : pendant la rotation, ils ont
les deux clés, chiffrent avec la nouvelle et déchiffrent avec l'une ou l'autre. À faire si la clé a pu fuiter, quand
quelqu'un qui la connaissait quitte l'équipe, ou par précaution.

1. Vérifier qu'aucune rotation n'est en cours. La commande doit afficher `0`. Sinon, ne pas remodifier le `.env` :
   reprendre au `docker compose up` de l'étape 2, sans effet s'il a déjà été fait. Le `.env` dit que les clés ont été
   changées, pas que les connecteurs ont redémarré avec elles :

   ```bash
   grep -c '^TOKEN_ENCRYPTION_KEY_PREVIOUS=' .env
   ```

2. Faire de la clé actuelle l'ancienne, en générer une nouvelle, puis redémarrer les connecteurs, qui journalisent les
   deux identifiants. Garder aussi une copie de l'ancienne clé, à part, tant qu'une sauvegarde de la base en dépend :

   ```bash
   sed -i 's/^TOKEN_ENCRYPTION_KEY=/TOKEN_ENCRYPTION_KEY_PREVIOUS=/' .env
   printf '\nTOKEN_ENCRYPTION_KEY=%s\n' "$(openssl rand -hex 32)" >> .env
   docker compose up -d --wait connectors
   docker compose logs connectors | grep key_id
   ```

3. **Seulement si les connecteurs ont journalisé les deux identifiants** (`key_id` et `previous_key_id`) : rechiffrer
   les jetons. Des connecteurs restés avec l'ancienne clé seule ne liraient plus les jetons rechiffrés, et chiffreraient
   encore les nouvelles liaisons avec elle. La commande peut être relancée autant de fois que nécessaire :

   ```bash
   docker compose run --rm --no-deps connectors rotate-token-key; echo "code $?"
   ```

4. **Seulement si le code est `0`** : retirer l'ancienne clé, puis redémarrer les connecteurs.

   ```bash
   sed -i '/^TOKEN_ENCRYPTION_KEY_PREVIOUS=/d' .env
   docker compose up -d --wait connectors
   ```

Ce que deviennent les données chiffrées avec l'ancienne clé :

| Donnée | Pendant la rotation | Après |
| ------ | ------------------- | ----- |
| jeton lisible | rechiffré avec la nouvelle clé (`resealed`) ; rien d'autre ne change dans la Subscription | lu avec la nouvelle clé ; l'ancienne ne l'ouvre plus ; l'utilisateur n'a rien à faire |
| jeton altéré | refusé et effacé (`altered`), Subscription « à reconnecter » | une nouvelle liaison en écrit un autre |
| jeton d'une troisième clé, absente du `.env` | laissé tel quel (`remaining`) ; la commande sort en `1` et affiche l'identifiant de cette clé | mettre cette clé dans `TOKEN_ENCRYPTION_KEY_PREVIOUS` et relancer la commande ; perdue, relier les services |
| sauvegarde de la base antérieure | non touchée | toujours lisible avec l'ancienne clé, et avec elle seule. Restaurée, elle se remet à jour par les étapes 2 à 4, avec l'ancienne clé dans `TOKEN_ENCRYPTION_KEY_PREVIOUS` et la clé actuelle inchangée |

La rotation ne révoque rien : si la base **et** l'ancienne clé ont fuité, les jetons de cette copie restent valides chez
les services. Il faut alors que chaque utilisateur retire l'application chez le service, puis le relie.

## 6. Vérification

Les relevés des §6.1 à §6.5 datent du 17/12/2026, sur la branche de #75 (`feat/encrypt-subscription-tokens`) ; ceux
de #107 portent leur date.

### 6.1 Reproduction après chiffrement

1. Partir d'un commit qui contient #75, dans un dossier à part, et suivre le §3.1 avec deux différences : générer la
   clé (§5.1) avant le premier lancement, et lancer aussi le planificateur et le worker :

   ```bash
   key=$(openssl rand -hex 32)
   sed -i "s/^TOKEN_ENCRYPTION_KEY=.*/TOKEN_ENCRYPTION_KEY=$key/" .env && unset key
   docker compose up -d --wait db migrate api connectors web scheduler worker
   ```

2. Créer un compte, relier GitHub (§3.1), puis créer et activer un workflow dont le trigger est « nouvelle issue »
   (`github.issue_opened`) sur un dépôt public de l'utilisateur, sans activité pendant le relevé, avec une réaction
   « commenter l'issue » (`github.comment_issue`). Le planificateur interroge le dépôt chaque minute
   (`SCHEDULER_INTERVAL`) : les connecteurs déchiffrent le jeton à chaque fois.

3. Rejouer les commandes du §3.2 sans les changer. Pour aller plus loin que l'attaquant du §3.2, qui cherche `gho_`,
   lire directement la colonne `access_token` et la rejouer telle quelle :

   ```bash
   sealed=$(grep -A1 '^COPY public.subscription ' "$dump" | tail -n 1 | cut -f6 | sed 's/^\\\\x//')
   echo "${#sealed} caractères hexadécimaux"; printf %s "$sealed" | xxd -r -p | head -c 5 | xxd
   curl -sS -D - -o /dev/null -H "Authorization: Bearer $sealed" https://api.github.com/user \
     | grep -i -E '^HTTP|^x-oauth-scopes'
   ```

   Le contrôle des secrets de l'environnement compte aussi la clé :

   ```bash
   secrets='POSTGRES_PASSWORD|DB_[A-Z]+_PASSWORD|CONNECTORS_TOKEN_[A-Z]+|TOKEN_ENCRYPTION_KEY'
   secrets="$secrets|GITHUB_CLIENT_SECRET|DISCORD_(CLIENT_SECRET|BOT_TOKEN)"
   grep -E "^($secrets)=" .env | cut -d= -f2- | grep -v '^$' | grep -c -F -f - "$dump"
   ```

### 6.2 Dump après chiffrement

Un compte créé, GitHub relié par la même OAuth App de test qu'au §4.1, et le workflow du §6.1 actif. Tables du dump
qui contiennent des lignes, hors version des migrations et file River : `subscription` et `user_account` (une ligne
chacune), `user_session` (deux), `workflow` (une), `workflow_node` (deux). Les identifiants sont ceux d'une base de
test ; `…` remplace la fin du chiffré.

```text
COPY public.subscription (id, user_id, service, state, reconnected_at, access_token, refresh_token, access_token_expires_at, account) FROM stdin;
67057933-11b8-40e7-91a1-65e8df853b75	a6746041-7d23-4518-9605-fff2682d7504	github	active	\N	\\x015330a997…	\N	\N	\N
\.
```

Les commandes du §3.2, puis celles du §6.1 :

```text
$ grep -o '67686f5f[0-9a-f]*' "$dump" | wc -l
0
$ token=$(grep -o '67686f5f[0-9a-f]*' "$dump" | head -n 1 | xxd -r -p)
$ echo "${token:0:4}… ${#token} caractères"
… 0 caractères
$ curl -sS -D - -o /dev/null -H "Authorization: Bearer $token" https://api.github.com/user \
  | grep -i -E '^HTTP|^x-oauth-scopes'
HTTP/2 401
$ echo "${#sealed} caractères hexadécimaux"; printf %s "$sealed" | xxd -r -p | head -c 5 | xxd
146 caractères hexadécimaux
00000000: 0153 30a9 97                             .S0..
$ curl -sS -D - -o /dev/null -H "Authorization: Bearer $sealed" https://api.github.com/user \
  | grep -i -E '^HTTP|^x-oauth-scopes'
HTTP/2 401
```

Contrôle des secrets de l'environnement, sur les 11 valeurs que lisent les commandes du §6.1 (Discord n'était pas
configuré) : `0` ligne du dump ne contient l'une d'elles, clé comprise.

Le même jeton reste utilisable par l'application : au cycle de 14:50:56, pendant le relevé, l'interrogation du dépôt
par le planificateur réussit.

```text
{"level":"INFO","msg":"delegated tokens encrypted at rest","key_id":"5330a997"}
{"level":"INFO","msg":"request served","method":"POST","route":"POST /internal/actions/poll","status":200,"duration_ms":416.422}
```

Ce que montre le relevé :

- La Subscription est bien reliée (`active`), et `access_token` est rempli : le `0` de la recherche de `gho_` ne vient
  pas d'une base vide. Le jeton n'apparaît plus nulle part dans le dump, ni par son préfixe, ni par son texte.
- `access_token` fait 73 octets : les 40 du jeton, et 33 ajoutés par le chiffrement. Le premier octet est la version
  du format (`01`), les quatre suivants l'identifiant de la clé (`5330a997`), le même que celui que les connecteurs
  journalisent au démarrage. La clé elle-même n'est ni dans le dump ni dans les logs.
- Rejoué hors de l'application, le contenu de la colonne n'ouvre rien : GitHub répond `401`, sans scope.
- Les connecteurs, qui ont la clé, déchiffrent le même jeton et interrogent GitHub avec succès (`200`).

### 6.3 Octet modifié en base

L'évaluateur, avec un accès en écriture à la base, change un bit d'un octet du chiffré. L'octet 21 est le quatrième
du chiffré, après l'en-tête (5 octets) et le nonce (12) :

```bash
docker compose exec -T db sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB"' <<'SQL'
UPDATE subscription SET access_token = set_byte(access_token, 20, get_byte(access_token, 20) # 1)
WHERE service = 'github';
SQL
```

Puis, après le cycle suivant du planificateur (une minute au plus) :

```bash
docker compose logs --no-log-prefix connectors scheduler | grep -E 'actions/poll|altered|paused|poll failed'
docker compose exec -T db sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -Atc "SELECT service, state FROM subscription"'
```

Relevé, à 14:51:13 pour la modification (octets 18 à 25 du chiffré : `8cd6d92a96150a05` devenus `8cd6d92b96150a05`),
puis au cycle de 14:51:55 :

```text
{"level":"WARN","msg":"stored token altered: the subscription waits for a new link","watch_id":"80e354dd-0f2a-440e-9bba-40e1b2714a95","node_type":"github.issue_opened","service":"github"}
{"level":"INFO","msg":"subscription paused: its token was rejected","watch_id":"80e354dd-0f2a-440e-9bba-40e1b2714a95","node_type":"github.issue_opened","service":"github"}
{"level":"INFO","msg":"request served","method":"POST","route":"POST /internal/actions/poll","status":422,"duration_ms":15.884}
{"level":"ERROR","msg":"poll failed","watch_id":"80e354dd-0f2a-440e-9bba-40e1b2714a95","action":"github.issue_opened","error":"token_rejected: the stored github token cannot be decrypted: link github again"}
github|needs_reconnect
```

Ce que montre le relevé :

- Un seul bit changé suffit : le tag GCM ne correspond plus, et le jeton n'est pas déchiffré. Aucun appel à GitHub
  n'est fait avec un jeton altéré.
- Le refus suit l'ADR 0013, comme pour un jeton que le service refuse : `token_rejected`, Subscription
  `needs_reconnect`. `GET /api/subscriptions` répond `needs_reconnect`, et l'écran des services du client web affiche
  « To reconnect », avec les workflows qui l'utilisent en pause. Le planificateur ne l'interroge plus : au cycle de
  14:52:55, aucune interrogation, les logs des connecteurs n'en comptent toujours que deux.
- Les logs nomment la surveillance et le service, jamais le jeton ni ses octets.
- Le jeton d'origine est perdu pour l'application : seule une nouvelle liaison en écrit un autre, chiffré
  (`TestConnectorsStoreRefusesATokenWithOneByteChanged`, ADR 0027, §Preuve).

Le même refus vaut pour n'importe quel octet modifié seul, l'identifiant de clé (octets 2 à 5) compris : la clé qui a
chiffré le jeton l'ouvre encore avec son propre identifiant, ce qui prouve que seul l'identifiant a changé. Le relevé
en direct porte sur l'octet 21 ; `TestConnectorsStoreRefusesATokenWithOneByteChanged` rejoue aussi l'octet 3, et
`TestOpenRefusesEveryAlteredByte` chacun des octets. Seul un identifiant modifié en même temps qu'un autre octet se lit
comme une clé inconnue : refusé, mais en erreur des connecteurs, sans mise en pause (ADR 0027, conséquences
négatives).

### 6.4 Base en clair passée à la migration 00018

Les jetons écrits en clair avant #75 ne peuvent pas être chiffrés par la migration, qui n'a pas la clé : elle les
efface. Relevé sur une copie du volume du §4.1 (schéma à la migration 00016, un jeton GitHub en clair), copie
supprimée ensuite :

```text
avant : 1 correspondance de 67686f5f dans le dump
{"level":"INFO","msg":"schema up to date","applied":2}
COPY public.subscription (id, user_id, service, state, reconnected_at, access_token, refresh_token, access_token_expires_at, account) FROM stdin;
61feb4fc-f385-4f6f-bd7c-ae7f25cb1130	9873df73-3971-4161-9610-924f54f50ab1	github	needs_reconnect	\N	\N	\N	\N	\N
\.
après : 0 correspondance
```

La Subscription du §4.1 attend une nouvelle liaison. Le jeton effacé reste valide chez GitHub tant qu'il n'est pas
révoqué : une copie de la base prise avant #75 le donne toujours (§7).

### 6.5 Clé absente ou invalide

```text
$ docker compose run --rm --no-deps -e TOKEN_ENCRYPTION_KEY= connectors
{"level":"ERROR","msg":"cannot start","error":"invalid configuration: TOKEN_ENCRYPTION_KEY must be set: generate it with openssl rand -hex 32"}
$ docker compose run --rm --no-deps -e TOKEN_ENCRYPTION_KEY=not-a-key connectors
{"level":"ERROR","msg":"cannot start","error":"invalid configuration: TOKEN_ENCRYPTION_KEY must be 32 bytes written in hexadecimal (64 characters), such as the output of openssl rand -hex 32"}
```

Le service s'arrête avec le code `1`, et l'erreur nomme la variable sans citer sa valeur.

### 6.6 Rotation de la clé

Relevé le 25/12/2026 sur la branche de #107 (`feat/rotate-token-key`), par la procédure du §5.2, sur une stack de test
neuve : trois comptes reliés à GitHub, Spotify et Discord avec des jetons factices, puis un octet du jeton GitHub du
troisième modifié par la commande du §6.3. Cette requête compte les jetons de chaque clé, sans aucune clé :

```bash
docker compose exec -T db sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -At' <<'SQL'
SELECT encode(substring(token FROM 2 FOR 4), 'hex') AS key_id, count(*)
FROM subscription, LATERAL (VALUES (access_token), (refresh_token)) t (token)
WHERE token IS NOT NULL GROUP BY key_id;
SQL
```

```text
avant : 19e01235|9
étape 2, connecteurs redémarrés avec les deux clés
{"level":"INFO","msg":"delegated tokens encrypted at rest","key_id":"301b7b25"}
{"level":"INFO","msg":"key rotation in progress: the previous key still opens the delegated tokens","previous_key_id":"19e01235"}
étape 3
{"level":"WARN","msg":"altered tokens erased: their subscriptions wait for a new link","altered":1}
{"level":"INFO","msg":"key rotation complete: the previous key can be withdrawn","resealed":5,"altered":1,"remaining":0}
code 0
après : 301b7b25|8
étape 3, relancée
{"level":"INFO","msg":"key rotation complete: the previous key can be withdrawn","resealed":0,"altered":0,"remaining":0}
```

Six Subscriptions avaient un jeton, pour neuf jetons (Spotify en a deux). Cinq sont rechiffrées, celle dont le jeton
est altéré passe `needs_reconnect` sans jeton, et Discord, sans jeton, n'est pas compté. Plus aucun jeton ne porte
l'identifiant de l'ancienne clé.

Les refus, sur la même stack :

```text
clé qui n'est pas celle des jetons, sans ancienne clé
{"level":"ERROR","msg":"key rotation incomplete: some subscriptions need a key that is not the current one","resealed":0,"altered":0,"remaining":5,"remaining_key_ids":"301b7b25"}
code 1
ancienne clé égale à la nouvelle
{"level":"ERROR","msg":"cannot rotate the key","error":"invalid configuration: TOKEN_ENCRYPTION_KEY and TOKEN_ENCRYPTION_KEY_PREVIOUS must differ"}
code 1
```

**Sur un vrai jeton.** Relevé le 28/12/2026, sur une Subscription GitHub active, reliée par la page de consentement de
GitHub et utilisée par le workflow du §6.7 :

```text
avant : 301b7b25|1
étape 3
{"level":"INFO","msg":"key rotation complete: the previous key can be withdrawn","resealed":1,"altered":0,"remaining":0}
code 0
après : 30bed25d|1
étape 4, ancienne clé retirée, connecteurs redémarrés
{"level":"INFO","msg":"delegated tokens encrypted at rest","key_id":"30bed25d"}
{"level":"INFO","msg":"request served","method":"POST","route":"POST /internal/actions/poll","status":200,"duration_ms":578.69}
```

La dernière ligne est la première interrogation de GitHub après le retrait de l'ancienne clé : les connecteurs lisent le
jeton avec la nouvelle seule, et GitHub l'accepte. La Subscription est restée `active`, sans nouvelle liaison. Une
seconde issue, ouverte ensuite, a été détectée et commentée par le même workflow (run `succeeded`).

### 6.7 Logs d'un run complet

Un jeton peut fuir dans un log en clair, mais aussi chiffré : le critère interdit les deux. Le contrôle cherche donc le
préfixe des jetons GitHub, et chaque chiffré présent en base, en hexadécimal et en base64 (la forme sous laquelle un
service Go écrit des octets).

1. Suivre le §6.1 avec `LOG_LEVEL=debug` dans le `.env`, pour que chaque service dise tout ce qu'il peut dire, puis
   ouvrir une issue sur le dépôt et attendre le commentaire : le run est complet.
2. Garder les logs de tous les conteneurs, base comprise :

   ```bash
   logs="$(mktemp)"; docker compose logs --no-color > "$logs"
   grep -c 'POST /internal/reactions/execute' "$logs"
   ```

   Le compte doit être d'au moins `1` : sans réaction exécutée, la recherche porterait sur des logs sans run.
3. Chercher les jetons. `gho_` s'écrit `67686f5f` en hexadécimal et `Z2hvX` en base64. La première commande affiche le
   nombre de motifs, qui ne doit pas être nul ; les deux suivantes doivent afficher `0` :

   ```bash
   sealed="$(docker compose exec -T db sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -At' <<'SQL'
   SELECT unnest(ARRAY[encode(token, 'hex'), rtrim(translate(encode(token, 'base64'), E'\n', ''), '=')])
   FROM subscription, LATERAL (VALUES (access_token), (refresh_token)) t (token) WHERE token IS NOT NULL;
   SQL
   )"
   printf '%s\n' "$sealed" | grep -c .
   grep -c -i -F -f <(printf '%s\n' "$sealed" | grep .) "$logs"
   grep -c -E 'gho_|67686f5f|Z2hvX' "$logs"
   ```

4. Refaire le contrôle après une rotation (§5.2), avec les logs de la commande. Recréer un conteneur efface ses logs :
   les garder avant chaque redémarrage de la procédure, et chercher aussi les chiffrés d'avant la rotation.

Relevé le 28/12/2026, avec `LOG_LEVEL=debug` et un vrai compte GitHub : liaison, puis issue ouverte sur un dépôt public,
détectée et commentée par le workflow (run `succeeded`), rotation du §6.6, et seconde issue commentée de la même façon.

| Logs | Réactions exécutées | Motifs cherchés | Chiffrés trouvés | `gho_`, `67686f5f`, `Z2hvX` trouvés |
| ---- | ------------------- | --------------- | ---------------- | ----------------------------------- |
| tous les conteneurs, après le premier run | 1 | 2 | 0 | 0 |
| les mêmes, plus la rotation et le second run | 2 | 4 | 0 | 0 |

Le secret du client OAuth, les deux clés de chiffrement et les jetons de l'API interne, cherchés de la même façon, n'y
sont pas non plus. Les lignes de `run`, `run_step` et `river_job` laissées par les deux runs ne contiennent aucun jeton.
Pour vérifier la recherche elle-même, un chiffré et un `gho_` ajoutés à une copie de ces logs sont bien trouvés.

`TestNoTokenInTheLogsOfARun` (`server/internal/database/run_logs_test.go`) le rejoue à chaque contribution, au niveau
`debug`, avec les vrais connecteurs, planificateur et worker, sur une base réelle et un faux GitHub qui **recopie le
jeton reçu dans ses réponses d'erreur**. Le parcours : liaison, interrogation, renouvellement, réaction réussie,
réaction refusée (`401`), puis jeton altéré. Il cherche les jetons d'accès et de renouvellement, en clair et chiffrés,
le code d'autorisation, le `state`, le vérificateur PKCE, le secret du client OAuth et les jetons de l'API interne, sous
huit formes d'écriture. Il cherche aussi dans ce que le run laisse en base (`run`, `run_step`, `river_job`, §4.2).
`TestFindSecretSeesEveryFormOfAToken` vérifie que la recherche elle-même trouve un jeton écrit de chaque façon.

**Fuite trouvée et corrigée.** Ce contrôle a trouvé un jeton dans les logs de PostgreSQL, pas dans ceux de nos services.
Quand une contrainte refuse une ligne, PostgreSQL en journalise par défaut le contenu (`DETAIL: Failing row contains
(…)`). La contrainte de la migration 00018, qui refuse un jeton en clair, l'écrivait donc dans les logs :

```text
DETAIL:  Failing row contains (c41cde07-…, 00000000-…-000000000001, github, active, null, \x67686f5f3031…, null, null, null).
```

Le jeton est factice : c'est `TestTokenSchemaRefusesATokenInClear` qui l'écrit exprès. En service, il faudrait un bug
pour y arriver, mais la fuite serait réelle. Le compose règle maintenant `log_error_verbosity=terse` : le message nomme
toujours la contrainte et la table, sans la ligne. `TestTheDatabaseDoesNotLogTheRowsItRefuses` échoue si ce réglage
disparaît.

### 6.8 Tests

Les tests rejouent ces cas à chaque contribution (liste et rôle de chacun : ADR 0027, §Preuve) :

```bash
cd server
go test -race ./internal/tokencrypt ./internal/connectors ./internal/config
go test -race ./internal/database -run 'Token|ConnectorsStore|LinkFlow'   # base du compose, variables TEST_* (README)
```

`TestOpenRefusesEveryAlteredByte` change tour à tour chaque octet d'un chiffré : tous sont refusés comme altérés.

## 7. Limites

À écrire avec #108.
