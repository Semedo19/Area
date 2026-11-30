# Spike Angular (TypeScript)

## TIMEBOX

- **Temps passé :** 30 minutes (timebox entièrement utilisée)
- **Timebox prévue :** 30 minutes

## WHERE

Un seul des deux points de la cible est atteint :

- ✅ un écran appelle `GET /ping` sur le serveur du spike C# et affiche le `status` reçu (`Server status: ok`). Le message d'erreur pour un serveur qui ne répond pas est codé, mais il n'a pas été vérifié en coupant le serveur.
- ❌ interface en 2 langues avec un bouton de bascule : pas réussie dans le temps imparti. Les textes de l'interface sont restés en dur, en anglais.

Le lint n'est pas configuré : contrairement à Vite, un nouveau projet Angular n'est pas livré avec ESLint.

Vérifié avec `ng serve` et `ng build` sans erreur, dans le navigateur.

**Démarrage :**

- **Projet :** `npx @angular/cli@latest new angular --skip-git` (Angular 22) génère un projet prêt à lancer. `--skip-git` évite un dépôt git imbriqué. Le CLI pose quelques questions : format des styles (CSS), SSR (non, on veut une SPA comme pour React et Vue).
- **CORS :** le front appelle `/ping` en chemin relatif, et le proxy de dev d'Angular relaie vers le serveur C#. Il faut deux fichiers : la config du proxy, puis une référence à ce fichier dans `angular.json` (option `proxyConfig` de la cible `serve`). Le proxy n'est lu qu'au démarrage de `ng serve`.
- **Appel HTTP :** le `HttpClient` doit d'abord être activé avec `provideHttpClient()` dans `app.config.ts`, sinon on obtient `NullInjectorError: No provider for HttpClient`. Cette étape a été faite avec de l'aide, pas seulement avec des recherches.
- **Échappement :** l'interpolation `{{ }}` échappe par défaut.

## WHAT TOOK THE MOST TIME

**L'i18n, qui n'a pas abouti.**

- La solution officielle, `@angular/localize`, traduit **à la compilation** : un build par langue, chacun servi à sa propre URL. Pas de bouton de bascule sans recharger l'application.
- Pour traduire à l'exécution, il faut une bibliothèque tierce (ngx-translate ou Transloco). Comprendre qu'il fallait écarter la solution officielle, puis en choisir et configurer une autre, n'a pas tenu dans la timebox.

**Les concepts propres à Angular.**

- L'injection de dépendances : un service comme `HttpClient` doit être déclaré dans les providers avant d'être récupéré avec `inject()`.
- `HttpClient.get()` renvoie un Observable (RxJS) : la requête ne part qu'au `subscribe()`. En contrepartie, une réponse 4xx ou 5xx arrive directement dans le callback `error`, sans le `if (!response.ok)` nécessaire avec `fetch`.
- Les signals pour l'état du composant, et la syntaxe de contrôle `@if` / `@else`.

## TO GO FURTHER

- **i18n :** intégrer une bibliothèque de traduction à l'exécution (Transloco ou ngx-translate), sans oublier de mettre à jour `<html lang>` à chaque changement de langue.
- **Lint :** ajouter ESLint avec `ng add angular-eslint`, plus une règle contre `bypassSecurityTrust*`, que angular-eslint ne fournit pas.
- **Tests :** le test généré `app.spec.ts` cherche toujours le titre « Hello, angular » et n'a pas été adapté à la nouvelle page.
- **Erreur serveur :** vérifier le message d'erreur en coupant le serveur.
- **Adresse du serveur :** la cible du proxy est écrite en dur dans `proxy.conf.json`. Il faudrait la rendre configurable sans recompiler.
