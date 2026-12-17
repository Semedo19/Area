# 0028. Déploiement continu : une VM Docker Compose, images GHCR, à chaque merge vert

- **Statut :** Proposé
- **Date :** 2026-12-17
- **Décideurs :** Thiago (CI, proposition, #111), à valider par Guillaume, Lucas et Orion
- **Pourquoi un ADR :** le sujet exige à M3 un produit déployé « sans étape manuelle », et la cible choisie fixe ce
  que l'évaluateur peut joindre en soutenance : une URL publique pour le web, le mobile et les retours OAuth de GitHub
  et Discord. Le choix décide aussi où vivent les images, qui a accès à la machine et ce qui part en ligne à chaque
  merge. Le changer plus tard voudrait dire refaire la chaîne et redéclarer les adresses de retour chez chaque service.
- **Relations :** s'appuie sur l'ADR 0011 (`compose.yaml` à la racine, `deploy/` pour le reste), sur le contrôle
  des CI de `.github/workflows/mirror.yml` et sur `GET /api/health` (ADR 0026) pour vérifier un déploiement.
  Tient l'engagement de l'ADR 0024 : un serveur déployé est servi en HTTPS.

## Contexte

- Le sujet, pour le produit final : « Automations run the linter, the tests and the build on every contribution,
  and deploy the product without manual steps. » Il demande aussi que tout se construise et se lance avec Docker
  Compose, ce que `compose.yaml` fait déjà en local.
- SYS-RELEASE (versions, rollback automatique, changelog) et SYS-K8S sont en *Won't*
  (`planning/moscow-features.md`). On ne vise que le socle : un déploiement automatique, pas une chaîne de release.
- La CI construit déjà les images du serveur (job `images` de `server.yml`) mais ne les pousse nulle part. Le web
  est construit par `npm run build`, son image seulement par le compose. Aucun workflow ne déploie.
- Les retours OAuth arrivent sur `<API_PUBLIC_URL>/api/subscriptions/<service>/callback` (ADR 0016), une adresse à
  déclarer chez GitHub et Discord. Le mobile refuse `http://` vers une adresse publique (ADR 0024). Une démo depuis
  une machine joignable par Internet exige donc une adresse stable en HTTPS.
- Le dépôt `Semedo19/Area` est public : ses paquets GHCR peuvent l'être aussi.

## Options envisagées

**Cible**

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Une VM Linux qui lance le même `compose.yaml`** | ce qui tourne en ligne est décrit par le fichier que l'évaluateur lance en local ; URL publique stable pour la démo et OAuth ; aucun service propre à un hébergeur | une machine à administrer : mises à jour, pare-feu, TLS, espace disque |
| Un PaaS (Fly.io, Render…) | rien à administrer, TLS fourni | le compose n'est pas repris : une configuration par service (api, connectors, scheduler, worker, migrate, web, db), propre à l'hébergeur ; offres gratuites qui endorment ou limitent les machines, or le planificateur doit tourner en continu (ADR 0010) |
| Pas d'hôte : publier images et APK | rien à héberger | aucune URL publique pour OAuth en démo ; « deploy the product » se réduit à publier des fichiers, défendable mal devant l'évaluateur |

**Arrivée du code sur la cible**

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **La CI pousse les images sur GHCR, taguées par le SHA du commit ; la cible fait `pull` puis `up`** | la cible ne compile rien : ni Go, ni Node, ni la chaîne Android ; l'image en ligne se rattache à un commit ; revenir à un commit précédent, c'est relancer avec son tag | un registre en plus ; un fichier compose de déploiement qui désigne des images au lieu de `build:` |
| La cible fait `git pull` puis `docker compose up --build` | rien de nouveau à mettre en place | la VM compile à chaque déploiement (CPU, mémoire, minutes d'indisponibilité) ; un build qui échoue sur la VM casse la prod ; ce qui tourne n'est pas l'image construite par la CI |

**Déclencheur**

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Chaque merge sur `main` dont les CI serveur et web sont vertes** | aucune étape manuelle, le critère du sujet tel quel ; `main` est toujours ce qui tourne ; même logique que le miroir vers le dépôt Epitech | un merge vert mais faux part en ligne sans relecture de plus |
| Un tag `vX.Y.Z` poussé par un membre | chaque mise en ligne est voulue | c'est une étape manuelle ; la version en ligne prend du retard sur `main` |

**Accès de la CI à la cible**

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **GitHub Actions se connecte en SSH et lance le déploiement** | chaque déploiement, son commit et son échec sont dans l'historique Actions, montrable en soutenance ; déploiement juste après le merge | port SSH ouvert sur Internet ; une clé qui ouvre la VM est stockée dans les secrets GitHub |
| La cible tire elle-même (timer, Watchtower) | aucun accès entrant | délai de détection ; le résultat n'apparaît pas sur GitHub ; un échec ne se voit que sur la VM |

## Décision

> Le produit est déployé sur **une VM Linux** qui lance **le même `compose.yaml`** qu'en local, avec des images
> **construites par la CI et poussées sur GHCR**, taguées par le SHA du commit. Chaque merge sur `main` dont les CI
> serveur et web sont vertes déclenche un workflow GitHub Actions qui se connecte **en SSH** à la VM et y lance le
> déploiement de ce commit. La VM ne compile jamais rien.

Raisons qui ont tranché :
- **Un seul fichier décrit le produit**, en local et en ligne. Ce que l'évaluateur lance chez lui et ce qu'il voit
  à l'URL publique ne divergent que par les images et la configuration.
- **Zéro geste humain entre le merge et la mise en ligne**, et la trace de chaque déploiement est dans Actions, à
  côté de la CI qui l'a autorisé.
- **La VM ne fait que tourner.** Les builds restent dans la CI, avec son cache ; un build qui échoue ne touche pas
  ce qui est en ligne.

Options écartées, pour ce projet :
- **PaaS** : il faudrait maintenir une seconde description du produit, propre à l'hébergeur, à côté du compose que
  le sujet exige. Il redevient intéressant si l'administration de la VM coûte plus que prévu.
- **Pas d'hôte** : pas d'adresse de retour OAuth publique, donc la démo GitHub et Discord tourne en local seulement.
- **Build sur la cible** : la VM devrait porter la chaîne de build, et chaque déploiement ferait tomber le produit
  le temps de compiler.
- **Tag de version** : la mise en ligne redevient une étape manuelle ; c'est l'objet de SYS-RELEASE, en *Won't*.
- **Pull depuis la cible** : un déploiement qui échoue ne se verrait pas sur GitHub, et la démonstration en
  soutenance passerait par une connexion à la VM.

### Mise en œuvre (PR suivantes)

- **Images.** Un workflow de déploiement construit les images du serveur (`migrate`, `api`, `connectors`,
  `scheduler`, `worker`) et du web depuis le commit déployé, avec le cache de la CI, et les pousse sur
  `ghcr.io/semedo19/area-<service>:<sha>`. Paquets publics : la VM les tire sans identifiant.
- **Compose.** Un fichier de surcharge dans `deploy/` désigne ces images. La VM lance `docker compose pull`, puis
  `docker compose up -d --wait --no-build` sur les services du serveur, le web et la base, **sans** le service
  `mobile` : la chaîne Android pèse plusieurs Go et l'APK n'a rien à faire sur un serveur. `migrate` passe avant les
  services, comme en local (ADR 0017).
- **Déclencheur.** `workflow_run` sur la réussite de *Server CI* ou *Web CI* sur `main`, et vérification que la
  dernière exécution de chacune sur `main` est verte, comme `mirror.yml`. Un seul déploiement à la fois
  (`concurrency` sans annulation). Le workflow ne tourne que sur `Semedo19/Area`, jamais sur le miroir Epitech.
- **SSH.** La clé de déploiement ne sert qu'à ça : dans `authorized_keys` de la VM, une commande forcée la limite à
  « déployer le commit `<sha>` ». La clé publique de la VM est épinglée dans un secret GitHub, pas lue par
  `ssh-keyscan` au moment du job.
- **Vérification.** Le job échoue, et le montre sur GitHub, si `up --wait` échoue ou si `GET /api/health` (ADR 0026),
  appelé par l'URL publique, ne répond pas `200` après le déploiement.
- **Retour arrière, à la main.** Un `workflow_dispatch` prend un SHA et redéploie ses images, toujours présentes sur
  GHCR. Pas de retour automatique : c'est SYS-RELEASE.

### Reste à trancher avant le passage en « Accepté »

- **L'hébergeur de la VM** (offre étudiante ou payante), et qui en détient l'accès d'administration.
- **Le TLS et le nom de domaine** : qui termine le HTTPS, et quels ports restent publiés sur la VM. Aujourd'hui le
  compose publie `8080` et `4200` sur toutes les interfaces.
- **La source des secrets de production** (`.env` de la VM : mots de passe de la base, jetons internes, clé de
  chiffrement des jetons délégués de l'ADR 0027, clés OAuth et du bot Discord) et leur mise à jour.
  À voir avec SYS-SECRETS (Lucas).

## Conséquences

- **Positives :**
  - le critère « deploy the product without manual steps » est observable dans l'historique Actions, commit par
    commit ;
  - une URL publique stable pour la démo : retours OAuth déclarés une fois chez GitHub et Discord, mobile en HTTPS
    sans exception locale ;
  - l'image en ligne se rattache à un commit par son tag, et un ancien commit se redéploie sans rien recompiler.
- **Négatives :**
  - **une machine à administrer par l'équipe** : mises à jour du système et de Docker, pare-feu, disque (images
    GHCR qui s'accumulent, volume PostgreSQL). Une VM oubliée devient la surface d'attaque la plus exposée du
    projet. Nous l'acceptons pour une durée bornée, jusqu'à la soutenance de M3.
  - **un merge vert mais faux part en ligne.** La relecture d'une PR et la CI sont les seuls garde-fous, et le
    retour arrière est manuel. Nous l'acceptons : avant la soutenance, personne d'autre que l'équipe n'utilise
    l'instance.
  - **une clé SSH vers la VM dans les secrets GitHub.** Qui obtient un accès en écriture aux workflows du dépôt
    peut déployer n'importe quel commit. La commande forcée l'empêche d'obtenir un shell, pas de déployer.
  - **les tests ne portent pas sur les images poussées** : la CI teste le code, le workflow de déploiement construit
    les images du même commit. Un écart ne viendrait que d'un Dockerfile. Le job `images` construit déjà ceux
    du serveur sur chaque PR qui le touche ; celui du web n'a pas encore d'équivalent.
  - **une instance unique** : un déploiement redémarre les services, et la base n'a pas de réplique. Les sauvegardes
    relèvent de SYS-BACKUP (Lucas).
- **Neutres :**
  - l'APK n'est pas servi par la VM : il reste produit par le compose local et par la CI mobile. Le publier relève
    de SYS-RELEASE.
  - un passage à SYS-RELEASE plus tard reprend cette chaîne : il ajoute des tags de version et un retour arrière
    automatique, sans changer de cible.
