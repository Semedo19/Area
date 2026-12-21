# Gestion de versions : pourquoi git

Livrable M1 : « les outils choisis par l'équipe », avec des choix « professionnellement justifiés » (`area-project.pdf`, jalon M1).

Ce document sépare ce qui nous est **imposé** de ce que nous **choisissons**. Un choix imposé ne se justifie pas par des critères, il se constate.

## Trois niveaux à ne pas confondre

| Niveau | Question | Statut |
|---|---|---|
| Système de gestion de versions | Quel outil enregistre l'historique ? | git, **imposé de fait** par la forge fournie |
| Forge | Où vit le dépôt partagé, avec revue, CI et suivi ? | GitHub, **imposé** par l'école |
| Usage | Comment s'en sert-on à quatre ? | **choisi** par l'équipe, en partie fixé (voir plus bas) |

## Contraintes imposées

- L'école fournit le dépôt sur GitHub, dans l'organisation `EpitechPGE3-2026`. Le rendu est évalué sur ce dépôt.
- GitHub n'héberge que des dépôts git. Choisir un autre système de versions voudrait dire tenir un second dépôt à côté de celui qui est évalué.

La vraie marge de choix se situe donc sur l'**usage**. Comparer git aux alternatives reste utile pour une autre raison : savoir ce qu'on aurait perdu ou gagné, et pouvoir en parler en soutenance.

## Critères

| Critère | Ce qu'on regarde |
|---|---|
| Contrainte de l'école | Compatible avec le dépôt GitHub fourni et évalué |
| Intégration | CI sur chaque PR (exigée dès M2), outil de gestion de projet, revue de code |
| Travail en parallèle à quatre | Branches légères, worktrees, merge et rebase |
| Modèle distribué ou centralisé | Travail hors ligne, pas de point unique de panne |
| Fichiers binaires | APK, images : faut-il un mécanisme dédié ? |
| Sécurité | Protection de `main`, revue obligatoire, commits signés, détection de secrets |
| Maîtrise dans l'équipe | Ce que les quatre membres savent déjà faire |

## Alternatives au système de versions

| | git | Mercurial | Subversion | Perforce (Helix Core) | Jujutsu |
|---|---|---|---|---|---|
| Modèle | distribué | distribué | centralisé | centralisé | distribué, s'appuie sur un dépôt git |
| Compatible avec le dépôt GitHub fourni | oui | non (dépôt séparé) | non | non | **oui** |
| Branches | légères, locales | légères (bookmarks) | copies de dossiers sur le serveur | streams sur le serveur | légères |
| Hors ligne | commit, branche, historique | idem | lecture seule, pas de commit | pas de commit | idem git |
| Binaires volumineux | faible sans Git LFS | faible | bon | très bon, verrouillage de fichiers | comme git |
| Écosystème (forges, CI, outils) | dominant | réduit : Bitbucket l'a abandonné en 2020 | en recul | industrie du jeu vidéo, licence propriétaire | jeune, versions encore 0.x |

Alternatives écartées **pour ce projet** :

- **Subversion** : le modèle centralisé interdit de commiter hors ligne, et les branches sont des copies côté serveur. Pour quatre personnes qui travaillent en parallèle sur des branches courtes, c'est plus lourd sans rien apporter. Son point fort, la gestion des gros binaires, ne nous concerne pas (voir plus bas).
- **Mercurial** : sur le fond, il est très proche de git, avec une interface en ligne de commande souvent jugée plus cohérente. Il imposerait un dépôt hors de GitHub, donc hors de l'évaluation, et son écosystème d'hébergement s'est fortement réduit.
- **Perforce** : il sert à gérer des dépôts énormes, pleins de binaires, avec verrouillage de fichiers. Ce n'est pas notre besoin, et sa licence est propriétaire.
- **Jujutsu** : ce n'est pas vraiment une alternative, puisqu'il lit et écrit un dépôt git. Un membre peut l'utiliser seul sans rien changer pour les autres. On ne l'impose pas à l'équipe : l'outil est encore jeune et en version 0.x, et le savoir-faire commun est sur git.

## Alternatives de forge

