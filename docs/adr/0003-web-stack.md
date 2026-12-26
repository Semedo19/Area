# 0003. Framework du client web

- **Statut :** Accepté le 2026-11-30 (PR #62 du dépôt de rendu) ; précisé par l'ADR 0021 (Angular Material)
- **Date :** 2026-11-30
- **Décideurs :** Guillaume, Lucas, Orion, Thiago
- **Pourquoi un ADR :** le framework web fixe le langage, l'outillage (lint, tests, traduction, client HTTP) et le
  builder de workflows, l'écran le plus complexe du produit. Le changer en cours de projet voudrait dire réécrire
  tout le client web.

## Contexte

- Le client web consomme le serveur par HTTP et OpenAPI, et contient le builder : un trigger, des réactions, au plus
  une condition à deux branches. Toute la logique métier vit dans le serveur.
- Il affiche du contenu venu des services tiers (sujet d'un mail, titre d'une issue, liens). C'est une donnée,
  jamais du HTML : une faille XSS exposerait la session de l'utilisateur.
- Exigences du sujet : WCAG niveau AA, au moins 2 langues sans chaîne d'interface en dur, navigateurs courants. Les
  frameworks full-stack (Next.js, Nuxt, Analog) sont déconseillés : le client est une application monopage.
- Le client web et le client mobile reposent sur deux stacks différentes (#23).
- Équipe de 4, débutante sur les trois frameworks comparés.

## Options envisagées

Trois spikes de 30 minutes (`spikes/react/SPIKE.md`, `spikes/angular/SPIKE.md`, `spikes/vue/SPIKE.md`), puis une
matrice de décision pondérée (`decision/matrix-web.md`, total sur 125).

| Option | Matrice | Pour | Contre |
| ------ | ------- | ---- | ------ |
| Angular | 105 | assainit lui-même HTML, styles et URL ; routeur, formulaires et client HTTP fournis ; CDK `a11y` et versions supportées 24 mois | prise en main la plus lente (injection de dépendances, RxJS, signals) ; i18n officielle par build, sans bascule à chaud ; spike : 1 critère sur 2 |
| React (TypeScript) | 105 | spike : 2 critères sur 2 en ~20 minutes ; écosystème le plus large (React Flow, React Aria) | routeur, i18n, formulaires et requêtes sont des bibliothèques tierces à choisir et à auditer |
| Vue 3 (TypeScript) | 95 | composants monofichiers proches du HTML ; routeur et état officiels | n'assainit pas les URL ; écosystème d'accessibilité plus restreint ; spike : 1 critère sur 2 |

## Décision

> Nous écrivons le client web en **Angular** (application monopage, Angular CLI, sans SSR).

Raisons qui ont tranché (détail dans `decision/recommendation-web.md`) :
- **Sécurité côté client** (poids 5), le critère décisif à égalité de total : Angular traite toute valeur liée comme
  non fiable et assainit le HTML, les styles et les URL. Il fournit aussi routeur, formulaires et client HTTP, donc
  moins de dépendances tierces à surveiller.
- **Builder de workflows** (poids 5) : la chaîne est linéaire, avec au plus une condition. Une liste réordonnable
  (CDK `drag-drop`, Reactive Forms) suffit, sans éditeur de nœuds visuel.

Options écartées, pour ce projet :
- **React** : à égalité de total, mais la sécurité repose davantage sur des bibliothèques tierces. Son atout le plus
  fort, React Flow, sert un éditeur de nœuds visuel dont une chaîne linéaire n'a pas besoin. L'argument d'un partage
  avec un client mobile en React Native ne joue plus : le mobile est en Flutter (0004).
- **Vue 3** : n'assainit pas les URL, alors que le client affichera des liens venus des services tiers. Sa propre
  documentation renvoie au serveur et à une bibliothèque comme `sanitize-url`.

## Conséquences

- **Positives :**
  - le contenu tiers affiché est échappé et assaini par défaut, sans bibliothèque à ajouter ;
  - structure imposée et briques officielles : peu de choix de bibliothèques à faire et à justifier ;
  - une erreur HTTP 4xx ou 5xx arrive directement dans le callback d'erreur de `HttpClient`.
- **Négatives :**
  - **prise en main la plus lente** : le spike a utilisé ses 30 minutes sans atteindre la traduction, freiné par
    l'injection de dépendances, les Observables et les signals. Nous posons ces briques (client HTTP, traduction)
    dès le début du client web, avant les écrans.
  - **traduction hors outillage officiel** : `@angular/localize` produit un build par langue et ne permet pas de
    changer de langue sans recharger. Nous dépendons de Transloco, une bibliothèque tierce, à surveiller avec les
    autres dépendances (SEC-DEPS).
  - **aucun code partagé avec le client mobile** (Flutter, Dart). Nous générons les deux clients HTTP depuis la même
    spécification OpenAPI.
- **Neutres :**
  - générateur du client OpenAPI à choisir (orval ou openapi-generator `typescript-angular`) ;
  - ESLint à ajouter (`ng add angular-eslint`), un projet Angular n'en ayant pas par défaut ;
  - le glisser-déposer du CDK ne gère pas le clavier : le builder devra offrir des boutons monter et descendre pour
    le WCAG AA.
