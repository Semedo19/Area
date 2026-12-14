"""Découpage AREA jusqu'à M3 : données des épopées et des tâches.

Chaque tâche : clé, épopée, porteur, heures, jalon, titre, dépendances, labels,
feature, MoSCoW, critère de fin. Porteurs : O Orion, G Guillaume, L Lucas,
T Thiago, ALL les quatre, ou plusieurs initiales (« OLT »).

Zones revues le 03/12 : Guillaume le web, Lucas le mobile, Thiago la base, Docker, la CI, les connecteurs
et le worker, Orion le cœur du serveur. Les features additionnelles gardent leur porteur.

Révision du 14/12 (M2) : les tâches fermées gardent leur date réelle de fermeture (DONE), ENG-RETRY sort de la
sélection (R1 à R3 retirées), et les issues ouvertes depuis le 03/12 entrent dans le plan (fin du fichier).
"""

MEMBERS = {
    "O": ("Orion", "OrionPrt"),
    "G": ("Guillaume", "GuillaumeBonhomme78"),
    "L": ("Lucas", "Zerrias0"),
    "T": ("Thiago", "Semedo19"),
}

# clé -> (titre, porteur, issue existante ou None, description courte)
EPICS = {
    "E0": ("Rendu M1", "O", None, "Clôture du jalon Plan : board, validation du découpage, questions d'architecture, relecture."),
    "E1": ("ENG-ADR : ADR des décisions d'architecture (hors stack)", "G", 44, "Toutes les décisions d'architecture laissées au groupe, chacune dans un ADR."),
    "E2": ("Fondations : monorepo, Docker Compose, CI/CD", "T", None, "Le produit se construit, se teste et se lance de façon reproductible."),
    "E3": ("Contrat API OpenAPI", "L", None, "Contrat spec-first, code et clients générés, description servie et testée."),
    "E4": ("Serveur : comptes et authentification", "O", None, "Inscription, confirmation, connexion locale et OIDC, cloisonnement par utilisateur."),
    "E5": ("Abonnements aux services et SEC-CRYPTO", "O", None, "OAuth2 délégué, jetons stockés chiffrés, rafraîchis, rotation de clé."),
    "E6": ("Moteur de workflow et ENG-EXT", "O", None, "Modèle de workflow, registre de nœuds, about.json, key paths, validation."),
    "E7": ("Hooks et exécution asynchrone : ENG-ASYNC, ENG-RETRY", "T", None, "File de travail, worker, polling dédupliqué, exécution des runs, retries."),
    "E8": ("Connecteurs des 5 services", "T", None, "GitHub, Discord, Gmail, Google Calendar, Spotify : Actions et REActions."),
    "E9": ("Client web Angular", "G", None, "Parcours complet, builder, i18n, WCAG AA."),
    "E10": ("Client mobile Flutter", "L", None, "Liste, activation, historique des runs, i18n, WCAG AA, APK."),
    "E11": ("Exploitation et sécurité : SYS-HEALTH, SYS-SECRETS, SEC-DEPS, SYS-BACKUP", "L", None, "Features additionnelles d'exploitation et leurs preuves."),
    "E12": ("Données personnelles et administration : SEC-GDPR, ENG-ADMIN", "O", None, "Features additionnelles Should côté utilisateur et support."),
    "E13": ("Documentation, jalons et soutenance", "O", None, "Docs livrables, plan mis à jour, post-mortem, démos."),
}

# Tâches terminées : elles gardent leur date et ne sont plus planifiées.
# Date = fermeture de l'issue (révision du 14/12).
DONE = {
    "M1a": "2026-11-30", "M1b": "2026-11-30", "M1c": "2026-11-30", "M1d": "2026-11-30",
    "D1": "2026-12-07", "D2": "2026-12-04", "D3": "2026-12-04", "D4": "2026-12-07", "D5": "2026-12-05",
    "D6": "2026-12-07", "D7": "2026-12-07", "D8": "2026-12-05", "D9": "2026-12-07", "D10": "2026-12-07",
    "D11": "2026-12-09",
    "F1": "2026-12-07", "F2": "2026-12-07", "F3": "2026-12-08", "F4": "2026-12-11", "F5": "2026-12-09",
    "F6": "2026-12-12", "F7": "2026-12-08", "F8": "2026-12-11", "F9": "2026-12-09", "F10": "2026-12-07",
    "C1": "2026-12-08", "C2": "2026-12-09", "C3": "2026-12-10", "C4": "2026-12-09",
    "S1": "2026-12-07", "S2": "2026-12-11", "K1": "2026-12-12",
    "N1": "2026-12-08", "N2": "2026-12-09", "N3": "2026-12-12", "N4": "2026-12-12", "N6": "2026-12-09",
    "N7": "2026-12-11",
    "X1": "2026-12-10", "X2": "2026-12-11", "X3": "2026-12-12", "X4": "2026-12-11", "X5": "2026-12-14",
    "X7": "2026-12-11",
    "V1": "2026-12-12", "V2": "2026-12-12", "V3": "2026-12-12",
    "W1": "2026-12-08", "W2": "2026-12-13", "W3": "2026-12-14", "W4": "2026-12-14", "W5": "2026-12-14",
    "MB1": "2026-12-07", "MB2": "2026-12-09",
    "J1": "2026-12-09", "J3": "2026-12-13", "J4": "2026-12-14", "J5": "2026-12-14",
}

