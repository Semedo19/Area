# PoC persistance MongoDB

## DURÉE

- **Temps passé :** 30 minutes (les quatre critères atteints dans la timebox)
- **Timebox prévue :** 30 minutes

Heures **estimées** pour un développeur web qui découvre MongoDB en suivant la documentation et des tutoriels, comptées depuis le début du timer :

| Étape | Atteinte à |
|---|---|
| Prérequis : compose, volume nommé, `.env`, utilisateur applicatif | 0:08 |
| 1. Schéma : validateurs `$jsonSchema` et index | 0:16 |
| 2. Workflow de 5 réactions relu dans l'ordre | 0:21 |
| 3. Doublon refusé par la base | 0:26 |
| 4. Intégrité à la suppression | 0:29 |

## OÙ J'EN ÉTAIS

Le prérequis et les quatre critères étaient atteints quand le timer a sonné :

- ✅ **Prérequis.** MongoDB 9.0.8 tourne dans `docker-compose.yml` avec le volume nommé `mongo-data`, et les données survivent à `docker compose down` puis `up`. Les identifiants viennent de `.env` : `${VAR:?}` arrête le compose si une variable manque. Le client se connecte avec `area_app` (rôle `readWrite` sur la base `area`), créé par `init/01-create-app-user.js` et distinct de l'admin `root`.
- ✅ **1. Schéma.** `schema.js` crée `users`, `workflows` et `events`, chacune avec un validateur `$jsonSchema` (`validationLevel: strict`) et ses index. Il est lancé par `mongosh` avec le compte admin, et on peut le relancer : `collMod` remplace alors le validateur. Le validateur impose un trigger en premier, des réactions ensuite, au moins 2 nœuds et **aucun maximum** :

  ```
  refusé   premier nœud = réaction : Document failed validation (121)
  refusé   trigger seul            : Document failed validation (121)
  accepté  trigger + 10 réactions
  ```

- ✅ **2. Workflow.** `client.py` enregistre un trigger et 5 réactions dans **un seul document** (le tableau `nodes`), puis le relit dans l'ordre. Pas de collection `nodes`, pas de champ `position`, pas de jointure : MongoDB conserve l'ordre du tableau, et un document s'écrit d'un coup, sans transaction.
- ✅ **3. Déduplication.** Index unique `events_service_external_id_unique` sur `(service, external_id)` : le second insert lève `DuplicateKeyError` (`E11000`). Le client vérifie que c'est bien cet index qui refuse.
- ✅ **4. Intégrité.** MongoDB n'a pas de clé étrangère : la suppression de l'utilisateur passe, et son workflow reste en base avec un `owner_id` qui ne pointe plus sur rien. Supprimer les workflows d'un utilisateur est le travail du serveur.

Sortie du client :

```
OK     1. Connexion avec l'utilisateur applicatif : base area, authentifié comme area_app
OK     2. Création d'un utilisateur : _id 6b0ca0b83ebedfdcbfa91b86
OK     3. Enregistrement d'un workflow (1 trigger + 5 réactions) : _id 6b0ca0b83ebedfdcbfa91b87, 5 réactions
OK     4. Relecture du workflow et ordre des nœuds : trigger → node_1 → node_2 → node_3 → node_4 → node_5
OK     5. Même événement inséré deux fois, second refusé par la base : second refusé (E11000, index events_service_external_id_unique)
OK     6. Suppression de l'utilisateur, effet sur son workflow : workflow 6b0ca0b83ebedfdcbfa91b87 orphelin, son owner_id ne pointe plus sur rien
```

Sans `DATABASE_URL`, ou avec un mauvais mot de passe (`AuthenticationFailed`, code 18), l'étape 1 est en `ÉCHEC`, les suivantes sont marquées non exécutées, et le client sort avec le code 1.

## COMMANDES POUR TESTER

Depuis `spikes/mongodb/`, avec Docker et Python 3.

```bash
cp .env.example .env
docker compose up -d --wait
```

Appliquer le schéma (critère 1). Relancé, il affiche `mis à jour` au lieu de `créé` :

```bash
docker compose exec -T mongo sh -c 'mongosh --quiet -u "$MONGO_INITDB_ROOT_USERNAME" -p "$MONGO_INITDB_ROOT_PASSWORD" --authenticationDatabase admin "$MONGO_INITDB_DATABASE" /schema.js'
```

Lancer le client (critères 2 à 4). Attendu : six lignes `OK` et un code de sortie 0.

```bash
python3 -m venv .venv && .venv/bin/pip install -r requirements.txt
set -a && . ./.env && set +a && .venv/bin/python client.py; echo "exit=$?"
```

Vérifier que les données survivent au redémarrage (prérequis). Le nombre de workflows ne change pas :

