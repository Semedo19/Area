# Spike Vue (TypeScript)

## TIMEBOX

- **Temps passé :** 30 minutes
- **Timebox prévue :** 30 minutes

## WHERE

Un seul des deux points de la cible est atteint :

- ✅ un écran appelle `GET /ping` sur le serveur du spike C# et affiche le `status` reçu, ou un message d'erreur (`role="alert"`) si le serveur ne répond pas ou renvoie un statut HTTP d'erreur
- ❌ interface en 2 langues : `vue-i18n` est installé mais pas configuré. Les chaînes de `App.vue` sont en dur, en anglais seulement

Vérifié avec `npm run dev` dans le navigateur et `npm run lint` sans erreur.

**Démarrage simple :**

- **Template :** `npm create vue@latest` génère un projet Vue 3 + TypeScript avec Vite, ESLint, Oxlint et `vue-tsc` déjà configurés.
- **CORS :** même approche que le spike React. Le front appelle `/ping` en chemin relatif et le proxy de dev de Vite (`server.proxy` dans `vite.config.ts`) relaie vers le serveur C#.
- **Composant :** tout tient dans `App.vue` avec `<script setup lang="ts">` : deux `ref` (`status`, `error`), l'appel dans `onMounted`, et `v-if` / `v-else-if` / `v-else` pour les trois états.
- **Échappement :** l'interpolation `{{ }}` échappe le contenu par défaut, tant qu'on n'utilise pas `v-html`.

## WHAT TOOK THE MOST TIME

**Les recherches pour mettre en place les deux langues.**

- Une fois l'appel à `/ping` fonctionnel, le reste de la timebox est passé en recherches sur la façon d'ajouter le français et l'anglais à une application Vue 3 : quelle bibliothèque utiliser, puis comment la configurer et la brancher sur l'application.
- `vue-i18n` a été identifié et installé, mais la timebox s'est terminée avant que la configuration aboutisse.

Points observables dans le code à la fin de la timebox :

- `vue-i18n` a été ajouté en dernier (`package.json`), sans fichier de configuration ni appel à `app.use(i18n)` dans `main.ts` : l'i18n a été commencée mais pas terminée.
- Les composants d'exemple du template (`HelloWorld.vue`, `TheWelcome.vue`, `WelcomeItem.vue`, `icons/`) sont toujours là, inutilisés.

## TO GO FURTHER

- Lint des chaînes en dur et des clés manquantes : `@intlify/eslint-plugin-vue-i18n` (`no-raw-text`, `no-missing-keys`).
- Lint d'accessibilité : `eslint-plugin-vuejs-accessibility`.