# Tâches à date fixe : réunions et jalons. Guillaume ne travaille que du lundi au mercredi après M2 :
# les réunions de janvier tombent ces jours-là. Celles de M2 (D1, J4, X5, J5) sont faites (DONE).
FIXED = {
    "J6": "2026-12-15",
    "J9": "2027-01-08",
    "D14": "2027-01-11", "J10": "2027-01-12", "J12": "2027-01-13",
}

EXISTING = {"M1a": 7}

T = []


def t(key, epic, who, h, ms, title, deps="", lab="", feat=None, moscow="Must", done="", first=False):
    T.append(dict(key=key, epic=epic, who=who, h=h, ms=ms, title=title,
                  deps=deps.split() if deps else [], labels=lab.split(),
                  feat=feat, moscow=moscow, done=done, first=first))


# ---------------------------------------------------------------- M1 (30/11)
t("M1a", "E0", "O", 1, "M1", "Board du projet : `planning/board-project.md`, limites WIP reportées dans le Project",
  "", "type:docs zone:planning",
  done="`planning/board-project.md` mergé ; limites WIP saisies dans la vue Board du Project")
t("M1b", "E0", "ALL", 1, "M1", "Valider en équipe le découpage jusqu'à M3 : tâches, porteurs, dates, dépendances",
  "M1a", "type:docs zone:planning",
  done="Chaque membre a relu ses tâches ; écarts corrigés dans le Project")
t("M1c", "E0", "ALL", 1, "M1", "Question d'architecture de chaque membre, un fichier par membre dans `docs/architecture/questions/`",
  "", "type:docs zone:planning",
  done="Une question par membre, écrite et commitée par lui, rattachée à l'ADR qui la tranchera")
t("M1d", "E0", "ALL", 1, "M1", "Relecture croisée du rendu M1",
  "M1b M1c", "type:docs zone:docs",
  done="Les livrables M1 du sujet sont cochés un par un")

# ---------------------------------------------------------------- M2 : ADR
t("D1", "E1", "ALL", 1, "M2", "Trancher en équipe : stratégie de merge, langue de la doc, protection de `main`",
  "", "type:docs zone:planning needs-decision",
  done="Décisions reportées dans le journal des décisions et `planning/vcs-choice.md`")
t("D2", "E1", "G", 3, "M2", "ADR : découpage en microservices, base partagée ou par service",
  "", "type:docs zone:docs needs-decision", feat="ENG-ADR",
  done="ADR mergé : liste des services, leurs responsabilités et leur accès à la base", first=True)
t("D3", "E1", "L", 3, "M2", "ADR : contrat API spec-first et génération du serveur Go et des clients Angular et Dart",
  "", "type:docs zone:docs zone:api needs-decision contract", feat="ENG-ADR",
  done="ADR mergé : générateurs choisis pour Go, Angular et Dart", first=True)
t("D4", "E1", "T", 2, "M2", "ADR : arborescence du monorepo, outils de lint, format et tests par zone",
  "", "type:docs zone:docs needs-decision", feat="ENG-ADR",
  done="ADR mergé ; commandes reportées dans le tableau des commandes")
t("D5", "E1", "O", 3, "M2", "ADR : modèle de workflow, validation à l'enregistrement, branche vide après une condition",
  "", "type:docs zone:docs domain:workflow needs-decision", feat="ENG-ADR",
  done="ADR mergé : types de nœuds, clés publiées, règles de validation, sort d'une branche vide", first=True)
t("D6", "E1", "O", 2, "M2", "ADR : valeur manquante à l'exécution d'un key path",
  "D5", "type:docs zone:docs domain:workflow needs-decision", feat="ENG-ADR",
  done="ADR mergé : comportement déterministe documenté")
t("D7", "E1", "T", 3, "M2", "ADR : exécution des hooks, file de travail, worker, déduplication des événements",
  "", "type:docs zone:docs domain:hooks needs-decision", feat="ENG-ASYNC",
  done="ADR mergé : file choisie et justifiée, identifiant d'occurrence par Action", first=True)
t("D8", "E1", "O", 3, "M2", "ADR : session des clients, liaison OIDC et compte local, cycle de vie des jetons délégués",
  "", "type:docs zone:docs domain:auth domain:services needs-decision", feat="ENG-ADR",
  done="ADR mergé : fournisseur OIDC, forme de la session, durée et renouvellement des jetons", first=True)
t("D9", "E1", "O", 2, "M2", "ADR : schéma de `about.json` et politique de version",
  "D5", "type:docs zone:docs domain:catalogue needs-decision", feat="ENG-EXT",
  done="ADR mergé : schéma documenté et versionné")
t("D10", "E1", "T", 2, "M2", "ADR : sémantique d'échec d'un nœud en cours de run",
  "D5 D7", "type:docs zone:docs domain:workflow needs-decision", feat="ENG-RETRY",
  done="ADR mergé : état d'un run après l'échec d'un nœud ; premier livrable d'ENG-RETRY", first=True)
t("D11", "E1", "L", 1, "M2", "Services du MVP : GitHub OAuth App ou GitHub App, abonnement au bot Discord",
  "", "type:docs zone:planning domain:services needs-decision external",
  done="Questions 2 et 4 de `planning/services-actions-reactions.md` tranchées")

# ---------------------------------------------------------------- M2 : fondations
t("F1", "E2", "T", 2, "M2", "Squelette du monorepo selon l'ADR d'arborescence",
  "D4", "type:chore zone:deploy",
  done="Dossiers créés, module Go initialisé, README minimal, `.editorconfig`")
