# Matrice de décision pondérée — front web (version indicative)

> **Version indicative, pas la matrice d'équipe.** La matrice d'équipe est faite par Thiago (#41). Aucun PoC web
> n'existe encore (#23) : toutes les notes s'appuient sur la documentation et sont à revoir quand les trois
> `SPIKE.md` seront écrits.

Options : les trois candidates du PoC front (#23), **React (TypeScript)**, **Vue 3 (TypeScript)** et **Angular**.

Périmètre : application monopage servie en statique. React + Vite, Vue 3 + Vite, Angular CLI. Pas de Next.js,
Nuxt ni Analog : le sujet déconseille les frameworks full-stack (frontière HTTP + OpenAPI).

## Sens de l'échelle

- **Poids** de 1 à 5 : plus il est haut, plus le critère compte.
- **Note** de 1 à 5 : **5 = meilleur**, pour tous les critères.
- **Total** = somme des notes × poids. **Le total le plus haut gagne.**

| Note | Signification |
| ---- | ------------- |
| 5 | Excellent : fourni par le framework ou son outillage officiel, éprouvé. |
| 4 | Bon : bibliothèque mature et répandue, peu d'effort. |
| 3 | Correct : possible, avec un effort réel. |
| 2 | Faible : possible, mais coûteux ou fragile. |
| 1 | Mauvais : bloquant, ou tout est à construire. |

**Règle de preuve** : une note s'appuie sur le PoC quand il mesure le critère (« spike »), sinon sur la
documentation ou l'écosystème (« doc »). On note le **framework**, pas seulement le code du PoC.

## Critères

| # | Critère | Poids | Ce qu'on regarde |
| - | ------- | ----- | ---------------- |
| C1 | Sécurité côté client | 5 | Échappement par défaut des données affichées, traitement des URL, échappatoires (`dangerouslySetInnerHTML`, `v-html`, `bypassSecurityTrust*`) et lint qui les signale, nombre de dépendances tierces, politique de support des versions. |
| C2 | Builder de workflows | 5 | Construire la chaîne trigger → réactions, avec au plus une condition à deux branches : ajout, suppression et réordonnancement des nœuds, formulaires de paramètres générés depuis le catalogue (`about.json`), choix des key paths. |
| C3 | Accessibilité WCAG AA | 3 | Composants accessibles disponibles (focus, ARIA, clavier), lint d'accessibilité des templates, audit automatisable. |
| C4 | Internationalisation | 3 | Bascule de langue, pluriels et formats (ICU), extraction des chaînes, détection des chaînes en dur. |
| C5 | Contrat OpenAPI | 3 | Client typé généré depuis la spec, mock dérivé du contrat quand un endpoint manque (pas de réponse simulée en dur). |
| C6 | Tests | 3 | Tests de composants, tests de bout en bout, audit d'accessibilité dans les tests. |
| C7 | Prise en main | 3 | Temps pour atteindre la cible commune de #23, nombre de concepts à apprendre, nombre de choix de bibliothèques à faire soi-même. |

**Total maximal** : 5 × (5 + 5 + 3 + 3 + 3 + 3 + 3) = **125**.

**Pourquoi ces poids** :
- **C1 à 5** : le client web affiche du contenu venu des services tiers (sujet d'un mail, titre d'une issue). C'est
  une donnée, jamais du HTML (§9 des règles d'équipe), et une faille XSS exposerait la session de l'utilisateur.
  Même poids que la sécurité dans la matrice backend.
- **C2 à 5** : le builder est l'écran qui justifie le client web. Le mobile ne l'a pas.
- **C7 à 3** : le MVP (14/12) arrive dans deux semaines, avec une équipe qui découvre le framework. Mais la
  prise en main ne se paie qu'une fois, alors que la sécurité et le builder pèsent sur tout le projet.
- **C3 à C6 à 3** : exigés par le sujet, mais atteignables avec les trois frameworks.

## Critères écartés

Ils ne départagent pas les trois options pour ce projet :
- **Build dans Docker** : les trois produisent un bundle statique servi par un serveur web, sans différence.
- **Navigateurs courants et responsive** : couverts à l'identique, l'effort est dans le CSS, pas dans le framework.
- **Performance de rendu** : des formulaires et des listes, aucune charge où les écarts entre frameworks se verraient.
- **SSR et référencement** : l'application est derrière une connexion, et les frameworks full-stack sont exclus.
- **Feeling personnel** : sans PoC, il n'y a pas encore de ressenti à noter, et c'est le critère le plus exposé
  au biais « je préfère ce que j'ai testé ».

## Résultats

| Critère | Poids | React note | React total | Vue 3 note | Vue 3 total | Angular note | Angular total |
| ------- | ----- | ---------- | ----------- | ---------- | ----------- | ------------ | ------------- |
| C1 Sécurité côté client | 5 | 4 | 20 | 3 | 15 | 5 | 25 |
| C2 Builder de workflows | 5 | 5 | 25 | 4 | 20 | 4 | 20 |
| C3 Accessibilité WCAG AA | 3 | 4 | 12 | 3 | 9 | 5 | 15 |
| C4 Internationalisation | 3 | 4 | 12 | 4 | 12 | 4 | 12 |
| C5 Contrat OpenAPI | 3 | 4 | 12 | 4 | 12 | 4 | 12 |
| C6 Tests | 3 | 4 | 12 | 5 | 15 | 4 | 12 |
| C7 Prise en main | 3 | 4 | 12 | 4 | 12 | 3 | 9 |
| **Total (sur 125)** | | | **105** | | **95** | | **105** |

## Lecture des résultats

- **React et Angular sont à égalité parfaite (105)**. Vue 3 (95) est derrière,
  surtout à cause de la sécurité (C1) et de l'accessibilité (C3).
- **Angular gagne sur ce que le framework fournit lui-même** (C1, C3) ; **React gagne sur l'écosystème** (C2) et
  sur la prise en main (C7).
- **Le classement dépend du modèle du builder.** C2 est noté pour un éditeur de nœuds visuel, où React Flow est
  la référence. Si le builder est une liste verticale réordonnable (la chaîne est linéaire, avec au plus une
  condition), Angular passe à 5 avec CDK `drag-drop` et Reactive Forms, et React descend à 4 : Angular 110,
  React 100. À trancher avec le modèle de workflow avant de lire ce classement comme une décision.

## Justification des notes

Toutes les notes sont « doc » : aucun PoC web n'existe encore. Les faits cités sont détaillés en annexe.

### React — 105 / 125

- **Sécurité côté client, 4** (doc) : tout ce qui est inséré en JSX est échappé, `dangerouslySetInnerHTML` est
  signalé par `react/no-danger`, et React 19 bloque les URL `javascript:` *(à confirmer)*. Pas 5 : aucune
  politique de support publiée, et le routeur, l'i18n, les formulaires et les requêtes viennent de bibliothèques
  tierces, donc plus de dépendances à auditer (SEC-DEPS).
- **Builder de workflows, 5** (doc) : React Flow (`@xyflow/react`) est la référence des éditeurs de nœuds, avec
  dnd-kit pour le glisser-déposer et react-hook-form ou JSON Forms pour les formulaires générés depuis le
  catalogue.
- **Accessibilité WCAG AA, 4** (doc) : React Aria et Radix UI fournissent des primitives accessibles, et
  eslint-plugin-jsx-a11y est le lint le plus répandu. Pas 5 : rien n'est fourni par React lui-même.
- **Internationalisation, 4** (doc) : react-i18next ou FormatJS, bascule de langue à chaud, ICU. Bibliothèque
  tierce mature.
- **Contrat OpenAPI, 4** (doc) : orval génère un client TanStack Query typé et des mocks MSW dérivés du contrat.
  Outillage tiers.
- **Tests, 4** (doc) : Vitest et Testing Library, Playwright pour le bout en bout. Standard de fait, mais tiers.
- **Prise en main, 4** (doc) : API réduite et documentation officielle refaite récemment. Pas 5 : chaque brique
  (routeur, état, formulaires, i18n) est un choix à faire et à justifier, et les pièges de `useEffect` coûtent
  du temps aux débutants.

### Vue 3 — 95 / 125

- **Sécurité côté client, 3** (doc) : l'interpolation est échappée et `vue/no-v-html` est dans les presets
  recommandés. Mais Vue n'assainit pas les URL : sa propre documentation renvoie au serveur et à une bibliothèque
  comme `sanitize-url`. Or le client affichera des liens venus des services tiers. Aucune politique LTS.
- **Builder de workflows, 4** (doc) : Vue Flow (`@vue-flow/core`) couvre le besoin, mais c'est un projet
  indépendant inspiré de React Flow, avec une communauté plus petite. vuedraggable pour les listes, VeeValidate
  ou JSON Forms pour les formulaires.
- **Accessibilité WCAG AA, 3** (doc) : Reka UI (ex-Radix Vue) et Headless UI existent, mais l'écosystème est plus
  restreint et eslint-plugin-vuejs-accessibility est bien moins répandu que son équivalent React.
- **Internationalisation, 4** (doc) : vue-i18n, bascule à chaud, blocs `<i18n>` dans les composants.
- **Contrat OpenAPI, 4** (doc) : orval génère un client Vue Query et des mocks MSW.
- **Tests, 5** (doc) : Vue Test Utils est officiel, et Vitest vient du même écosystème que Vite.
- **Prise en main, 4** (doc) : composants monofichiers proches du HTML, routeur et gestion d'état officiels, donc
  peu de choix à faire. Pas 5 sans PoC pour le mesurer.

### Angular — 105 / 125

- **Sécurité côté client, 5** (doc) : le framework traite toute valeur comme non fiable et assainit lui-même le
  HTML, les styles et les URL insérés (`DomSanitizer`). Routeur, formulaires et client HTTP sont fournis, donc
  moins de dépendances tierces. Chaque version majeure est supportée 24 mois, dont 12 en correctifs de sécurité.
- **Builder de workflows, 4** (doc) : CDK `drag-drop` et Reactive Forms (`FormArray`) sont fournis par Angular
  et conviennent à une chaîne linéaire. Pas 5 : les éditeurs de nœuds (ngx-vflow, Foblex Flow) sont plus jeunes
  que React Flow.
- **Accessibilité WCAG AA, 5** (doc) : CDK `a11y` (piège de focus, annonces pour lecteur d'écran) et Angular
  Material sont officiels, comme les règles d'accessibilité d'angular-eslint.
- **Internationalisation, 4** (doc) : l'outil officiel `@angular/localize` produit un build par langue et
  recharge l'application pour en changer. Pour une bascule à chaud, Transloco ou ngx-translate, matures.
- **Contrat OpenAPI, 4** (doc) : orval ou openapi-generator `typescript-angular` génèrent des services
  `HttpClient` injectables, qui se branchent directement sur les intercepteurs (jeton, erreurs).
- **Tests, 4** (doc) : `TestBed` est officiel, et Vitest est le lanceur par défaut des nouveaux projets depuis
  Angular 21 *(à confirmer)*. Pas 5 : la transition depuis Karma est récente, beaucoup de ressources décrivent
  encore l'ancien outillage.
- **Prise en main, 3** (doc) : injection de dépendances, RxJS, signals, décorateurs : beaucoup de concepts avant
  d'être productif. En contrepartie, la structure est imposée, donc peu de choix à faire.

## Annexe — faits relevés

### C1 — Sécurité côté client

| | React | Vue 3 | Angular |
| - | ----- | ----- | ------- |
| Échappement par défaut | Oui, toute valeur insérée en JSX est échappée. | Oui, l'interpolation `{{ }}` est échappée. | Oui, et le framework assainit aussi le HTML, les styles et les URL insérés par liaison (`DomSanitizer`). |
| Échappatoire | `dangerouslySetInnerHTML` | `v-html` | `bypassSecurityTrustHtml` et voisins |
| Lint de l'échappatoire | `react/no-danger` (eslint-plugin-react) | `vue/no-v-html`, dans les presets recommandés | règles de template d'angular-eslint |
| URL `javascript:` | Bloquées depuis React 19, simple avertissement avant *(à confirmer)* | Non assainies par le framework : la doc officielle renvoie au serveur et à une bibliothèque comme `sanitize-url` | Assainies par défaut |
| Support des versions | Pas de politique LTS publiée | Pas de LTS, la branche Vue 2 est arrivée en fin de vie fin 2023 | Majeure tous les 6 mois, chacune supportée 24 mois (12 actifs + 12 LTS) |

### C2 — Builder de workflows

| | React | Vue 3 | Angular |
| - | ----- | ----- | ------- |
| Éditeur de nœuds | React Flow (`@xyflow/react`), la référence du domaine | Vue Flow (`@vue-flow/core`), projet indépendant inspiré de React Flow | ngx-vflow, Foblex Flow (`@foblex/flow`) |
| Glisser-déposer | dnd-kit | vuedraggable (SortableJS) | Angular CDK `drag-drop`, fourni par l'équipe Angular |
| Formulaires dynamiques | react-hook-form, TanStack Form, JSON Forms | VeeValidate, FormKit, TanStack Form, JSON Forms | Reactive Forms intégrés (`FormArray`), JSON Forms |

### C3 — Accessibilité WCAG AA

| | React | Vue 3 | Angular |
| - | ----- | ----- | ------- |
| Primitives accessibles | React Aria, Radix UI | Reka UI (ex-Radix Vue), Headless UI | Angular CDK `a11y`, Angular Material |
| Lint | eslint-plugin-jsx-a11y | eslint-plugin-vuejs-accessibility | règles d'accessibilité d'angular-eslint |

Pour les trois : audit automatisable avec axe-core (`@axe-core/playwright`). L'audit WCAG AA livrable à M3 reste
en partie manuel quel que soit le framework.

### C4 — Internationalisation

| | React | Vue 3 | Angular |
| - | ----- | ----- | ------- |
| Bibliothèque | react-i18next, FormatJS (react-intl) | vue-i18n | `@angular/localize` (officiel), Transloco, ngx-translate |
| Bascule de langue | À chaud | À chaud | `@angular/localize` produit **un build par langue** : changer de langue recharge un autre build, souvent sous une autre URL. Bascule à chaud avec Transloco ou ngx-translate. |

### C5 — Contrat OpenAPI

| | React | Vue 3 | Angular |
| - | ----- | ----- | ------- |
| Client généré | orval (TanStack Query), openapi-typescript + openapi-fetch | orval (Vue Query), openapi-typescript + openapi-fetch | orval (services `HttpClient`), openapi-generator `typescript-angular` |
| Mock dérivé du contrat | orval génère des mocks MSW | idem | idem |

### C6 — Tests

| | React | Vue 3 | Angular |
| - | ----- | ----- | ------- |
| Composants | Vitest + Testing Library | Vitest + Vue Test Utils ou Testing Library | `TestBed`, Vitest par défaut pour les nouveaux projets depuis Angular 21, auparavant Karma + Jasmine *(à confirmer)* |
| Bout en bout | Playwright | Playwright | Playwright |

## Sources

- Vue, sécurité : https://vuejs.org/guide/best-practices/security.html
- Vue, règle `vue/no-v-html` : https://eslint.vuejs.org/rules/no-v-html
- React, URL `javascript:` (règle `jsx-no-script-url`) : https://github.com/jsx-eslint/eslint-plugin-react/blob/master/docs/rules/jsx-no-script-url.md
- Angular, versions et support : https://angular.dev/reference/releases
- Angular, build par langue : https://angular.dev/guide/i18n/merge
- Angular, migration vers Vitest : https://angular.dev/guide/testing/migrating-to-vitest
- orval, cibles de génération : https://github.com/orval-labs/orval
- ngx-vflow : https://www.npmjs.com/package/ngx-vflow
- Foblex Flow : https://github.com/Foblex/f-flow
