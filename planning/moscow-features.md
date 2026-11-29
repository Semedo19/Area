# MoSCoW des features — version finale de l'équipe

Tri commun, fait après la mise en commun des tris individuels de chaque membre.
Source : `docs/subject/project/area-additional_features.pdf` (critères) et `area-project.pdf` (catégories, seuils).

## 1. Ce que veut dire chaque case

Rappels du sujet : D ≥ 2M = 8 ; une feature incomplète compte 0 ; la sélection est
annoncée à M1 (30/11) et modifiable une seule fois, à M2 (14/12), puis gelée.

| Case | Définition |
|---|---|
| Must | Feature qu'on s'oblige à faire. |
| Should | Feature qu'on veut faire, moins prioritaire qu'une Must. |
| Could | Feature qu'on aimerait bien faire si on a le temps. |
| Won't this time | Feature qu'on ne fait pas dans cette sélection, parce qu'on en priorise d'autres. Peut revenir à M2 si une Must casse. |

**Marge sur D ≥ 8, par scénario** : si la plus grosse Must échoue (elle compte alors 0), les Must restantes
valent encore au moins 8 points. Autrement dit : points Must ≥ 8 + difficulté de la plus grosse Must.

## 2. Tri

`Diff.` = catégorie du sujet (1 petit, 2 moyen, 3 gros). La colonne « Coût réel » donne ce que le sujet exige
au-delà du titre, les dépendances et ce qui recoupe le socle obligatoire.