t("F2", "E2", "T", 4, "M2", "Docker Compose : PostgreSQL 17, volume nommé, utilisateur applicatif à moindres privilèges",
  "F1", "type:feat zone:deploy",
  done="`docker compose up` lance la base ; l'utilisateur applicatif ne peut pas créer de table")
t("F3", "E2", "T", 3, "M2", "Pilote PostgreSQL et outil de migration du serveur, migrations jouées au démarrage",
  "F2", "type:feat zone:server contract",
  done="Une migration de test passe et repasse sans erreur")
t("N2", "E6", "T", 3, "M2", "Schéma BDD des workflows et des nœuds, avec la doc du modèle de persistance",
  "D5 F3", "type:feat zone:server contract",
  done="Migration mergée ; `docs/architecture/` décrit tables, contraintes et cascades")
t("F4", "E2", "L", 1, "M2", "`.env.example` complet, configuration uniquement par l'environnement",
  "F2", "type:chore zone:deploy", feat="SYS-SECRETS",
  done="Chaque variable a une description et une valeur factice")
t("F5", "E2", "T", 3, "M2", "Images Docker du serveur et du worker, services du compose",
  "S1 F2 D2", "type:feat zone:deploy",
  done="Image multi-étapes minimale ; `docker compose up` sert l'API", first=True)
t("F6", "E2", "G", 2, "M2", "Image Docker du client web, service du compose",
  "W1 F2", "type:feat zone:deploy",
  done="Le client web est servi par le compose")
t("F8", "E2", "T", 3, "M2", "CI serveur : `go vet`, tests avec `-race`, `govulncheck`, build",
  "S1", "type:ci zone:ci", feat="SEC-DEPS",
  done="Un échec est visible sur la PR")
t("F9", "E2", "G", 2, "M2", "CI web : lint, tests, build",
  "W1", "type:ci zone:ci",
  done="Un échec est visible sur la PR")
t("J3", "E2", "L", 1, "M2", "README v0 : lancer la stack, adresses de l'API, de sa doc et du web",
  "F5 F6", "type:docs zone:docs",
  done="Un membre lance la stack sur un clone frais en suivant le README")

# ---------------------------------------------------------------- M2 : contrat
t("C1", "E3", "L", 4, "M2", "Contrat OpenAPI v0 : auth locale, workflows, `about.json`, abonnements, runs",
  "D3 D5", "type:feat zone:api contract",
  done="Contrat mergé dans une PR dédiée, valide au linter OpenAPI")
t("C2", "E3", "L", 3, "M2", "Code serveur généré depuis le contrat, description et interface navigable servies",
  "C1 S1", "type:feat zone:server zone:api",
  done="La description et son interface sont accessibles depuis le compose")
t("C3", "E3", "G", 2, "M2", "Client HTTP Angular généré depuis le contrat",
  "C1 W1", "type:chore zone:web",
  done="Le client est régénéré par une commande documentée")

# ---------------------------------------------------------------- M2 : serveur
t("S1", "E4", "O", 4, "M2", "Squelette du serveur Go : routeur, configuration par l'environnement, logs sans secret",
  "F1", "type:feat zone:server",
  done="Le serveur démarre, lit son port dans l'environnement, journalise en JSON")
t("S2", "E4", "O", 4, "M2", "Inscription et connexion locales : mot de passe haché, session selon l'ADR",
  "S1 F3 C2 D8", "type:feat zone:server domain:auth",
  done="Tests du succès, du mauvais mot de passe et du compte inexistant")
t("S3", "E4", "O", 3, "M3", "Tests de cloisonnement : un utilisateur ne voit jamais les ressources d'un autre",
  "S2", "type:feat zone:server domain:auth",
  done="Test : un utilisateur reçoit 404 sur le workflow d'un autre")
t("K1", "E5", "O", 4, "M2", "Abonnement OAuth2 générique : `state` anti-CSRF, callback, Subscription enregistrée",
  "S2 D8", "type:feat zone:server domain:services",
  done="Un compte GitHub est relié ; un `state` rejoué est refusé")
t("N1", "E6", "O", 4, "M2", "ENG-EXT : interface commune des nœuds (validation, exécution) et registre au démarrage",
  "D5 F1", "type:feat zone:server domain:workflow", feat="ENG-EXT",
  done="Interface documentée ; aucun chargement dynamique ; tests du registre")
t("N3", "E6", "O", 3, "M2", "Endpoint `about.json` généré depuis le registre",
  "N1 D9 C2", "type:feat zone:server domain:catalogue", feat="ENG-EXT",
  done="Un nœud enregistré apparaît dans `about.json` sans autre modification")
t("N4", "E6", "O", 4, "M2", "API des workflows : créer, lire, lister, activer, désactiver, supprimer, structure validée",
  "N2 S2 C2", "type:feat zone:server domain:workflow",
  done="Une chaîne invalide (2 conditions, branche qui fusionne) est refusée à l'enregistrement ; requêtes filtrées par utilisateur")
t("N6", "E6", "O", 3, "M2", "Substitution des key paths sans évaluation de code, valeur manquante selon l'ADR",
  "N1 D6", "type:feat zone:server domain:workflow",
  done="Tests : clé présente, clé manquante, tentative d'injection de template")
t("N7", "E6", "L", 3, "M2", "Nœud condition : égal, contient, supérieur à",
  "N1", "type:feat zone:server domain:workflow",
  done="Deux successeurs ; tests des deux branches")

