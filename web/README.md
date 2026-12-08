# Client web AREA

Application Angular 22 (monopage, sans SSR), voir `docs/adr/0003-web-stack.md`. Node 22 (`.nvmrc`), ou une
version acceptée par `engines` dans `package.json`.

| Action          | Commande                                                       |
| --------------- | -------------------------------------------------------------- |
| Installer       | `npm ci`                                                       |
| Lancer en local | `npm start`, puis http://localhost:4200                        |
| Tests           | `npm test -- --watch=false`                                    |
| Lint            | `npx ng lint`                                                  |
| Format          | `npm run format:check` (vérifier), `npm run format` (corriger) |
| Build           | `npm run build`                                                |

Les textes de l'interface sont dans `public/i18n/fr.json` et `public/i18n/en.json`. Aucune chaîne n'est écrite en dur
dans les composants.