| ID | Diff. | Coût réel, dépendances, recoupements | Case | Responsable | Pourquoi (1 ligne) |
|---|---|---|---|---|---|
| AI-EVAL | 2 | **Exige AI-NODE** (5 points à eux deux). Jeu étiqueté ≥ 15 exemples, métrique rejouable, 2 mesures datées. | Won't | — | → section 4 |
| AI-GUARD | 2 | Sans AI-NODE. Corpus ≥ 20 attaques, retrait de données perso puis restitution octet pour octet, journal des blocages. | Won't | — | → section 4 |
| AI-MULTIMODAL | 2 | Sans AI-NODE. Nœud audio/image → texte, limites de taille et de durée, format non supporté refusé sans casser la chaîne. | Won't | — | → section 4 |
| AI-NODE | 3 | Abstraction modèle réel + déterministe, quotas et timeout, cache, dry run, 2 cas d'usage. Dépend du moteur, des key paths et d'ENG-EXT, donc démarre en dernier. Sortie du modèle à valider dans le moteur. Pas de coût avec un petit modèle local. | Won't | — | → section 4 |
| AI-PROMPT | 1 | Sans AI-NODE. Prompts versionnés hors du code, rollback par configuration, comparaison de 2 versions sur ≥ 10 entrées. | Won't | — | → section 4 |
| AI-REVIEW | 2 | Sans modèle. Run suspendu qui survit à un redémarrage, liste web + mobile, expiration configurable. Touche moteur, web et mobile. | Won't | — | → section 4 |
| ENG-ADMIN | 2 | Rôle admin, désactivation d'utilisateurs et de services, audit des actions. Écrans web en plus. | **Should** | Guillaume | Ajoute une nouvelle partie au produit, avec ses écrans. Profite de SEC-CRYPTO, mais aucune Must n'en dépend. |
| ENG-ADR | 1 | Recoupe les ADR déjà prévus à M1. ≥ 3 ADR dont un sur le moteur ; n'importe quel membre doit décrire le produit sous une option rejetée. | **Must** | Guillaume | Les ADR sont déjà dus pour M1 ; le travail en plus est de savoir défendre les options rejetées. |
| ENG-ASYNC | 3 | Broker ou file existante + worker séparé, arrêtable sans perte. Impose la forme de l'exécution des hooks : l'ADR correspondant reste à écrire. Un service de plus dans le compose. | **Must** | Thiago | Un partenaire lent ne bloque plus l'API, et un worker arrêté ne perd pas le travail en attente. Tranche du même coup la façon d'exécuter les hooks. |
| ENG-EXT | 2 | Recoupe le socle (about.json, abstractions, HOWTOCONTRIBUTE). Discipline git : le commit du dernier nœud ne touche que ce nœud et son enregistrement. Ajout d'un nœud en direct en soutenance. | **Must** | Orion | Recoupe le socle, et rend bon marché l'ajout de services et d'Actions/REActions (voir le périmètre facultatif plus bas). |
| ENG-RETRY | 2 | Sans broker. Retry borné à délais croissants, idempotence des REActions à effet de bord, dead letter + rejeu. | **Could** | Thiago | Complète ENG-ASYNC : une erreur passagère d'un tiers se rattrape sans doubler l'effet de bord. Dépend de la sémantique d'échec d'un nœud, à trancher par ADR. |
| ENG-TEMPLATES | 3 | Export/import d'AREA sans jetons, rattachement aux subscriptions de l'importeur, rejet des fichiers altérés, format versionné. | Won't | — | → section 4 |
| SEC-AUTH | 2 | Allow list de redirections, rejet des callbacks rejoués, protection contre l'interception du code **aussi sur mobile**, rate limit et journal. | Won't | — | → section 4 |
| SEC-CRYPTO | 2 | Jetons tiers (stockés de toute façon par le socle) chiffrés avec un chiffrement authentifié, clé hors dépôt et hors BDD, rotation documentée, altération détectée. | **Must** | Orion | Les jetons tiers sont la donnée la plus sensible et le socle les stocke de toute façon. Rend presque gratuit le critère « jetons » de SYS-BACKUP. |
| SEC-DEPS | 1 | Scan automatique sur serveur + 2 clients, seuil bloquant. S'appuie sur la CI exigée à M2. | **Must** | Thiago | Se branche sur la CI exigée à M2. |
| SEC-GDPR | 2 | Inventaire des données, export, suppression complète avec révocation des jetons, rétention appliquée, sort des backups documenté. | **Should** | Orion | S'appuie sur SEC-CRYPTO (jetons). Attention : avec SYS-BACKUP, il faut documenter ce que devient un compte supprimé dans les backups. |
| SEC-SSRF | 2 | N'a de sens que si un utilisateur fournit une URL (REAction requête HTTP, webhook…). Plages privées, résolution DNS changeante, redirections, timeout et taille max. | Won't | — | → section 4 |
| SEC-THREAT | 3 | Modèle de menace + chaîne d'attaque rejouée en direct avec preuves + ≥ 2 indicateurs de détection implémentés. Beaucoup de doc et de démo. | Won't | — | → section 4 |
| SYS-BACKUP | 2 | Backups planifiés hors du conteneur BDD, restauration en une commande, perte maximale chiffrée, jetons protégés dans les backups. | **Should** | Lucas | Profite de SEC-CRYPTO (jetons déjà chiffrés dans les dumps), mais aucune Must n'en dépend. |
| SYS-HEALTH | 1 | Endpoint de santé par dépendance (BDD, OIDC, hooks), réponse en moins d'1 s même si une dépendance est injoignable. | **Must** | Guillaume | Petite, et se greffe sur le Docker Compose exigé. Doit aussi surveiller le broker et le worker d'ENG-ASYNC, qui exécutent les hooks. |
| SYS-K8S | 3 | Manifests complets, cluster pendant la soutenance, plusieurs réplicas, diagnostic en ligne de commande. S'ajoute au Docker Compose exigé, ne le remplace pas. | Won't | — | → section 4 |
| SYS-OBS | 3 | Recoupe le socle (le mobile doit montrer ce que les workflows ont fait). Records de run immuables, métriques lisibles par un outil du marché, dashboard provisionné, vues web. | Won't | — | → section 4 |
| SYS-RELEASE | 2 | Images taguées dans un registre, release auto avec APK + changelog, rollback auto, redéploiement d'une ancienne version. Prolonge le « déploiement sans étape manuelle » de M3. | Won't | — | → section 4 |
| SYS-SECRETS | 1 | Recoupe le socle (`.env.example`, aucun secret dans les logs). Scan de l'historique propre, un clone frais démarre. | **Must** | Lucas | Recoupe les règles de sécurité de base qu'on applique de toute façon. |