# ---------------------------------------------------------------- M2 : exécution
t("X1", "E7", "T", 3, "M2", "ENG-ASYNC : file de travail choisie par l'ADR, ajoutée au compose",
  "D7 F2", "type:feat zone:deploy domain:hooks", feat="ENG-ASYNC",
  done="La file démarre avec le compose")
t("X2", "E7", "T", 4, "M2", "ENG-ASYNC : worker séparé, capacité réglée par configuration",
  "X1 S1", "type:feat zone:server domain:hooks", feat="ENG-ASYNC",
  done="Changer une variable change le nombre de runs en parallèle")
t("X7", "E7", "L", 2, "M2", "Client HTTP sortant commun avec timeouts bornés et documentés",
  "F1", "type:feat zone:server domain:services", feat="ENG-ASYNC",
  done="Tous les connecteurs passent par lui ; un tiers muet coupe au timeout")
t("X3", "E7", "T", 4, "M2", "Exécuteur de run : trigger, condition, réactions, résultat de chaque nœud enregistré",
  "X2 N6 N2 D10", "type:feat zone:server domain:workflow", feat="ENG-ASYNC",
  done="Un run réussi et un run en échec sont enregistrés selon l'ADR")
t("X4", "E7", "T", 4, "M2", "Planificateur de polling des Actions, déduplication par identifiant d'occurrence",
  "X1 N1 N2 D7", "type:feat zone:server domain:hooks",
  done="Test : la même issue vue deux fois ne lance qu'un run", first=True)
t("X5", "E7", "OLT", 2, "M2", "Workflow MVP de bout en bout sur le compose : issue GitHub, condition, Discord et commentaire",
  "X3 X4 V2 V3 K1 N4 W3 F5 MB2", "type:test zone:server domain:workflow",
  done="Le workflow tourne sans client ouvert, sur un clone frais")

# ---------------------------------------------------------------- M2 : services
t("V1", "E8", "L", 4, "M2", "GitHub : app OAuth et Action « nouvelle issue » (polling avec ETag)",
  "N1 D11 X7 D8", "type:feat zone:server domain:services external",
  done="Une issue ouverte publie `title`, `labels`, `url`, `number`")
t("V2", "E8", "L", 2, "M2", "GitHub : REAction « commenter une issue »",
  "V1", "type:feat zone:server domain:services",
  done="Commentaire posté avec un texte qui contient un key path")
t("V3", "E8", "T", 2, "M2", "Discord : REAction « envoyer un message » par webhook de salon",
  "N1 D11 X7", "type:feat zone:server domain:services",
  done="Message posté dans un salon de test", first=True)

# ---------------------------------------------------------------- M2 : web
t("W1", "E9", "G", 4, "M2", "Squelette Angular : routeur, intercepteur d'auth, Transloco fr/en, ESLint",
  "", "type:feat zone:web domain:i18n",
  done="Lint et tests passent ; bascule fr/en sans rechargement")
t("W2", "E9", "G", 3, "M2", "Écrans d'inscription et de connexion",
  "W1 C3", "type:feat zone:web domain:auth",
  done="Erreurs du serveur affichées ; aucune chaîne en dur")
t("W4", "E9", "G", 2, "M2", "Écran des services : relier un compte par OAuth2",
  "W2 K1", "type:feat zone:web domain:services",
  done="Le compte GitHub se relie depuis le web", first=True)
t("W5", "E9", "G", 4, "M2", "Builder v0 : trigger, condition, réactions, paramètres lus dans `about.json`",
  "W3 N3 N4", "type:feat zone:web domain:workflow",
  done="Le workflow MVP se crée depuis le web ; aucun catalogue codé en dur", first=True)

# ---------------------------------------------------------------- M2 : docs et jalon
t("J1", "E13", "O", 2, "M2", "`docs/architecture/` v0 : modèle de workflow et sémantique d'échec",
  "D5 D10", "type:docs zone:docs domain:workflow",
  done="Le modèle et la sémantique d'échec sont décrits, avec renvoi aux ADR")
t("J4", "E13", "O", 2, "M2", "Plan mis à jour et analyse des changements depuis M1",
  "", "type:docs zone:planning",
  done="`planning/` : ce qui a changé, la preuve qui l'a fait changer, son coût")
t("J5", "E13", "ALL", 1, "M2", "Révision de la sélection de features (dernière possible) et répétition de la démo M2",
  "J4 X5", "type:docs zone:planning",
  done="Sélection confirmée ou modifiée dans `planning/moscow-features.md`")

# ================================================================ M3 (15/12 → 15/01)
# Reportés de M2 faute de capacité, à faire en premier.
t("MB1", "E10", "L", 4, "M2", "Squelette Flutter : `gen-l10n` fr/en, adresse du serveur configurable",
  "", "type:feat zone:mobile domain:i18n",
  done="L'application démarre ; l'adresse du serveur se change dans les réglages")
t("C4", "E3", "L", 3, "M2", "Client HTTP Dart généré depuis le contrat",
  "C1 MB1", "type:chore zone:mobile",
  done="Le client est régénéré par une commande documentée")
t("F7", "E2", "L", 4, "M2", "APK Android produit par le compose, SDK Flutter et NDK figés",
  "MB1 F2", "type:feat zone:deploy zone:mobile",
  done="`docker compose up` produit un APK installable", first=True)
t("F10", "E2", "L", 2, "M2", "CI mobile : `flutter analyze`, tests, build de l'APK",
  "MB1", "type:ci zone:ci",
  done="Un échec est visible sur la PR", first=True)