```bash
docker compose down && docker compose up -d --wait
docker compose exec -T mongo sh -c 'mongosh --quiet -u "$APP_USERNAME" -p "$APP_PASSWORD" --authenticationDatabase "$MONGO_INITDB_DATABASE" "$MONGO_INITDB_DATABASE" --eval "db.workflows.countDocuments()"'
```

Tout supprimer, volume compris :

```bash
docker compose down -v
```

## CE QUI A PRIS LE PLUS DE TEMPS

- **Le validateur du tableau de nœuds.** `items: {…}` applique la même règle à tous les éléments, il ne sait pas dire « le premier est un trigger ». Il faut la forme tableau de `items` (le premier élément) plus `additionalItems` (les suivants).
- **Le test de déduplication.** `insert_one` ajoute `_id` au dictionnaire qu'on lui passe. Réinsérer le même dictionnaire échoue bien en `E11000`, mais sur l'index `_id` : le test serait vert pour une mauvaise raison. D'où un nouveau dictionnaire à chaque insert, et le nom de l'index vérifié dans l'erreur.
- **L'utilisateur applicatif.** Comme avec PostgreSQL, le script de `/docker-entrypoint-initdb.d` ne tourne qu'au premier démarrage, sur un volume vide. Changer un mot de passe dans `.env` ensuite ne change rien en base : il faut `docker compose down -v` (perte des données) ou `db.changeUserPassword()`.
- **Lancer `schema.js`.** Envoyé par l'entrée standard (`mongosh < schema.js`), il passe, mais mongosh affiche ses invites ligne par ligne. Monté dans le conteneur et passé en argument, la sortie est propre.

## POUR ALLER PLUS LOIN

- **Nœud condition :** le tableau linéaire ne l'exprime pas, `additionalItems` n'accepte que des réactions. Piste : un nœud `condition` qui porte ses deux branches (`then`, `else`), validé par `$jsonSchema` et par le serveur.
- **Ce que la base ne vérifie pas :** l'existence du propriétaire (critère 4), l'unicité des `id` de nœuds dans un workflow et la validité des key paths (`{{ trigger.title }}`). Tout cela reste au serveur.
- **Clé de déduplication :** deux utilisateurs abonnés au même dépôt GitHub reçoivent le même événement. La clé devra sans doute inclure l'abonnement ou le workflow.
- **Versionner le schéma :** `schema.js` remet le schéma à l'état du fichier, mais ne sait pas ce qui a déjà été appliqué ni comment revenir en arrière. C'est le rôle d'un outil de migration.

## À NOTER POUR LE DOC DE SÉLECTION PERSISTANCE

- **Sécurité :** `area_app` ne peut ni changer un validateur (`collMod`), ni créer un compte, ni lire la base `admin` (`Unauthorized`, code 13). `readWrite` lui permet en revanche de créer et de supprimer une collection : un rôle maison limité à `find`, `insert`, `update` et `remove` fermerait cette porte. Il n'y a pas de requêtes paramétrées au sens SQL, car le filtre est un objet : si une valeur venue du client est un objet, elle devient un opérateur (`{email: {$ne: null}}` renvoie tous les utilisateurs). Il faut donc valider les types à la frontière, et `$jsonSchema` ne protège que les écritures. Les connexions ne sont pas chiffrées dans le PoC (pas de TLS, port publié seulement sur `127.0.0.1`).
- **Jeton tiers chiffré (SEC-CRYPTO) :** un champ `binData` stockerait le jeton chiffré côté application, avec une clé hors de la base, et le validateur peut imposer ce type. Le chiffrement au repos du moteur de stockage est réservé à l'édition Enterprise.
- **Migrations :** `migrate` (golang-migrate) gère MongoDB, avec des migrations écrites en JSON (commandes `db.runCommand`). EF Core, ActiveRecord et `sqlx migrate`, cités pour PostgreSQL, ne gèrent pas MongoDB : pour C#, Ruby et Rust, l'outil reste à trouver.
- **Sauvegarde et restauration (SYS-BACKUP) :** `mongodump` et `mongorestore` sont fournis dans l'image. La restauration à un instant précis (`--oplog`) exige un replica set.
- **Healthcheck (SYS-HEALTH) :** `db.adminCommand('ping')` par `mongosh`, utilisé dans le compose. Il ne demande aucun secret.
- **Un seul worker par tâche (ENG-ASYNC) :** non testé. Une écriture sur un seul document est atomique, même sans replica set : `findOneAndUpdate({status: "pending"}, {$set: {status: "running"}})` donne une tâche à un seul worker, sans équivalent de `SKIP LOCKED`. Il reste à reprendre les tâches d'un worker mort (un champ `locked_until`).
- **Transactions (SEC-GDPR) :** pas de transaction sans replica set. Supprimer un utilisateur et tout ce qui lui appartient touche plusieurs collections : si le serveur s'arrête au milieu, il reste des données orphelines. Il faut un replica set d'un nœud, ou une suppression qu'on peut relancer jusqu'au bout (les données dépendantes d'abord, l'utilisateur en dernier).
