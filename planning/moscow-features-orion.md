# MoSCoW des features — version individuelle (Orion)

Tri individuel, fait seul avant la mise en commun de l'équipe.
Source : `docs/subject/project/area-additional_features.pdf` (critères) et `area-project.pdf` (catégories, seuils).

## 1. Ce que veut dire chaque case pour moi

Rappels du sujet : D ≥ 2M = 8 ; une feature incomplète compte 0 ; la sélection est
annoncée à M1 (30/11) et modifiable une seule fois, à M2 (14/12), puis gelée.

| Case | Ma définition |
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

| ID | Diff. | Coût réel, dépendances, recoupements | Case | Pourquoi (1 ligne) |
|---|---|---|---|---|
| AI-EVAL | 2 | **Exige AI-NODE** (5 points à eux deux). Jeu étiqueté ≥ 15 exemples, métrique rejouable, 2 mesures datées. | Won't | → section 4 |
| AI-GUARD | 2 | Sans AI-NODE. Corpus ≥ 20 attaques, retrait de données perso puis restitution octet pour octet, journal des blocages. | Won't | → section 4 |
| AI-MULTIMODAL | 2 | Sans AI-NODE. Nœud audio/image → texte, limites de taille et de durée, format non supporté refusé sans casser la chaîne. | Won't | → section 4 |
| AI-NODE | 3 | Abstraction modèle réel + déterministe, quotas et timeout, cache, dry run, 2 cas d'usage. Clé d'API d'un fournisseur : coût, et service tiers pendant la démo. | Won't | → section 4 |
| AI-PROMPT | 1 | Sans AI-NODE. Prompts versionnés hors du code, rollback par configuration, comparaison de 2 versions sur ≥ 10 entrées. | Won't | → section 4 |
| AI-REVIEW | 2 | Sans modèle. Run suspendu qui survit à un redémarrage, liste web + mobile, expiration configurable. Touche moteur, web et mobile. | Won't | → section 4 |
| ENG-ADMIN | 2 | Rôle admin, désactivation d'utilisateurs et de services, audit des actions. Écrans web en plus. | **Should** | Ajoute une nouvelle partie au produit, avec ses écrans. Profite de SEC-CRYPTO, mais aucune Must n'en dépend. |
| ENG-ADR | 1 | Recoupe les ADR déjà prévus à M1. ≥ 3 ADR dont un sur le moteur ; n'importe quel membre doit décrire le produit sous une option rejetée. | **Must** | Les ADR sont déjà dus pour M1 ; le travail en plus est de savoir défendre les options rejetées. |
| ENG-ASYNC | 3 | Broker ou file existante + worker séparé, arrêtable sans perte. Recoupe la décision « exécution des hooks », encore ouverte. Un service de plus dans le compose. | Won't | → section 4 |
| ENG-EXT | 2 | Recoupe le socle (about.json, abstractions, HOWTOCONTRIBUTE). Discipline git : le commit du dernier nœud ne touche que ce nœud et son enregistrement. Ajout d'un nœud en direct en soutenance. | **Must** | Recoupe le socle, et rend bon marché l'ajout de services et d'Actions/REActions (voir le périmètre facultatif plus bas). |
| ENG-RETRY | 2 | Sans broker. Retry borné à délais croissants, idempotence des REActions à effet de bord, dead letter + rejeu. | Won't | → section 4 |
| ENG-TEMPLATES | 3 | Export/import d'AREA sans jetons, rattachement aux subscriptions de l'importeur, rejet des fichiers altérés, format versionné. | **Could** | La plus grosse de ma sélection, et isolée : aucune autre feature n'en profite. |
| SEC-AUTH | 2 | Allow list de redirections, rejet des callbacks rejoués, protection contre l'interception du code **aussi sur mobile**, rate limit et journal. | **Should** | Durcit un login que le socle exige, mais c'est la seule qui ajoute du travail côté mobile. Échangée avec SEC-GDPR pour alléger le mobile. |
| SEC-CRYPTO | 2 | Jetons tiers (stockés de toute façon par le socle) chiffrés avec un chiffrement authentifié, clé hors dépôt et hors BDD, rotation documentée, altération détectée. | **Must** | Les jetons tiers sont la donnée la plus sensible et le socle les stocke de toute façon. Rend presque gratuit le critère « jetons » de SYS-BACKUP. |
| SEC-DEPS | 1 | Scan automatique sur serveur + 2 clients, seuil bloquant. S'appuie sur la CI exigée à M2. | **Must** | Se branche sur la CI exigée à M2. |
| SEC-GDPR | 2 | Inventaire des données, export, suppression complète avec révocation des jetons, rétention appliquée, sort des backups documenté. | **Must** | S'appuie sur SEC-CRYPTO (jetons) et SYS-BACKUP. Attention : avec SYS-BACKUP, il faut documenter ce que devient un compte supprimé dans les backups. |
| SEC-SSRF | 2 | N'a de sens que si un utilisateur fournit une URL (REAction requête HTTP, webhook…). Plages privées, résolution DNS changeante, redirections, timeout et taille max. | Won't | → section 4 |
| SEC-THREAT | 3 | Modèle de menace + chaîne d'attaque rejouée en direct avec preuves + ≥ 2 indicateurs de détection implémentés. Beaucoup de doc et de démo. | Won't | → section 4 |
| SYS-BACKUP | 2 | Backups planifiés hors du conteneur BDD, restauration en une commande, perte maximale chiffrée, jetons protégés dans les backups. | **Must** | Forme un groupe avec SEC-CRYPTO et SEC-GDPR autour des données des utilisateurs. |
| SYS-HEALTH | 1 | Endpoint de santé par dépendance (BDD, OIDC, hooks), réponse en moins d'1 s même si une dépendance est injoignable. | **Must** | Petite, et se greffe sur le Docker Compose exigé. |
| SYS-K8S | 3 | Manifests complets, cluster pendant la soutenance, plusieurs réplicas, diagnostic en ligne de commande. S'ajoute au Docker Compose exigé, ne le remplace pas. | Won't | → section 4 |
| SYS-OBS | 3 | Recoupe le socle (le mobile doit montrer ce que les workflows ont fait). Records de run immuables, métriques lisibles par un outil du marché, dashboard provisionné, vues web. | Won't | → section 4 |
| SYS-RELEASE | 2 | Images taguées dans un registre, release auto avec APK + changelog, rollback auto, redéploiement d'une ancienne version. Prolonge le « déploiement sans étape manuelle » de M3. | Won't | → section 4 |
| SYS-SECRETS | 1 | Recoupe le socle (`.env.example`, aucun secret dans les logs). Scan de l'historique propre, un clone frais démarre. | **Must** | Recoupe les règles de sécurité de base qu'on applique de toute façon. |