t("MB2", "E10", "L", 4, "M2", "Mobile : connexion, liste des workflows, activer et désactiver",
  "MB1 C4", "type:feat zone:mobile domain:workflow",
  done="Tests widget avec `MockClient` et `meetsGuideline`")
t("H1", "E11", "G", 4, "M3", "SYS-HEALTH : endpoint de santé par dépendance (BDD, OIDC, file), réponse en moins d'1 s",
  "S1 X1", "type:feat zone:server", feat="SYS-HEALTH",
  done="Base arrêtée : identifiée, statut en échec, réponse < 1 s, aucun secret")
t("N5", "E6", "O", 3, "M3", "Validation des key paths à l'enregistrement : référence non déclarée refusée",
  "N4 N1", "type:feat zone:server domain:workflow",
  done="Test : `{{ node_2.inconnu }}` refusé avec un message clair")
t("W3", "E9", "G", 3, "M2", "Web : liste des workflows, activer et désactiver",
  "W2 C1", "type:feat zone:web domain:workflow",
  done="Activation visible immédiatement ; aucune chaîne en dur")
t("X6", "E7", "T", 3, "M3", "API de l'historique des runs d'un workflow",
  "X3 C2", "type:feat zone:server zone:api domain:workflow contract",
  done="Contrat étendu dans une PR dédiée ; pagination")
t("K2", "E5", "O", 2, "M3", "SEC-CRYPTO : dump de la base avant chiffrement, données sensibles identifiées",
  "K1", "type:docs zone:docs domain:security", feat="SEC-CRYPTO",
  done="Extrait du dump « avant » conservé pour la note de preuve")
t("K3", "E5", "O", 4, "M3", "SEC-CRYPTO : jetons chiffrés (AES-GCM), clé fournie par l'environnement, altération refusée",
  "K2", "type:feat zone:server domain:security", feat="SEC-CRYPTO",
  done="Le dump ne montre que du chiffré ; un octet modifié est refusé")
t("SS1", "E11", "L", 1, "M3", "SYS-SECRETS : scan des secrets du contenu et de l'historique en CI",
  "F8", "type:ci zone:ci", feat="SYS-SECRETS",
  done="Scan propre, ou secret historique documenté comme révoqué")
t("F11", "E2", "T", 1, "M3", "Protection de `main` : revue approuvée et CI verte obligatoires",
  "F8 F9 F10 D1", "type:chore zone:ci external",
  done="Un push direct et une PR rouge sont refusés")
t("DP1", "E11", "T", 4, "M3", "SEC-DEPS : scan des dépendances du serveur et des deux clients en CI, seuil bloquant",
  "F8 F9 F10", "type:ci zone:ci domain:security", feat="SEC-DEPS",
  done="Une dépendance vulnérable connue bloque la PR")

# Socle M3 : serveur et abonnements
t("S4", "E4", "O", 6, "M3", "Confirmation de compte par e-mail : lien à usage unique, SMTP de dev dans le compose",
  "S2", "type:feat zone:server domain:auth",
  done="Compte non confirmé refusé ; lien rejoué refusé")
t("S5", "E4", "O", 6, "M3", "Connexion OIDC : redirection, callback, vérification du jeton d'identité",
  "S2 D8", "type:feat zone:server domain:auth external",
  done="Connexion de bout en bout avec le fournisseur choisi")
t("S6", "E4", "O", 3, "M3", "OIDC : rattachement à un compte local existant",
  "S5", "type:feat zone:server domain:auth",
  done="Même e-mail : comportement de l'ADR, testé")
t("K4", "E5", "O", 3, "M3", "Rafraîchissement des jetons délégués expirés",
  "K3", "type:feat zone:server domain:services",
  done="Un hook Google tourne au-delà de l'heure de vie du jeton d'accès")
t("C5", "E3", "L", 4, "M3", "Test de conformité : échoue si l'implémentation diverge de la description",
  "C2", "type:test zone:server zone:api",
  done="Le test casse quand on modifie une réponse sans toucher au contrat")

# Services
t("V4", "E8", "T", 6, "M3", "GitHub : REAction « créer une issue » et Action « run en échec »",
  "V1", "type:feat zone:server domain:services",
  done="Workflow « CI cassée » rejoué sur notre propre dépôt")
t("V5", "E8", "T", 4, "M3", "Discord : bot et Action « nouveau message dans un salon »",
  "V3", "type:feat zone:server domain:services",
  done="Message vu une fois, jamais retraité")
t("V6", "E8", "T", 6, "M3", "Gmail : client OAuth Google et Action « mail reçu »",
  "K4", "type:feat zone:server domain:services external",
  done="Mail filtré publie `from`, `subject`, `message_id` ; question 1 des services tranchée")
t("V7", "E8", "T", 3, "M3", "Gmail : REAction « envoyer un mail »",
  "V6", "type:feat zone:server domain:services",
  done="Mail envoyé avec un objet issu d'un key path")
t("V8", "E8", "L", 6, "M3", "Google Calendar : Action « événement imminent » et REAction « créer un événement »",
  "V6", "type:feat zone:server domain:services",
  done="Les deux nœuds apparaissent dans `about.json`")
t("V9", "E8", "L", 6, "M3", "Spotify : app OAuth, Action « titre liké » et REAction « ajouter à une playlist »",
  "K4", "type:feat zone:server domain:services external",
  done="Question 3 des services tranchée ; chemins d'API de 2026")