Périmètre facultatif du socle (le reste du socle n'est pas négociable) :

| Élément | Case | Responsable | Pourquoi |
|---|---|---|---|
| Client iOS (bonus du sujet) | Won't | — | Pas du tout prioritaire et demanderai trop de travail. |
| Plus de 5 services / plus de 10 Actions + REActions | Should | Lucas | Le but est de faciliter le plus possible la création de services et d'Actions/REActions donc ça demanderai théoriquement pas trop de travail. |
| Une 3e langue | Could | Guillaume | Si on intègre bien la traduction, ça devrait être assez facile de faire une troisième langue. |

## 3. Répartition de l'effort

Les pourcentages portent sur l'effort du **catalogue** seulement, le socle obligatoire est à part.
L'effort est estimé d'après la difficulté du sujet (1, 2, 3), qui inclut tests et documentation.

| Case | Part visée | Points (part réelle sur 19) | Justification |
|---|---|---|---|
| Must | 60 % | 11 (58 %) | Ce qu'on promet. Les 40 % restants sont ce qu'on peut sacrifier pour sauver les Must quand une estimation casse. |
| Should | 25 % | 6 (32 %) | Coupée en second : absorbe une deuxième mauvaise semaine, ou une Must qui coûte le double de prévu. Plus que le repère de 20 % parce qu'une Should est une feature qu'on veut faire. |
| Could | 15 % | 2 (11 %) | Coupée en premier, sans regret. 15 % ≈ une semaine sur les sept qui restent : absorbe à elle seule une mauvaise semaine sans toucher aux Should. |

**Écart à la cible.** La case Should est plus grosse que visé et la Could plus petite. À elles deux, elles
gardent 42 % de l'effort hors Must, au-dessus des 40 % visés.

**Pourquoi 60 % et pas plus.** Nos estimations seront optimistes :
- si la stack retenue vient des spikes, personne dans l'équipe n'a déjà livré avec (spike Rust : 15 min perdues sur la seule installation d'axum) ;
- il reste environ 7 semaines entre M1 (30/11) et M3 (18/01), avec les fêtes au milieu ;
- les services tiers (OAuth, API) peuvent nous bloquer sans que ce soit de notre fait.

Le sujet le dit : un plan où tout est Must ne peut pas absorber une seule mauvaise semaine.

**Deux protections distinctes.** La marge par scénario (section 1) protège le seuil D ≥ 8 si une Must échoue.
Les 40 % hors Must protègent le calendrier, pour qu'on ait le temps de finir les Must.

**Ordre de sacrifice.** Could d'abord, puis Should, jamais Must. M2 (14/12) étant la dernière révision possible
de la sélection, une Could pas commencée à M2 sort de la sélection à ce moment-là.

**Approximation assumée.** On raisonne en semaines alors que les pourcentages portent sur l'effort du
catalogue, qui partage ce temps avec le socle. Ça donne un ordre de grandeur, pas un planning.

**Répartition par membre.** Points du catalogue portés par chacun, entre parenthèses la difficulté. Le
périmètre facultatif du socle ne compte pas dans D.

| Membre | Must | Should | Could | Points | Périmètre facultatif |
|---|---|---|---|---|---|
| Guillaume | ENG-ADR (1), SYS-HEALTH (1) | ENG-ADMIN (2) | — | 4 | Une 3e langue |
| Lucas | SYS-SECRETS (1) | SYS-BACKUP (2) | — | 3 | Plus de 5 services / plus de 10 Actions + REActions |
| Orion | ENG-EXT (2), SEC-CRYPTO (2) | SEC-GDPR (2) | — | 6 | — |
| Thiago | ENG-ASYNC (3), SEC-DEPS (1) | — | ENG-RETRY (2) | 6 | — |
| **Total** | 11 | 6 | 2 | 19 | |

Dépendances entre porteurs, à caler dans le découpage des tâches :
- SYS-HEALTH (Guillaume) surveille le broker et le worker d'ENG-ASYNC (Thiago).
- SYS-BACKUP (Lucas) et ENG-ADMIN (Guillaume) profitent du chiffrement des jetons de SEC-CRYPTO (Orion).
- SEC-GDPR (Orion) documente ce que devient un compte supprimé dans les backups de SYS-BACKUP (Lucas).
- Les services en plus (Lucas) s'ajoutent par l'interface d'ENG-EXT (Orion).

## 4. Won't this time — annoncé à l'équipe

Pour chaque élément : pourquoi pas cette fois. Les features qui partagent la même raison sont regroupées.

- **AI-NODE** : trop de risque pour 3 points dans notre situation.
  - *Un seul porteur possible* : un seul membre maîtrise le sujet. S'il est bloqué, personne ne reprend, et une
    feature incomplète compte 0. Le sujet met en garde contre l'effort concentré sur un seul membre.
  - *Démarre en dernier* : le nœud ne se branche qu'une fois le moteur, les key paths et l'interface d'ENG-EXT
    prêts. Sur 7 semaines avec les fêtes, c'est la feature la plus exposée au retard.
  - *Sortie non fiable* : la réponse du modèle n'est pas garantie conforme à la forme déclarée, surtout avec un
    petit modèle. Aucune feature du catalogue ne règle ça : il faut la valider et en définir la sémantique
    d'échec dans le moteur.

  Les autres faiblesses ont une solution : l'injection et les données personnelles sont réglées par AI-GUARD,
  les régressions de prompt par AI-PROMPT, la preuve de qualité par AI-EVAL, et un petit modèle local évite tout
  coût. Mais les ajouter concentrerait encore plus la sélection sur un seul membre.

  On lui préfère des features qui renforcent ce que le socle construit de toute façon (ENG-EXT, ENG-ASYNC,
  SEC-CRYPTO). On ne la prévoit pas non plus pour la révision de M2 : si elle est déjà risquée au début, elle
  le sera encore plus avec moins de temps devant nous.
- **AI-EVAL, AI-PROMPT, AI-GUARD** : leur **seul problème est qu'AI-NODE est en Won't**. Ce sont des
  features qui encadrent un nœud IA ; sans lui, elles rempliraient leurs critères sur une implémentation
  factice, sans besoin réel derrière. Ce qu'elles apporteraient avec AI-NODE :
  - *AI-EVAL* : exige AI-NODE. Mesure la qualité du nœud sur un jeu étiqueté, ce qui répond à la question
    « comment savez-vous que votre IA a raison ? ». Mais AI-NODE + AI-EVAL font 5 points, trop concentrés sur
    un seul membre.
  - *AI-PROMPT* : rend le nœud maintenable (prompts versionnés, retour en arrière par configuration,
    comparaison de deux versions). Utile dès qu'un prompt tourne en production, pas avant.
  - *AI-GUARD* : répond directement à deux risques d'AI-NODE cités plus haut, le contenu d'un mail qui oriente
    le modèle et les données personnelles envoyées au fournisseur.
- **AI-MULTIMODAL** : un nouveau type de donnée, pour un besoin qu'on n'a pas.
  - *Pas de cas d'usage* : aucun des services envisagés ne produit de notes vocales ou de photos à exploiter.
  - *Mêmes coûts qu'AI-NODE* : transformer voix ou image en texte demande une vraie reconnaissance, donc un
    modèle ou une API tierce, avec les mêmes questions de coût, de dépendance et de données envoyées dehors.
  - *Touche la persistance* : le modèle de données doit représenter des contenus non textuels (fichiers
    binaires), et le sujet exige d'en déclarer et vérifier la durée et le lieu de conservation, un sujet
    qui recoupe SEC-GDPR.
  - *Touche le moteur* : un format non supporté doit terminer le run dans un état documenté sans casser la
    chaîne, donc avant que notre sémantique d'échec soit fixée.
- **AI-REVIEW** : pas de modèle d'IA, mais un gros changement du moteur au mauvais moment.
  - *Nouvel état d'exécution* : un run peut être suspendu, approuvé, rejeté (distinct d'un échec) ou expiré
    après un délai configurable. C'est notre modèle de workflow et notre sémantique d'échec qu'il faut
    revoir, avant même qu'ils soient stabilisés.
  - *Survie au redémarrage* : l'état d'un run suspendu doit être persisté, ce qui impose la forme de
    l'exécution, déjà tranchée par ENG-ASYNC.
  - *Les trois parties touchées* : moteur, web (liste, édition de la valeur avant approbation, reprise de la
    chaîne) et mobile (liste des validations en attente), alors qu'on a écarté SEC-AUTH justement pour ne pas
    charger le mobile.
  - *Candidate à M2* : une fois ENG-ASYNC livrée, l'état d'exécution persistant existe déjà et AI-REVIEW
    devient beaucoup moins chère.
- **ENG-TEMPLATES** : 3 points pour une feature isolée, dont aucune autre ne profite. ENG-ASYNC occupe déjà la
  place du gros chantier de la sélection.
- **SEC-AUTH** : seule feature SEC qui ajoute du travail côté mobile (protection contre l'interception du code
  sur le login mobile). Le socle exige déjà un login fonctionnel ; l'effort sécurité va aux jetons (SEC-CRYPTO).
- **SEC-SSRF** : Won't *tant qu'aucun de nos services ne prend une URL fournie par l'utilisateur*. Si on ajoute
  une REAction « requête HTTP » ou des webhooks sortants, elle remonte. À revérifier quand les services seront
  choisis.
- **SEC-THREAT** : 3 points surtout de modélisation, de documentation et de démo. Avec SEC-CRYPTO et SEC-DEPS en
  Must (deux notes de preuve) et SEC-GDPR en Should, on préfère des protections concrètes à une chaîne
  d'attaque documentée.
- **SYS-K8S** : un deuxième système de déploiement en plus du Docker Compose exigé, et un cluster à faire
  tourner pendant la soutenance, sans rien apporter à l'utilisateur. On lui préfère SYS-HEALTH et SYS-BACKUP,
  qui fiabilisent le déploiement Compose qu'on livre de toute façon.
- **SYS-OBS** : le socle nous fait déjà garder l'historique des runs pour le mobile. Le reste (métriques au
  format d'un outil du marché, dashboard provisionné, vues web d'analyse) sert l'exploitant plutôt que
  l'utilisateur, pour 3 points.
- **SYS-RELEASE** : suppose un registre d'images et une cible de déploiement avec rollback automatique, donc une
  infrastructure qu'on n'a pas. On se limite au déploiement sans étape manuelle exigé par le socle à M3.

## 5. Contrôles

- [x] La case Won't n'est pas vide : 13 features, justifiées en section 4.
- [x] Points Must : 11 ; plus grosse Must : ENG-ASYNC (3) ; Must sans elle : 8 (doit rester ≥ 8, atteint pile).
- [x] Domaines couverts : Must ENG 6, SEC 3, SYS 2 ; sélection totale ENG 10, SEC 5, SYS 4 ; AI 0.
- [x] Chaque feature retenue a un responsable (section 2), et chacun des 4 membres en porte au moins une (section 3).
- [x] Chaque membre sait défendre chaque ligne « Pourquoi » à voix haute.
