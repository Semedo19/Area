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

## Client de l'API

Le client HTTP est généré depuis le contrat `../contracts/openapi.yaml` par `openapi-generator` 7.28.0, lancé par
Docker (ADR 0006 et 0011). Il est écrit dans `src/generated/api/`, jamais commité ni modifié à la main, et s'importe
par l'alias `@api` :

```ts
import { WorkflowsService } from '@api';
```

Après un clone, ou quand le contrat change, lancer `npm run generate:api`. Docker est nécessaire.

En local, `npm start` transmet les appels `/api` à l'API sur http://localhost:8080 (`proxy.conf.json`) : le web et
l'API restent sur la même origine, comme le demande le cookie de session (ADR 0008).