t("V11", "E8", "T", 1, "M3", "Contrôle des seuils : S ≥ 5 dont 3 en OAuth2, A + R ≥ 10 sur le client le moins complet",
  "V4 V5 V7 V8 V9", "type:test zone:planning domain:services",
  done="Décompte écrit, vérifié sur le web et le mobile")

# Exécution
t("X8", "E7", "T", 3, "M3", "ENG-ASYNC : worker arrêté, travail mis en file, redémarrage sans perte",
  "X3", "type:test zone:server domain:hooks", feat="ENG-ASYNC",
  done="Scénario rejouable en démo, test automatisé\n"
       "- Rattrapage `worker_lost` (`docs/architecture/failure-semantics.md`, §8) : une tâche périodique River passe "
       "`failed` avec `worker_lost` chaque run `queued`, `running` ou `retrying` dont la tâche est terminée, "
       "abandonnée, annulée ou absente, avec les nœuds suivants `skipped` (test sur PostgreSQL). C'est ce qui "
       "débloque un run perdu au dernier essai, qui sinon reste `running` et bloque la modification de son workflow "
       "(ADR 0007)\n"
       "- Un run en cours d'exécution n'est jamais touché par ce rattrapage (test)")
t("X9", "E7", "T", 2, "M3", "ENG-ASYNC : `docs/features/ENG-ASYNC.md`",
  "X8", "type:docs zone:docs", feat="ENG-ASYNC",
  done="Où observer chaque critère")

# Web
t("W6", "E9", "G", 8, "M3", "Builder : réordonner (glisser-déposer et boutons clavier), branches, insertion de key paths",
  "W5 N5", "type:feat zone:web domain:workflow",
  done="Workflow de 4 réactions créé au clavier seul")
t("W7", "E9", "G", 4, "M3", "Web : historique des runs d'un workflow",
  "W3 X6", "type:feat zone:web domain:workflow",
  done="Succès et échec de chaque nœud visibles")
t("W8", "E9", "G", 3, "M3", "Web : connexion OIDC et confirmation de compte",
  "S4 S5", "type:feat zone:web domain:auth",
  done="Parcours d'inscription complet depuis le web")
t("W9", "E9", "G", 4, "M3", "Web : responsive et cohérence visuelle avec le mobile",
  "W6", "type:feat zone:web",
  done="Parcours complet sur mobile, tablette et bureau")
t("W10", "E9", "G", 6, "M3", "Web : audit WCAG AA et corrections, deux langues sur tout le parcours",
  "W9 W8", "type:docs zone:web domain:a11y domain:i18n",
  done="`docs/accessibility/` : outil, écrans, corrigé, non corrigé et pourquoi")

# Mobile
t("MB3", "E10", "L", 4, "M3", "Mobile : historique des runs d'un workflow",
  "MB2 X6", "type:feat zone:mobile domain:workflow",
  done="Le mobile montre ce que le workflow a fait")
t("MB4", "E10", "L", 4, "M3", "Mobile : connexion OIDC",
  "S5 MB2", "type:feat zone:mobile domain:auth",
  done="Connexion OIDC depuis l'APK")
t("MB5", "E10", "L", 3, "M3", "Mobile : responsive et cohérence visuelle avec le web",
  "MB3", "type:feat zone:mobile",
  done="Téléphone et tablette, portrait et paysage")
t("MB6", "E10", "L", 6, "M3", "Mobile : audit WCAG AA et corrections, deux langues sur tout le parcours",
  "MB5 MB4", "type:docs zone:mobile domain:a11y domain:i18n",
  done="`docs/accessibility/` : outil, écrans, corrigé, non corrigé et pourquoi")

# Exploitation (Must)
t("H2", "E11", "G", 3, "M3", "SYS-HEALTH : healthchecks du compose, démo arrêt de la BDD, `docs/features/SYS-HEALTH.md`",
  "H1", "type:docs zone:deploy zone:docs", feat="SYS-HEALTH",
  done="Où observer chaque critère")
t("SS2", "E11", "L", 4, "M3", "SYS-SECRETS : clone frais lancé depuis `.env.example`, aucun secret dans les logs d'un run",
  "SS1 X5", "type:test zone:deploy", feat="SYS-SECRETS",
  done="Scénario de l'évaluateur rejoué, grep des logs vide")
t("SS3", "E11", "L", 2, "M3", "SYS-SECRETS : `docs/features/SYS-SECRETS.md`",
  "SS2", "type:docs zone:docs", feat="SYS-SECRETS",
  done="Où observer chaque critère")
t("DP2", "E11", "T", 3, "M3", "SEC-DEPS : rapport accessible, findings acceptés justifiés, veille des vulnérabilités",
  "DP1", "type:docs zone:docs domain:security", feat="SEC-DEPS",
  done="Le finding le plus grave est expliqué")
t("DP3", "E11", "T", 3, "M3", "SEC-DEPS : note de preuve `docs/security/SEC-DEPS.md`",
  "DP2", "type:docs zone:docs domain:security", feat="SEC-DEPS",
  done="Au format de `area-security_evidence.pdf`")
t("K5", "E5", "O", 4, "M3", "SEC-CRYPTO : rotation de clé outillée et documentée, aucun jeton dans les logs d'un run",
  "K3", "type:feat zone:server domain:security", feat="SEC-CRYPTO",
  done="Rotation rejouée ; grep des logs d'un run complet vide")