| | GitHub | GitLab | Bitbucket | Forgejo / Gitea |
|---|---|---|---|---|
| Imposé par l'école | oui | non | non | non |
| CI intégrée | GitHub Actions | GitLab CI | Bitbucket Pipelines | Forgejo Actions (proche de GitHub Actions) |
| Suivi de projet | Issues, Projects, Milestones | Issues, Boards, Milestones | via Jira | Issues, Projects basiques |
| Auto-hébergement | non | possible | non | oui, c'est son principe |

GitHub n'est pas un choix de notre part. On en dépend pourtant : GitHub Project, l'outil de gestion de projet, n'existe qu'avec cette forge, et la CI du M2 passera par GitHub Actions.

## Usage choisi par l'équipe

Ce qui est fixé dans nos conventions et appliqué sur ce dépôt :

- **Branches** : jamais de commit direct sur `main`. Une tâche = une branche nommée `<type>/<slug>` (par exemple `docs/vcs`).
- **Commits** : Conventional Commits en anglais, `type(zone): description`. Un commit = un changement cohérent qui compile.
- **Pull requests** : petites, une seule préoccupation, rattachées à une issue, avec un modèle de description (`.github/pull_request_template.md`). Relue et approuvée par un autre membre que l'auteur avant le merge.
- **Rebase** sur `origin/main` avant de demander la revue. `git push --force-with-lease` uniquement sur sa propre branche.
- **Worktrees** : un par session de travail quand plusieurs tâches avancent en parallèle sur une même machine.
- **Labels** `type:*` et `zone:*`, milestones par jalon.
- **Stratégie de merge** : merge commit (voir plus bas).
- **Langue** : documentation en français, code en anglais (voir plus bas).
- **Protection de `main`** : ruleset `protect-main`, revue approuvée et CI verte obligatoires (voir plus bas).
- **Commits signés** : optionnels.

## Stratégie de merge : merge commit