Périmètre facultatif du socle (le reste du socle n'est pas négociable) :

| Élément | Case | Pourquoi |
|---|---|---|
| Client iOS (bonus du sujet) | Won't| Pas du tout prioritaire et demanderai trop de travail.|
| Plus de 5 services / plus de 10 Actions + REActions | Should | Le but est de faciliter le plus possible la création de services et d'Actions/REActions donc ça demanderai théoriquement pas trop de travail. |
| Une 3e langue | Could | Si on intègre bien la traduction, ça devrait être assez facile de faire une troisième langue. |

## 3. Répartition de l'effort

Les pourcentages portent sur l'effort du **catalogue** seulement, le socle obligatoire est à part.
L'effort est estimé d'après la difficulté du sujet (1, 2, 3), qui inclut tests et documentation.

| Case | Part visée | Points (part réelle sur 19) | Justification |
|---|---|---|---|
| Must | 60 % | 12 (63 %) | Ce qu'on promet. Les 40 % restants sont ce qu'on peut sacrifier pour sauver les Must quand une estimation casse. |
| Should | 25 % | 4 (21 %) | Coupée en second : absorbe une deuxième mauvaise semaine, ou une Must qui coûte le double de prévu. Plus que le repère de 20 % parce qu'une Should est une feature qu'on veut faire. |
| Could | 15 % | 3 (16 %) | Coupée en premier, sans regret. 15 % ≈ une semaine sur les sept qui restent : absorbe à elle seule une mauvaise semaine sans toucher aux Should. |

**Pourquoi 60 % et pas plus.** Nos estimations seront optimistes :
- si la stack retenue vient des spikes, personne dans l'équipe n'a déjà livré avec (mon spike Rust : 15 min perdues sur la seule installation d'axum) ;
- il reste environ 7 semaines entre M1 (30/11) et M3 (18/01), avec les fêtes au milieu ;
- les services tiers (OAuth, API) peuvent nous bloquer sans que ce soit de notre fait.

Le sujet le dit : un plan où tout est Must ne peut pas absorber une seule mauvaise semaine.

**Deux protections distinctes.** La marge par scénario (section 1) protège le seuil D ≥ 8 si une Must échoue.
Les 40 % hors Must protègent le calendrier, pour qu'on ait le temps de finir les Must.

**Ordre de sacrifice.** Could d'abord, puis Should, jamais Must. M2 (14/12) étant la dernière révision possible
de la sélection, une Could pas commencée à M2 sort de la sélection à ce moment-là.

**Approximation assumée.** Je raisonne en semaines alors que les pourcentages portent sur l'effort du
catalogue, qui partage ce temps avec le socle. Ça donne un ordre de grandeur, pas un planning.

## 4. Won't this time — à annoncer à l'équipe

Pour chaque élément : pourquoi pas cette fois. Format : « raison concrète ; on lui préfère X, qui… ».
Les features qui partagent la même raison peuvent être regroupées.

- **AI-NODE, AI-EVAL, AI-PROMPT, AI-GUARD** : pas de modèle de langage dans notre produit. AI-NODE coûte
  3 points, une clé d'API chez un fournisseur (coût possible) et fait dépendre la démo d'un tiers. Sans lui,
  AI-EVAL est impossible, et AI-PROMPT comme AI-GUARD protègent des échanges avec un modèle qu'on n'a pas : leurs
  critères se démontrent sur une implémentation factice, mais sans besoin réel derrière. On préfère protéger
  les données qu'on stocke vraiment (SEC-CRYPTO, SEC-GDPR).
- **AI-MULTIMODAL** : transformer voix ou image en texte n'a de valeur qu'avec une vraie reconnaissance, donc
  un modèle ou une API tierce. Elle impose aussi de représenter des données non textuelles dans le modèle de
  données, pour un cas d'usage qu'aucun de nos services ne demande.
- **AI-REVIEW** : ajoute du travail mobile (liste des validations en attente), alors qu'on a sorti SEC-AUTH des
  Must justement pour alléger le mobile. Un run suspendu qui survit à un redémarrage impose aussi de
  persister l'état d'exécution, avant même que notre modèle de workflow soit stabilisé.
- **ENG-ASYNC** : 3 points pour un broker et un worker séparé, que le volume d'une démo ne justifie pas. Le
  socle exige seulement des hooks autonomes, et la façon de les exécuter est encore une décision ouverte :
  s'engager sur ENG-ASYNC trancherait cet ADR avant qu'on l'ait écrit.
- **ENG-RETRY** : dépend de la sémantique d'échec d'un nœud, une question du socle qu'on n'a pas encore tranchée.
  On la règle d'abord par ADR, sans s'engager sur le retry, l'idempotence et la dead letter. Première candidate
  au retour à M2 si une Must casse.
- **SEC-SSRF** : Won't *tant qu'aucun de nos services ne prend une URL fournie par l'utilisateur*. Si on ajoute
  une REAction « requête HTTP » ou des webhooks sortants, elle remonte. À revérifier quand les services seront
  choisis.
- **SEC-THREAT** : 3 points surtout de modélisation, de documentation et de démo. Avec SEC-CRYPTO, SEC-DEPS et
  SEC-GDPR en Must (trois notes de preuve) et SEC-AUTH en Should, on préfère des protections concrètes à une
  chaîne d'attaque documentée.
- **SYS-K8S** : un deuxième système de déploiement en plus du Docker Compose exigé, et un cluster à faire
  tourner pendant la soutenance, sans rien apporter à l'utilisateur. On lui préfère SYS-BACKUP et SYS-HEALTH,
  qui fiabilisent le déploiement Compose qu'on livre de toute façon.
- **SYS-OBS** : le socle nous fait déjà garder l'historique des runs pour le mobile. Le reste (métriques au
  format d'un outil du marché, dashboard provisionné, vues web d'analyse) sert l'exploitant plutôt que
  l'utilisateur, pour 3 points.
- **SYS-RELEASE** : suppose un registre d'images et une cible de déploiement avec rollback automatique, donc une
  infrastructure qu'on n'a pas. On se limite au déploiement sans étape manuelle exigé par le socle à M3.

## 5. Contrôles avant la mise en commun

- [x] La case Won't n'est pas vide : 13 features, justifiées en section 4.
- [x] Points Must : 12 ; plus grosse Must : 2 ; Must sans elle : 10 (doit rester ≥ 8).
- [x] Domaines couverts : Must ENG 3, SEC 5, SYS 4 ; sélection totale ENG 8, SEC 7, SYS 4 ; AI 0. Le sujet conseille de choisir contre nos faiblesses, et si possible sur plusieurs domaines.
- [x] Chacun des 4 membres pourrait porter au moins une feature (le sujet demande une répartition équitable).
- [x] Je sais défendre chaque ligne « Pourquoi » à voix haute.