t("K6", "E5", "O", 3, "M3", "SEC-CRYPTO : note de preuve `docs/security/SEC-CRYPTO.md`",
  "K5", "type:docs zone:docs domain:security", feat="SEC-CRYPTO",
  done="Au format de `area-security_evidence.pdf`")
t("N8", "E6", "O", 4, "M3", "`HOWTOCONTRIBUTE.md` : ajouter un Service, une Action, une REAction, un type de nœud",
  "N5", "type:docs zone:docs", feat="ENG-EXT",
  done="Un autre membre ajoute un nœud en suivant la procédure")
t("N9", "E6", "O", 3, "M3", "ENG-EXT : `docs/features/ENG-EXT.md`, répétition de l'ajout d'un nœud en direct",
  "N8", "type:docs zone:docs", feat="ENG-EXT",
  done="Le commit du dernier nœud ne touche que le nœud et son enregistrement")

# Déploiement et docs (Must)
t("D12", "E1", "T", 2, "M3", "ADR : cible et chaîne du déploiement continu",
  "", "type:docs zone:docs needs-decision", feat="ENG-ADR",
  done="ADR mergé")
t("F12", "E2", "T", 4, "M3", "Test de bout en bout du workflow MVP en CI, sur le compose",
  "X5", "type:test zone:ci",
  done="La CI lance le compose et vérifie un run réussi")
t("F13", "E2", "T", 6, "M3", "Déploiement automatique depuis `main`, sans étape manuelle",
  "D12 F11", "type:ci zone:ci zone:deploy",
  done="Un merge sur `main` déploie le produit")
t("D13", "E1", "G", 2, "M3", "ENG-ADR : statuts à jour, ADR remplacés reliés, `docs/features/ENG-ADR.md`",
  "D12", "type:docs zone:docs", feat="ENG-ADR",
  done="Chaque ADR a un statut et une date")
t("J7", "E13", "T", 4, "M3", "README complet : installation, exploitation, API, commandes, endpoints, artefacts",
  "F13", "type:docs zone:docs",
  done="Un membre qui ne l'a pas écrit lance tout en le suivant")
t("J8", "E13", "O", 4, "M3", "`docs/architecture/` complète : moteur, persistance, features et où les observer",
  "J1 N2", "type:docs zone:docs",
  done="Chaque critère d'acceptation a un endroit où l'observer")
t("J11", "E13", "T", 4, "M3", "Workflow de démo finale (≥ 4 réactions) et enregistrement de secours",
  "V7 V8", "type:test zone:docs",
  done="Mail → issue → Discord → événement → réponse, enregistré en vidéo")
t("J9", "E13", "O", 3, "M3", "Planning final réel : prévu contre réalisé",
  "", "type:docs zone:planning",
  done="Board, WBS et MoSCoW reflètent ce qui s'est passé")
t("J6", "E13", "ALL", 1, "M3", "Rétrospective M2",
  "J5", "type:docs zone:planning",
  done="Trois actions décidées, reportées dans le board")
t("D14", "E1", "ALL", 2, "M3", "ENG-ADR : répétition, décrire le produit sous une option rejetée de chaque ADR",
  "D13", "type:docs zone:docs", feat="ENG-ADR",
  done="Chaque membre répond pour chaque ADR")
t("J10", "E13", "ALL", 3, "M3", "Post-mortem",
  "J9", "type:docs zone:planning",
  done="Ce qui a réussi, échoué, changé, quelle preuve, ce qu'on referait autrement")
t("J12", "E13", "ALL", 4, "M3", "Présentation, démo live et répétition de la défense individuelle",
  "J11 D14", "type:docs zone:docs",
  done="Chaque membre défend une décision à laquelle il a contribué")

# Should
t("B1", "E11", "L", 4, "M3", "SYS-BACKUP : sauvegardes horodatées planifiées hors du conteneur BDD",
  "F2", "type:feat zone:deploy", feat="SYS-BACKUP", moscow="Should",
  done="Une sauvegarde par période, stockée hors du conteneur")
t("B2", "E11", "L", 4, "M3", "SYS-BACKUP : restauration en une commande, démo destruction puis restauration",
  "B1", "type:feat zone:deploy", feat="SYS-BACKUP", moscow="Should",
  done="Le produit repart sur les données précédentes")
t("B3", "E11", "L", 2, "M3", "SYS-BACKUP : perte maximale, jetons dans les dumps, `docs/features/SYS-BACKUP.md`",
  "B2 K3", "type:docs zone:docs", feat="SYS-BACKUP", moscow="Should",
  done="Perte maximale déduite du planning des sauvegardes")
t("P1", "E12", "O", 3, "M3", "SEC-GDPR : inventaire des données personnelles (finalité, lieu, rétention)",
  "N2", "type:docs zone:docs domain:security", feat="SEC-GDPR", moscow="Should",
  done="Inventaire commité")
t("P2", "E12", "O", 4, "M3", "SEC-GDPR : export des données depuis le web, fichier lisible par machine",
  "P1", "type:feat zone:server zone:web contract", feat="SEC-GDPR", moscow="Should",
  done="Export JSON téléchargé depuis le web")
t("P3", "E12", "O", 6, "M3", "SEC-GDPR : suppression complète du compte, révocation des jetons délégués",
  "P1 K3", "type:feat zone:server domain:security", feat="SEC-GDPR", moscow="Should",
  done="Après suppression, la base ne contient que ce qui est documenté")
t("P4", "E12", "O", 4, "M3", "SEC-GDPR : rétention des runs appliquée, sort des sauvegardes, note de preuve",
  "P3 B1", "type:docs zone:docs domain:security", feat="SEC-GDPR", moscow="Should",
  done="`docs/security/SEC-GDPR.md` au format du sujet")
