# SEC-CRYPTO : chiffrement au repos

Note de preuve de la feature SEC-CRYPTO, au format de `docs/subject/project/area-security_evidence.pdf`. Elle se
complète tâche par tâche : #74 montre ce que la base exposait avant le chiffrement, #75 chiffre les jetons, #107 outille
la rotation de clé et contrôle les logs d'un run, #108 termine la note.

État au 16/12/2026 : sections 1 à 4 écrites, sur l'état avant chiffrement ; sections 5 à 7 à venir.

## 1. Feature

- **Identifiant :** SEC-CRYPTO (Must, porteur Orion).
- **Affirmation démontrée :** une copie de la base ne donne aucun jeton délégué utilisable. Les jetons des services
  tiers y sont chiffrés par un chiffrement authentifié, avec une clé qui n'est ni dans le code, ni dans le dépôt, ni
  dans la base, et un jeton altéré est refusé.

Critères d'acceptation du sujet (`area-additional_features.pdf`) et où les observer :

| Critère | Où | État |
| ------- | -- | ---- |
| Ce qu'un dump exposait avant le chiffrement, données sensibles identifiées | §3, §4 | fait (#74) |
| Jetons tiers chiffrés au repos par un chiffrement authentifié ; l'évaluateur lit du chiffré en base | §5, §6 | #75 |
| Clé hors du code, du dépôt et de la base ; sa mise en place documentée | §5 | #75 |
| Aucun jeton, en clair ou chiffré, dans les logs d'un run complet | §6 | #107 |
| Rotation de clé documentée, avec le sort des données chiffrées par l'ancienne clé | §5 | #107 |
| Un jeton dont l'évaluateur modifie un octet est détecté et refusé | §6 | #75 |

## 2. Scénario d'attaque

- **Attaquant et point de départ :** il a obtenu une copie de la base, et rien d'autre : une sauvegarde volée
  (SYS-BACKUP), un `pg_dump` oublié sur un poste, le volume `pgdata` copié, ou un accès en lecture à PostgreSQL. Il n'a
  ni les variables d'environnement des services, ni accès à leurs conteneurs.
- **Cible :** les jetons délégués des services tiers, `subscription.access_token` et `subscription.refresh_token`
  (§4.2). Ce sont les seules données de la base qui ouvrent un accès sans autre secret.
- **Action :** lire le dump, décoder les colonnes `bytea` des jetons, puis appeler l'API du service avec le jeton.
- **Impact sans protection :** l'attaquant agit sur GitHub au nom de chaque utilisateur relié, avec le scope
  `public_repo` : écriture sur le code, les issues et les commentaires de ses dépôts publics (ADR 0019). Le jeton d'une
  OAuth App GitHub n'expire pas : l'accès dure jusqu'à ce que l'utilisateur retire l'application, ou que GitHub le
  révoque après un an sans usage. Les services de M3 (Gmail, Google Calendar, Spotify) ajouteront des jetons de
  renouvellement, qui donnent de nouveaux jetons d'accès sans limite de durée.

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

À écrire avec #75 (chiffrement, clé) et #107 (rotation).

## 6. Vérification

À écrire avec #75 (dump après chiffrement, octet modifié) et #107 (logs d'un run complet).

## 7. Limites

À écrire avec #108.