Décidé en équipe le 07/12/2026 (issue #16).

| | Merge commit | Squash | Rebase |
|---|---|---|---|
| Commits de la branche sur `main` | tous, tels quels | un seul, titré par la PR | tous, réécrits |
| Trace de la PR dans git | le commit de merge | le commit unique | aucune |
| Historique | non linéaire, lisible avec `--first-parent` | linéaire | linéaire |
| Commits de `main` testés par la CI | les commits de merge seulement | tous | le dernier de chaque PR seulement |
| Branche partie d'une branche encore en revue | se remet sur `main` sans manœuvre | `git rebase --onto` après le squash | rebase sur `main` |
| Nettoyage de la branche avant merge | à la charge de l'auteur | inutile | à la charge de l'auteur |

Pourquoi le merge commit :

- **C'est la pratique en place.** Les 37 PR mergées dans `main` au 07/12 l'ont toutes été par merge commit, et les commits des branches sont déjà propres : Conventional Commits, un changement par commit. Rien à changer ni à réapprendre.
- **Chaque commit garde sa zone.** Une PR qui ajoute un ADR et le rapport du POC qui le prouve garde un commit `docs(docs)` et un commit `docs(spikes)` (par exemple #144). Un squash les fondrait en un seul message.
- **Nos tâches s'enchaînent** (`planning/board-project.md`). Une branche partie d'une branche encore en revue se remet sur `main` sans `rebase --onto`, puisque les commits mergés gardent leur identifiant.

Alternatives écartées pour ce projet :

- **Squash** : son intérêt principal est de dispenser l'auteur de nettoyer sa branche, et nos commits sont déjà propres. Il ferait perdre la zone de chaque commit et compliquerait les branches dépendantes.
- **Rebase** : historique linéaire, mais la PR ne laisse aucune trace dans git. On perd le moyen le plus simple de retrouver une PR ou de l'annuler d'un seul commit.

Ce qui en découle :

- Chaque commit de la branche arrive sur `main` : il compile, suit Conventional Commits et ne porte qu'un changement. Avant de demander la revue, l'auteur regroupe ses commits de travail (`wip`, `fix typo`) sur sa propre branche.
- Après la revue, les corrections arrivent en commits explicites (`docs(docs): address review on ADR 0010`) plutôt qu'en réécriture.
- Celui qui merge choisit « Create a merge commit ». Le dépôt autorise encore squash et rebase (voir l'inconvénient 5).
- Commandes utiles :
  - lire `main` PR par PR : `git log --first-parent main` ;
  - chercher la PR qui a introduit une régression : `git bisect start --first-parent` ;
  - annuler une PR : `git revert -m 1 <commit de merge>`.

## Langue : documentation en français, code en anglais

Décidé en équipe le 07/12/2026 (issue #16). Le sujet n'impose aucune langue.

| En français | En anglais |
|---|---|
| `README.md`, `HOWTOCONTRIBUTE.md` | identifiants : variables, types, endpoints, clés JSON |
| `docs/` : ADR, architecture, features, sécurité, accessibilité | commentaires de code |
| `planning/`, `decision/`, rapports de `spikes/` | messages de commit, titres de PR, noms de branches |
| descriptions de PR, issues | descriptions du contrat OpenAPI (`contracts/`) |
| | messages de log |

Les chaînes d'interface ne sont pas concernées. Elles passent par les fichiers de traduction, dans au moins deux langues, comme l'exige le sujet.

Pourquoi :

- **C'est l'existant.** README, les 11 ADR, `planning/`, `decision/` et les rapports de spike sont en français ; commits, branches et identifiants sont en anglais. Rien à traduire avant le M2.
- **Chaque membre doit pouvoir défendre chaque document en soutenance.** On écrit la documentation dans la langue de l'équipe.
- **Le code suit son écosystème.** Bibliothèques, outils et messages d'erreur sont en anglais, comme les termes du glossaire (`Service`, `Action`, `REAction`, `Workflow`).

Alternatives écartées pour ce projet :

- **Tout en anglais** : il faudrait traduire les 11 ADR, `planning/` et `decision/` avant le M2, pour les défendre ensuite en français.
- **Tout en français** : un fichier source mêlerait des commentaires en français et des identifiants en anglais.

## Protection de `main`

Le ruleset `protect-main` est actif sur la branche par défaut depuis le 03/12/2026 :

| Règle | Effet |
|---|---|
| Pull request obligatoire, 1 approbation | aucun push direct sur `main`, et l'auteur ne peut pas approuver sa propre PR |
| Approbation annulée à chaque nouveau push | un changement poussé après la revue doit être relu |
| Push forcé interdit | l'historique de `main` ne se réécrit pas |
| Suppression interdite | `main` ne peut pas être supprimée |
| 6 checks CI obligatoires (#77), ajoutés au ruleset juste après le merge de #274 | une PR dont la CI échoue ne peut pas être mergée |

Décidé en équipe le 07/12/2026 (issue #16) : on garde ce ruleset tel quel. Seul ajout prévu, les checks CI obligatoires dès que la CI de chaque zone existe : #77, après #35, #55 et #65.

Envisagés le 07/12 et non retenus :

- n'autoriser que le merge commit, dans le ruleset et les réglages du dépôt ;
- bloquer le merge tant qu'un fil de revue reste ouvert ;
- supprimer la branche distante après le merge ;
- exiger que la PR contienne le dernier `main` avant le merge.

Le ruleset et les réglages du dépôt ne se modifient qu'avec les droits d'administration, que seul le propriétaire du dépôt détient.

### Les checks CI obligatoires

Une fois #274 mergée, le ruleset exige un seul check par workflow de CI, émis par l'application GitHub Actions : `Server: CI`, `Web: CI`, `Mobile: CI`, `Contracts: CI`, `Fresh clone: CI` et `Secrets: CI`. Chacun est le dernier job de son workflow (`result`). Il attend tous les autres jobs et échoue si l'un d'eux a échoué ou a été annulé. Un job sauté compte comme réussi.

**Pourquoi pas de filtre `paths`.** Un check obligatoire attend le résultat d'un job. Quand un filtre `paths` dans `on:` empêche le workflow de démarrer, ce résultat n'arrive jamais : le check reste en « Expected — Waiting for status to be reported » et la PR ne peut pas être mergée. Une PR de doc serait bloquée par toutes les CI de zone, et aucune PR ne touche toutes les zones à la fois. Le problème a été soulevé par Orion et Lucas dans #77, en revue de la CI mobile (#153).

Chaque workflow démarre donc sur toutes les PR et sur chaque push vers `main`. Son premier job, `changes`, lance `.github/scripts/changed.sh`. Sur une PR, le script liste les fichiers modifiés et dit si le workflow a du travail. Les autres jobs portent un `if:` et sont sautés sinon.

**Sur `main`, tout tourne.** Un push vers `main` lance tous les jobs de chaque workflow, sans détection. Le miroir vers le dépôt de rendu attend que les derniers runs des six CI de `main` soient verts, et qu'ils portent sur le commit qu'il envoie : ce qui part au rendu a passé tout ce qu'une PR doit passer (proposé par Orion en revue de #274). `Secrets scan` compte le plus, parce qu'un secret parti au rendu ne s'effacerait plus de son historique (SYS-SECRETS, demandé par Lucas). `Fresh clone` est la seule CI qui démarre tout le produit, migrations comprises. Le commit doit être le bon : sinon, un merge dont la CI n'a pas encore été créée partirait sur le vert du commit précédent. Avec la détection, une CI sautée serait verte sans rien tester : un merge A qui casse le mobile, suivi d'un merge B qui ne touche que la doc, partirait au rendu. Et comme GitHub ne garde qu'un run en attente par groupe de `concurrency`, un merge de doc pourrait remplacer le run en attente d'un merge mobile, qui ne serait alors jamais testé. Quand chaque run de `main` teste tout, le dernier couvre aussi ceux qu'il a remplacés. Signalé par Orion en revue de #274.

`Secrets scan` n'a pas de job `changes` : il analyse tout l'historique à chaque contribution, puisqu'un secret peut arriver dans n'importe quel fichier.

| | Retenu : `changes` + `result` par workflow | `changes` seul, chaque job obligatoire | Un seul workflow pour toute la CI | Aucun filtre |
|---|---|---|---|---|
| PR qui ne touche pas la zone | deux jobs de quelques secondes | un job de quelques secondes | deux jobs de quelques secondes | toute la CI de la zone (≈ 6 min pour l'APK) |
| Ajouter un job | l'ajouter aux `needs:` de `result`, ruleset inchangé | ajouter son check au ruleset | l'ajouter aux `needs:` du job final | ajouter son check au ruleset |
| Conflits entre zones | un fichier par zone | un fichier par zone | un fichier commun à toutes les zones | un fichier par zone |

**Le piège de `if: always()`.** Sans lui, un job qui échoue fait sauter `result`, et un job sauté compte comme réussi : la PR rouge deviendrait mergeable. Avec `always()`, `result` tourne dans tous les cas.

**Le script de détection se teste avec tout le reste.** Chaque `PATHS` liste aussi `.github/scripts/changed.sh` : une PR qui le modifie lance toutes les CI en entier. Sinon, un script cassé qui répondrait toujours « rien à faire » laisserait tous les checks verts. Pour la même raison, une expression `PATHS` invalide fait échouer le job au lieu de répondre « rien à faire », et un fichier déplacé hors d'une zone compte pour la zone qu'il quitte (`git diff --no-renames`).

**Un job oublié dans les `needs:` de `result` bloque la PR.** Ce job ne serait plus obligatoire : il pourrait échouer sans empêcher le merge. `.github/scripts/check-result-needs.sh` vérifie, pour chaque workflow lancé par une PR, qu'il a un job `result` en `if: always()` et que tous ses autres jobs sont dans les `needs:` de `result`. Il tourne en premier dans chaque workflow : première étape du job `changes`, ou job `required` dans `Secrets scan`, que tous les autres jobs attendent. S'il échoue, le reste du workflow est sauté et `result` échoue. Il ne voit pas le ruleset : un nouveau workflow de CI doit toujours y être ajouté à la main.

**Conséquences acceptées** :

- chaque PR lance les six workflows, même sans travail : deux jobs de quelques secondes par workflow, sur des runners gratuits pour ce dépôt, qui est public ;
- chaque merge lance toutes les CI en entier sur `main`, et le miroir attend le build de l'APK (environ 5 min) avant de partir ;
- avec six CI à attendre au lieu de deux, le miroir a plus de raisons d'être bloqué : un scan des secrets, un lint du contrat ou un démarrage de la stack en échec retient aussi le code des autres zones ;
- le dépôt de rendu, privé, exécute aussi ces workflows à chaque miroir, et ses minutes ne sont pas gratuites. Ses jobs ne démarrent déjà plus, pour un problème de facturation ou de limite de dépenses : à traiter dans une tâche à part ;
- la liste des fichiers de chaque zone vit dans une expression régulière (`PATHS` du job `changes`), plus longue à relire que `paths:` ;
- la vérification des `needs:` tourne six fois par PR, une par workflow, pour le même résultat, et retarde de quelques secondes le scan des secrets ;
- elle lit les workflows avec `yq`, installé sur les runners GitHub mais pas figé par nous : une nouvelle version de l'image peut le changer.

L'option « exiger que la PR contienne le dernier `main` » reste désactivée, comme décidé le 07/12 (voir plus haut).

## Binaires : pas de Git LFS

L'APK et les images Docker sont des **produits du build**, pas des sources. On ne les versionne pas :

- l'APK est produit par Docker Compose ;
- s'il est publié, c'est comme artefact de release ou de CI, pas comme fichier du dépôt.

Les seuls binaires versionnés sont les PDF du sujet et, plus tard, quelques images d'interface : leur volume ne justifie pas Git LFS. On réexaminera ce point si un dossier d'assets dépasse quelques dizaines de mégaoctets.

## Maîtrise dans l'équipe

Les quatre membres commitent déjà sur ce dépôt, et le cycle branche → PR → revue → merge tourne depuis le début du projet (7 PR mergées au 27/11/2026). git ne nous coûte donc rien à prendre en main.

Le rebase, la résolution de conflits et l'usage de `--force-with-lease` sont moins homogènes d'un membre à l'autre (voir l'inconvénient 1).

## Inconvénients acceptés

1. **Le rebase et la réécriture d'historique sont piégeux.** Un `push --force` mal placé efface le travail d'un autre membre.
   On vit avec ainsi :
   - `--force-with-lease`, et seulement sur sa propre branche ;
   - jamais sur `main`, où le ruleset `protect-main` l'interdit ;
   - en cas d'erreur, le reflog local et la copie distante de chacun permettent de retrouver les commits.
2. **Dépendance à GitHub.** L'historique git est portable : un `git clone --mirror` suffit pour le déplacer. Les issues, les discussions de PR, le Project et la CI ne le sont pas.
   On l'accepte parce que la forge est imposée. Les décisions importantes vivent dans le dépôt (ADR, `planning/`, `decision/`) et pas seulement dans les commentaires de PR.
3. **git gère mal les gros binaires.** On l'accepte en ne versionnant pas les artefacts de build (voir plus haut).
4. **Un secret commité reste dans l'historique**, même après sa suppression du fichier.
   On l'évite en amont : secrets uniquement par variables d'environnement, `.env` non versionné, `.env.example` avec des valeurs factices. Un scan de l'historique est à ajouter à la CI (voir SYS-SECRETS dans le MoSCoW).
   Si une fuite se produit malgré tout, on révoque le secret : réécrire l'historique ne suffit pas, le secret a déjà été publié.
5. **La propreté de `main` dépend de chaque auteur et de celui qui merge.** Avec le merge commit, un commit `wip` poussé tel quel reste dans l'historique pour toujours. Le dépôt autorise encore squash et rebase : un clic sur le mauvais bouton rompt la convention, sans retour possible puisque le push forcé est interdit sur `main`.
   On vit avec ainsi :
   - le relecteur lit la liste des commits de la PR avant d'approuver, et demande de regrouper les commits de travail ;
   - celui qui merge vérifie que le bouton indique « Create a merge commit » ;
   - le nettoyage passe par un rebase interactif, que tout le monde ne maîtrise pas (inconvénient 1). Faute de mieux, un commit de correction explicite vaut mieux qu'une réécriture ratée.
6. **Historique non linéaire, commits intermédiaires non testés.** Sans option, `git log` mêle les commits de toutes les branches, et la CI ne teste que l'état final de chaque PR.
   On lit et on cherche les régressions avec `--first-parent`, qui ne parcourt que les commits de merge.
7. **Documentation en français.** Un lecteur hors de l'école ne lit ni le README ni les ADR sans traduction, et un ADR en français cite des identifiants et des commits en anglais.
   On l'accepte : le dépôt sert d'abord à l'équipe et à l'évaluation.

## Décision

**git** comme système de gestion de versions et **GitHub** comme forge : les deux sont imposés par le dépôt fourni, et aucune alternative ne justifierait un second dépôt.

Notre vraie décision porte sur l'**usage** décrit plus haut. Le 07/12/2026, l'équipe a retenu le merge commit, la documentation en français avec le code en anglais, et le ruleset `protect-main` actuel complété par les checks CI de #77 (un par workflow de CI, voir « Les checks CI obligatoires »).

Ces choix seront revus si l'école autorise un autre hébergement, ou si un besoin de gros binaires versionnés apparaît.
