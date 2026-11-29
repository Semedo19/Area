# WBS du projet — semaine M1 (23/11 → 30/11)

Exercice « Thirty tasks to move out » du bootstrap, refait sur le projet : du début du projet (lundi 23/11)
à la première échéance, M1 (lundi 30/11). Mêmes colonnes que `planning/moving-wbs.md`, chemin critique en gras.

## Hypothèses

- **Durée** = heures de travail effectif, pas le temps calendaire. Aucune tâche ne dépasse une demi-journée (4 h).
  Quand la tâche a déjà eu lieu, la durée est reconstituée à partir de l'historique git et des PR.
- L'attente de relecture des PR n'est pas comptée dans les durées (voir la comparaison en fin de document).
- **Tous** : les quatre membres travaillent sur la tâche, ensemble ou chacun de son côté.
- **Marge** : de combien d'heures de travail la tâche peut glisser sans retarder la fin du réseau
  (méthode du chemin critique, calculée sur les durées et les prédécesseurs). Marge 0 = chemin critique.

## Tâches

| # | Tâche | Durée | Prédécesseurs | Qui | Marge |
|---|---|---|---|---|---|
| **1** | **Lire le sujet : projet, catalogue des features, bootstrap** | **3 h** | **—** | **Tous** | **0** |
| 2 | Initialiser le dépôt : `.gitignore`, PDF du sujet, modèle de PR | 2 h | — | Orion | 2 h |
| 3 | Mettre en place le GitHub Project : champs, labels, milestones, issues du bootstrap | 2 h | 1 | Orion | 3 h |
| **4** | **Choisir les 4 technos back-end et une timebox commune (30 min)** | **1 h** | **1** | **Tous** | **0** |
| **5** | **Spikes back-end, un par membre (Rust, C#, Ruby, Go), avec `SPIKE.md`** | **2 h** | **2, 4** | **Tous** | **0** |
| 6 | `spikes/DISTANCE.md` | 3 h | 5 | Guillaume | 3 h |
| 7 | Matrice de décision : critères et poids figés, notation seule, mise en commun des écarts > 2 | 3 h | 5 | Tous | 1 h |
| 8 | `decision/RECOMMENDATION.md` (250 à 300 mots) | 2 h | 7 | à désigner | 1 h |
| 9 | Doc de sélection back-end | 3 h | 6, 8 | à désigner | 1 h |
| 10 | MoSCoW individuel des features | 3 h | 1 | Tous | 4 h |
| 11 | MoSCoW d'équipe | 3 h | 10 | Tous | 4 h |
| 12 | Un responsable par feature retenue | 1 h | 11 | Orion | 4 h |
| 13 | Une question d'architecture par membre | 1 h | 11 | Tous | 8 h |
| **14** | **PoC front : timebox et cible commune** | **1 h** | **5** | **Guillaume, Thiago** | **0** |
| **15** | **3 PoC web (React, Angular, Vue), avec `SPIKE.md`** | **4 h** | **14** | **Guillaume, Vue à désigner** | **0** |
| **16** | **3 PoC mobile (React Native, Flutter, Compose), avec `SPIKE.md`** | **4 h** | **14** | **Thiago, Compose à désigner** | **0** |
| **17** | **Doc de sélection front** | **3 h** | **15, 16** | **Guillaume, Thiago** | **0** |
| 18 | PoC persistance : timebox, langage du client, cible commune | 1 h | 4 | Lucas, Orion | 4 h |
| 19 | PoC PostgreSQL, avec `SPIKE.md` | 2 h | 18 | Lucas ou Orion | 4 h |
| 20 | PoC MariaDB, avec `SPIKE.md` | 2 h | 18 | Lucas ou Orion | 4 h |
| 21 | PoC MongoDB, avec `SPIKE.md` | 2 h | 18 | Lucas ou Orion | 4 h |
| 22 | Doc de sélection persistance | 3 h | 19, 20, 21 | Lucas, Orion | 4 h |
| 23 | ADR de stack : back, front, persistance (`docs/adr/`) | 3 h | 9, 17, 22 | Guillaume | 1 h |
| 24 | Gestion de versions : `vcs-choice.md` | 3 h | 3 | Lucas | 10 h |
| 25 | Outil de gestion de projet : `pm-tool-comparison.md` | 4 h | 3 | Lucas | 3 h |
| 26 | Kanban de la colocation : `board-before.md`, `board-after.md` | 3 h | 1 | Orion | 6 h |
| 27 | Méthode et board du projet : `board-project.md`, limites WIP reportées dans le Project | 2 h | 25, 26 | Orion | 3 h |
| 28 | WBS du déménagement : `moving-wbs.md` | 3 h | 1 | Tous | 9 h |
| 29 | WBS du projet : `project-wbs.md` (ce fichier) | 3 h | 28 | Orion | 9 h |
| **30** | **Découpage complet jusqu'à M3 dans le Project : tâches actionnables, planifiées, assignées, avec dépendances** | **4 h** | **8, 12, 17, 22, 27** | **Tous** | **0** |
| **31** | **Relecture croisée et contrôle du rendu M1** | **2 h** | **9, 13, 23, 24, 29, 30** | **Tous** | **0** |

Total : 31 tâches, 78 h de travail.

## Chemin critique

**1 → 4 → 5 → 14 → (15 ∥ 16) → 17 → 30 → 31, soit 20 h.**

Il passe par le choix du front. Le découpage complet (30) attend que les trois stacks soient choisies, et le front
est le plus long des trois choix : six PoC sur deux clients, puis un document. Les PoC web et mobile durent autant
l'un que l'autre, donc les deux sont critiques.

Juste à côté, avec 1 h de marge : 7 → 8 → 9 → 23 (matrice, recommandation, doc back-end, ADR).

## Les trois questions

**Quelle tâche peut glisser de deux jours sans décaler M1 ?**
Le chemin critique fait 20 h de travail, soit moins de trois journées, pour une semaine disponible : à l'échelle
du calendrier, n'importe quelle tâche peut glisser de deux jours, à condition qu'elle soit la seule à glisser. Dans le réseau seul, la plus grosse marge est celle de la gestion de versions
(24, 10 h) : elle ne débouche que sur la relecture finale (31). Viennent ensuite le WBS du déménagement et celui
du projet (28 et 29, 9 h), puis les questions d'architecture (13, 8 h).

**Quelle tâche décale tout dès une heure de retard ?**
Celles du chemin critique : 1, 4, 5, 14, 15, 16, 17, 30 et 31. La plus exposée est le PoC mobile (16) : il
commence par l'installation du SDK Android et d'un émulateur, et le spike Rust a déjà perdu la moitié de sa
timebox sur l'installation d'axum. Le découpage complet (30) est un entonnoir : les trois choix de stack, les
responsables et le board y arrivent, donc le moindre retard sur l'un d'eux se reporte dessus.

**Où deux tâches se disputent-elles la même personne le même jour ?**
En démarrant chaque tâche au plus tôt, plusieurs tâches tombent sur la même personne au même moment. Le coût
indiqué est celui du conflit pris seul :

- **Guillaume, juste après les spikes** : `DISTANCE.md` (6) et les PoC front (14, 15). C'est le conflit le plus
  cher : 14 et 15 n'ont aucune marge, et 6 a 3 h de marge pour 3 h de travail. Quel que soit
  l'ordre, la fin recule d'au moins 2 h, à moins que quelqu'un d'autre prenne l'une des tâches.
- **Orion, au tout début** : initialiser le dépôt (2) pendant la lecture du sujet (1). Le faire après coûte 1 h,
  parce que les spikes attendent le dépôt. Le faire avant retarde la lecture, qui est sur le chemin critique.
- **Les tâches « Tous » 7 et 11** : matrice et MoSCoW d'équipe démarrent au même moment. Matrice d'abord, et
  c'est gratuit (11 a 4 h de marge). MoSCoW d'abord, et la fin recule de 2 h.
- **Lucas** : gestion de versions (24) et outil de gestion de projet (25) démarrent ensemble. C'est gratuit dans
  les deux sens : 24 a 10 h de marge, et 25 en a 3, autant que la durée de 24.
- **Orion, juste après la lecture du sujet** : GitHub Project (3), kanban de la colocation (26), cadrage des PoC
  persistance (18) et WBS du déménagement (28). Les marges de 26 et 28 suffisent pour les faire passer après 3
  et 18.
- **Lucas et Orion sur la persistance** : trois PoC (19 à 21) pour deux personnes, donc l'un des deux en
  enchaîne deux, ce qui consomme la moitié de la marge de la chaîne.

## Comparaison avec le WBS du déménagement

- **Ce qui tient le chemin.** Pour le déménagement, ce sont des dates fixées de l'extérieur : remise des clés,
  camion loué pour un jour, heure de rendez-vous avec les amis. Pour le projet, il n'y a qu'une date fixe (M1),
  et le chemin est tenu par des **décisions** : tant qu'une stack n'est pas choisie, le découpage ne peut pas
  être complet.
- **Les durées.** On sait à peu près combien de temps prend un carton. Sur le projet, les durées de la moitié
  des tâches sont des timebox qu'on fixe nous-mêmes (spikes, PoC), les autres sont devinées.
- **Les tâches à plusieurs.** Les amis viennent un jour fixé, pour une seule tâche : remplir le camion. Sur le
  projet, dix tâches demandent les quatre membres (« Tous »), et elles tombent au milieu des chaînes de chacun.
  C'est de là que viennent la plupart des conflits de personnes.
- **Ce qui manque au tableau.** L'attente de relecture des PR n'est dans aucune durée, mais elle prend du
  calendrier : entre l'ouverture et le merge, la médiane est de 4 h 40 sur les PR mergées (#9 à #27), 23 h pour
  #13 et 43 h pour #27. Dans un déménagement, personne n'attend de validation pour fermer un carton.