t("AD1", "E12", "G", 4, "M3", "ENG-ADMIN : rôle administrateur et zone d'administration protégée",
  "S3", "type:feat zone:server domain:auth", feat="ENG-ADMIN", moscow="Should",
  done="Un utilisateur normal est refusé")
t("AD2", "E12", "G", 6, "M3", "ENG-ADMIN : désactiver un utilisateur ou un service, effets sur l'auth et les AREA",
  "AD1", "type:feat zone:server", feat="ENG-ADMIN", moscow="Should",
  done="Utilisateur désactivé ne se connecte plus ; AREA du service désactivé ne se déclenchent plus")
t("AD3", "E12", "G", 4, "M3", "ENG-ADMIN : inspection des AREA sans jetons, journal d'audit",
  "AD1", "type:feat zone:server", feat="ENG-ADMIN", moscow="Should",
  done="Chaque action admin enregistre acteur et date")
t("AD4", "E12", "G", 6, "M3", "ENG-ADMIN : écrans web d'administration, `docs/features/ENG-ADMIN.md`",
  "AD2 AD3", "type:feat zone:web", feat="ENG-ADMIN", moscow="Should",
  done="Où observer chaque critère")
t("V10", "E8", "L", 6, "M3", "Actions et REActions au-delà de 10, puisées dans la réserve",
  "V11", "type:feat zone:server domain:services", moscow="Should",
  done="Chaque ajout a un workflow qui le justifie")

# Could
# ENG-RETRY (R1 à R3) retirée de la sélection à M2 (`planning/moscow-features.md`, section 6).
t("MB8", "E10", "G", 3, "M3", "3e langue sur les deux clients",
  "W10 MB6", "type:feat zone:web zone:mobile domain:i18n", moscow="Could",
  done="Parcours complet dans la 3e langue")

# ================================================================ Révision du 14/12
# Issues ouvertes après le 03/12, hors du découpage d'origine. Reliées à leur numéro dans le fichier d'état,
# sans le marqueur du script : la synchronisation ne touche ni leur corps ni leurs assignés, seulement leurs
# dates, leur estimation, leur taille et leur case. Estimations proposées le 14/12, à confirmer par le porteur.
t("F14", "E2", "T", 1, "M3", "Dependabot pour les actions GitHub figées par SHA",
  "", "type:ci zone:ci domain:security",
  done="`.github/dependabot.yml` mergé, au moins `github-actions`")
t("D15", "E1", "L", 1, "M3", "ADR 0019 : jeton GitHub sans expiration seulement pour une app créée avant le 5 janvier 2027",
  "", "type:docs zone:docs domain:services external",
  done="Statut de l'ADR 0019 relié à la limite ; app de l'équipe créée ou transférée avant le 05/01", first=True)
t("S7", "E4", "O", 4, "M3", "Limite des tentatives de connexion et d'inscription (`429 too_many_requests`)",
  "", "type:feat zone:server domain:auth domain:security needs-decision",
  done="Au-delà du seuil, les opérations d'auth répondent 429 ; clé et seuils décidés")
t("N10", "E6", "O", 1, "M3", "Catalogue : vérifier qu'un service offre au moins deux composants",
  "V5", "type:test zone:server domain:catalogue",
  done="Le test échoue si on retire un composant d'un service")
t("N11", "E6", "O", 3, "M3", "Décider : borne du nombre de nœuds et de paramètres d'un workflow",
  "", "type:feat zone:server domain:workflow needs-decision contract",
  done="Décision écrite, contrat et validation alignés")
t("X10", "E7", "T", 3, "M3", "Planificateur : une interrogation d'Action au-delà du délai bloque sa surveillance",
  "", "type:fix zone:server domain:hooks",
  done="Une interrogation trop longue ne bloque plus la surveillance")
t("V12", "E8", "T", 3, "M3", "Discord : le bot quitte l'ancien serveur quand l'utilisateur en relie un autre",
  "", "type:feat zone:server domain:services",
  done="Relier un autre serveur fait partir le bot de l'ancien, si personne d'autre ne l'a relié")
t("V13", "E8", "L", 1, "M3", "ADR 0019 : vérifier le commentaire d'une issue sur un dépôt d'organisation sans approbation",
  "", "type:docs zone:docs domain:services external",
  done="Résultat écrit dans la preuve de l'ADR 0019")
t("W11", "E9", "G", 3, "M3", "Web : pause d'un workflow désactivé, repli de l'adresse de retour et 404 au basculement",
  "", "type:fix zone:web domain:workflow",
  done="Les trois écarts relevés en revue sont corrigés et testés")
t("W12", "E9", "G", 2, "M3", "Web : session oubliée après un 401 sur complete, et repli du nom des services",
  "", "type:fix zone:web domain:services",
  done="Les finitions relevées en revue sont corrigées et testées")
t("MB9", "E10", "L", 4, "M3", "Mobile : appliquer l'ADR 0024, http:// seulement vers une adresse locale",
  "", "type:feat zone:mobile domain:security",
  done="Chaque plage acceptée et refusée a son test ; vérifié sur l'APK du compose")
t("P5", "E12", "O", 2, "M3", "Purge des sessions expirées",
  "", "type:feat zone:server domain:security", feat="SEC-GDPR", moscow="Should",
  done="Les sessions expirées disparaissent sans intervention ; rétention notée dans l'inventaire")
