# Outil de gestion de projet : GitHub Project, Jira, Trello

Livrable M1 : « la méthode de gestion de projet et les outils choisis par l'équipe », avec des choix « professionnellement justifiés » (`area-project.pdf`, jalon M1).

Un GitHub Project tourne déjà pour l'équipe. Le bootstrap met justement en garde contre le choix par défaut de l'outil sur lequel on a déjà un compte. L'étude est donc construite pour pouvoir conclure à un changement d'outil :

- les critères et leurs poids sont fixés **avant** toute note ;
- chaque note renvoie à une source ou à un essai ;
- on regarde en fin de document si le résultat tient sans le critère « déjà en place ».

Toutes les pages ont été consultées le **27/11/2026**. Les tarifs et les limites des offres gratuites changent souvent.

## Critères et poids

Fixés avant l'évaluation. Poids : 3 = déterminant, 2 = important, 1 = secondaire.

| # | Critère | Poids | Ce qu'on regarde |
|---|---|---|---|
| C1 | Lien avec le dépôt | 3 | Issues, PR et commits reliés, fermeture automatique, état des PR visible sur la carte |
| C2 | Besoins du planning | 3 | Dépendances *blocked by*, sous-tâches, champs personnalisés (MoSCoW, estimation, taille), jalons |
| C3 | Kanban avec limites WIP | 2 | Requis par `planning/board-project.md` (#7) |
| C4 | Vue chronologique | 2 | Timeline ou Gantt pour suivre le chemin critique du WBS (#5) |
| C5 | Coût | 2 | 4 personnes pendant 2 mois : offre gratuite ou éducation |
| C6 | Accès de l'évaluateur | 2 | Consulter le tableau sans création de compte ni invitation |
| C7 | Sécurité | 1 | Gestion des droits, 2FA / SSO, journal d'audit |
| C8 | Prise en main et automatisations | 1 | Coût d'apprentissage, changement de statut à l'ouverture ou au merge d'une PR |

C1 et C2 pèsent le plus : l'outil sert d'abord à relier le découpage des tâches (WBS, dépendances, jalons) au travail réel dans le dépôt.

Échelle de notes : 1 (absent ou inutilisable) à 5 (couvre entièrement le besoin).

## Évaluation

### GitHub Project

| Critère | Note | Justification | Source |
|---|---|---|---|
| C1 | 5 | Natif. Les issues et les PR du dépôt sont les cartes elles-mêmes. Automatisations intégrées : statut « Done » quand une issue est fermée ou une PR mergée, ajout automatique des items du dépôt. | [Built-in automations][gh-auto] |
| C2 | 4 | Dépendances *Mark as blocked by / blocking*, avec une icône « Blocked » sur le tableau. Sous-issues utilisées sur ce dépôt (#2 a six sous-issues). Champs date, nombre, liste à choix, texte et itération, jusqu'à 50 champs. Milestones natives. | [Issue dependencies][gh-deps], [About Projects][gh-about], essai sur le dépôt |
| C3 | 3 | Limite par colonne disponible, mais **indicative** : elle n'empêche ni d'ajouter des cartes ni les automatisations. Le compteur est seulement mis en évidence quand la limite est dépassée. | [Board layout][gh-board] |
| C4 | 3 | Vue roadmap positionnée par des champs de date de début et de fin ou par itération, avec des repères de milestones. La page ne mentionne pas l'affichage des dépendances. | [Roadmap layout][gh-roadmap] |
| C5 | 5 | Inclus dans GitHub Free (« Issues & Projects »). | [GitHub pricing][gh-price] |
| C6 | 3 | Un projet peut être public, mais voir un item demande les droits sur son dépôt, qui est privé. L'évaluateur doit donc avoir accès à l'organisation, comme pour le reste du rendu. | [Project visibility][gh-vis] |
| C7 | 3 | Les droits viennent de l'organisation et du dépôt. Le 2FA dépend du compte GitHub de chacun. Pas d'administration de sécurité propre à l'outil. | [Project visibility][gh-vis] |
| C8 | 5 | Déjà en place, et les automatisations de base sont actives par défaut. | [Built-in automations][gh-auto] |

### Jira (Cloud, offre Free)

| Critère | Note | Justification | Source |
|---|---|---|---|
| C1 | 2 | L'app GitHub for Atlassian relie commits, branches et PR quand la clé Jira apparaît dans le message, le nom de branche ou le titre. Mais l'installer exige d'être **propriétaire de l'organisation GitHub**, et l'organisation appartient à l'école. | [Integrate with GitHub][jira-gh], [Use GitHub for Jira][jira-gh-use] |
| C2 | 4 | Liens *blocks / is blocked by* entre tickets, sous-tâches activées par défaut, champs personnalisés inclus dans Free. La gestion des dépendances multi-équipes est réservée à Premium, mais nous n'en avons pas besoin. | [Link work items][jira-links], [Configure sub-tasks][jira-sub], [Jira pricing][jira-price] |
| C3 | 3 | Limites minimum et maximum par colonne, en company-managed comme en team-managed. Elles sont **visuelles** : un en-tête rouge ou jaune signale l'écart, rien n'est bloqué. | [Configure columns][jira-cols], [Team-managed columns][jira-cols-tm] |
| C4 | 4 | La vue timeline est incluse dans Free. Elle affiche les dépendances de type *Blocks* entre tickets d'un même espace. Le planning multi-espaces (*Plans*) est en Premium. | [Timeline dependencies][jira-tl-deps], [Jira pricing][jira-price], [Jira plans][jira-plans] |
| C5 | 5 | Gratuit jusqu'à 10 utilisateurs, 2 Go de stockage. | [Jira pricing][jira-price] |
| C6 | 1 | Les permissions ne sont pas configurables sur Free, donc pas d'accès anonyme. L'évaluateur doit créer un compte Atlassian et être invité, ce qui consomme une des 10 places. | [Free plan][jira-free], [Permission limits][jira-perm] |
| C7 | 2 | Sur Free, rôles et permissions non personnalisables, pas de journal d'audit. Le SSO demande un abonnement Atlassian Guard en plus. | [Free plan][jira-free], [Jira plans][jira-plans] |
| C8 | 2 | Outil nouveau pour l'équipe, et un deuxième outil à maintenir en plus de GitHub. Automatisations limitées à 150 étapes par mois pour tout l'abonnement. | [Jira plans][jira-plans] |

### Trello (offre Free)

| Critère | Note | Justification | Source |
|---|---|---|---|
| C1 | 2 | Le Power-Up GitHub attache PR, issues, branches et commits aux cartes et affiche l'état des checks et du merge. Le déplacement automatique d'une carte au merge n'est pas documenté. | [GitHub Power-Up][trello-gh] |
| C2 | 1 | Pas de dépendances natives : il faut contourner avec des checklists et des cartes liées. Les sous-tâches sont de simples checklists. Les champs personnalisés sont en Standard. | [Task dependencies][trello-deps], [Trello pricing][trello-price] |
| C3 | 3 | Pas de limite native : il faut installer le Power-Up *List Limits*, et les Power-Ups sont illimités sur Free. La limite est visuelle, la liste passe en jaune quand elle est dépassée. | [Trello kanban guide][trello-wip], [Trello pricing][trello-price] |
| C4 | 1 | Vue timeline réservée à Premium et Enterprise. Elle n'est pas prévue pour l'offre gratuite. | [Timeline view][trello-tl] |
| C5 | 4 | Gratuit jusqu'à 10 collaborateurs, mais limité à 10 tableaux par Workspace et 250 exécutions d'automatisation par mois. | [Trello pricing][trello-price] |
| C6 | 5 | Un tableau public est visible par toute personne ayant le lien, sans compte. | [Board visibility][trello-vis] |
| C7 | 2 | 2FA inclus. Le SSO passe par Atlassian Guard, payant. Un tableau public expose le planning à toute personne qui a le lien. | [Trello pricing][trello-price], [Board visibility][trello-vis] |
| C8 | 4 | Très simple à prendre en main, mais c'est un deuxième outil à tenir synchronisé avec le dépôt. | [Trello pricing][trello-price] |

## Synthèse

| Critère | Poids | GitHub Project | Jira | Trello |
|---|---|---|---|---|
| C1 Lien avec le dépôt | 3 | 5 | 2 | 2 |
| C2 Besoins du planning | 3 | 4 | 4 | 1 |
| C3 Kanban et WIP | 2 | 3 | 3 | 3 |
| C4 Vue chronologique | 2 | 3 | 4 | 1 |
| C5 Coût | 2 | 5 | 5 | 4 |
| C6 Accès évaluateur | 2 | 3 | 1 | 5 |
| C7 Sécurité | 1 | 3 | 2 | 2 |
| C8 Prise en main | 1 | 5 | 2 | 4 |
| **Total pondéré (sur 80)** | | **63** | **48** | **41** |

**Contrôle du biais « outil déjà en place ».** Sans le critère C8, GitHub Project obtient 58, Jira 46 et Trello 37 : l'ordre ne change pas. L'écart vient de C1 et C2, pas de l'habitude.

## Décision

Nous gardons **GitHub Project**.

Ce n'est pas parce qu'il est déjà en place, mais parce que c'est le seul des trois où le planning est fait des issues et des PR du dépôt. Les dépendances, les sous-issues, les milestones et les changements de statut au merge y fonctionnent sans intégration à installer.

Jira est meilleur sur la vue chronologique, puisque sa timeline affiche les dépendances, mais deux points l'écartent :

- son lien avec GitHub demande des droits de propriétaire sur une organisation qui appartient à l'école ;
- l'évaluateur ne peut pas le consulter sans compte.

Trello ne couvre ni les dépendances ni la timeline dans son offre gratuite.

## Compromis acceptés

1. **Les limites WIP ne sont qu'indicatives.** GitHub signale le dépassement d'une colonne mais ne l'empêche pas.
   On vit avec ainsi : les limites et la règle de l'équipe sont écrites dans `planning/board-project.md`. Avant de prendre une nouvelle tâche, on regarde le compteur de la colonne « doing ». Un dépassement se discute au point d'équipe suivant.
2. **La roadmap n'affiche pas les dépendances.** Le chemin critique ne se lit donc pas directement dans GitHub Project.
   On vit avec ainsi : le WBS (`planning/project-wbs.md`) reste la référence du chemin critique, et les relations *blocked by* sont saisies sur les issues pour que les tâches bloquées apparaissent sur le tableau.
3. **Tout le suivi dépend de GitHub.** Les issues et le Project ne sont pas portables comme l'historique git.
   On l'accepte parce que la forge est imposée (voir `planning/vcs-choice.md`), et les décisions importantes sont écrites dans le dépôt.

## Sources

Consultées le 27/11/2026.

[gh-about]: https://docs.github.com/en/issues/planning-and-tracking-with-projects/learning-about-projects/about-projects
[gh-board]: https://docs.github.com/en/issues/planning-and-tracking-with-projects/customizing-views-in-your-project/customizing-the-board-layout
[gh-roadmap]: https://docs.github.com/en/issues/planning-and-tracking-with-projects/customizing-views-in-your-project/customizing-the-roadmap-layout
[gh-auto]: https://docs.github.com/en/issues/planning-and-tracking-with-projects/automating-your-project/using-the-built-in-automations
[gh-deps]: https://docs.github.com/en/issues/tracking-your-work-with-issues/using-issues/creating-issue-dependencies
[gh-vis]: https://docs.github.com/en/issues/planning-and-tracking-with-projects/managing-your-project/managing-visibility-of-your-projects
[gh-price]: https://github.com/pricing
[jira-price]: https://www.atlassian.com/software/jira/pricing
[jira-plans]: https://support.atlassian.com/jira-cloud-administration/docs/explore-jira-cloud-plans/
[jira-free]: https://support.atlassian.com/jira-cloud-administration/docs/what-is-the-free-jira-cloud-plan/
[jira-perm]: https://support.atlassian.com/jira-cloud-administration/docs/permissions-limitations-in-free-jira-sites/
[jira-gh]: https://support.atlassian.com/jira-cloud-administration/docs/integrate-with-github/
[jira-gh-use]: https://support.atlassian.com/jira-cloud-administration/docs/use-the-github-for-jira-app/
[jira-links]: https://support.atlassian.com/jira-software-cloud/docs/link-issues/
[jira-sub]: https://support.atlassian.com/jira-cloud-administration/docs/configure-sub-tasks/
[jira-cols]: https://support.atlassian.com/jira-software-cloud/docs/configure-columns/
[jira-cols-tm]: https://support.atlassian.com/jira-software-cloud/docs/manage-columns-with-multiple-statuses-in-a-team-managed-project/
[jira-tl-deps]: https://support.atlassian.com/jira-software-cloud/docs/create-or-remove-dependencies-on-your-timeline/
[trello-wip]: https://blog.trello.com/kanban-data-nave
[trello-price]: https://trello.com/pricing
[trello-tl]: https://support.atlassian.com/trello/docs/timeline-view/
[trello-deps]: https://support.atlassian.com/trello/docs/creating-and-managing-task-dependencies/
[trello-gh]: https://support.atlassian.com/trello/docs/using-the-github-power-up/
[trello-vis]: https://support.atlassian.com/trello/docs/changing-the-visibility-of-a-board/

- GitHub : [About Projects][gh-about] · [Board layout][gh-board] · [Roadmap layout][gh-roadmap] · [Built-in automations][gh-auto] · [Issue dependencies][gh-deps] · [Project visibility][gh-vis] · [Pricing][gh-price]. Tarif : Free 0 $, Team 4 $ par utilisateur et par mois.
- Jira : [Pricing][jira-price] · [Plans][jira-plans] · [Free plan][jira-free] · [Permission limits][jira-perm] · [Integrate with GitHub][jira-gh] · [Use GitHub for Jira][jira-gh-use] · [Link work items][jira-links] · [Configure sub-tasks][jira-sub] · [Configure columns][jira-cols] · [Team-managed columns][jira-cols-tm] · [Timeline dependencies][jira-tl-deps]. Tarif : Free jusqu'à 10 utilisateurs, Standard 8,48 $ par utilisateur et par mois (facturation mensuelle affichée).
- Trello : [Pricing][trello-price] · [Timeline view][trello-tl] · [Task dependencies][trello-deps] · [GitHub Power-Up][trello-gh] · [Board visibility][trello-vis] · [Kanban guide][trello-wip]. Tarif : Standard 5 $ par utilisateur et par mois en facturation annuelle (6 $ en mensuel), Premium 10 $ (12,50 $).
