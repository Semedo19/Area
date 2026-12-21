# Client web AREA

Application Angular 22 (monopage, sans SSR), voir `docs/adr/0003-web-stack.md`. Prérequis : Node 22 (`.nvmrc`), ou
une version acceptée par `engines` dans `package.json`, et Docker, qui génère le client de l'API.

| Action                     | Commande                                                       |
| -------------------------- | -------------------------------------------------------------- |
| Installer                  | `npm ci`                                                       |
| Générer le client de l'API | `npm run generate:api` (Docker requis)                         |
| Lancer en local            | `npm start`, puis http://localhost:4200                        |
| Tests                      | `npm test -- --watch=false`                                    |
| Lint                       | `npx ng lint`                                                  |
| Format                     | `npm run format:check` (vérifier), `npm run format` (corriger) |
| Build                      | `npm run build`                                                |

Les textes de l'interface sont dans `public/i18n/fr.json` et `public/i18n/en.json`. Aucune chaîne n'est écrite en dur
dans les composants.

## Client de l'API

Le client HTTP est généré depuis le contrat `../contracts/openapi.yaml` par `openapi-generator` 7.28.0, lancé par
Docker et figé par son empreinte (ADR 0006 et 0011, SEC-DEPS). Il est écrit dans `src/generated/api/`, jamais commité
ni modifié à la main, et s'importe par l'alias `@api` :

```ts
import { WorkflowsService } from '@api';
```

`npm start`, `npm test` et `npm run build` le régénèrent seuls. Lancer `npm run generate:api` à la main sert pour
l'éditeur juste après un clone, et pour les commandes `ng` lancées directement (`ng serve`, `ng test`,
`npm run watch`).

Le script (`tool/generate-api.mjs`) marche sous Linux et macOS. Il est prévu pour Windows (aucune commande POSIX), mais n'y a
pas été testé. Il prépare le client dans `node_modules/.cache/` : si Docker ne répond pas, si le contrat est refusé ou si la
génération est interrompue, il échoue en gardant le client déjà généré, et rien n'apparaît dans `git status`. Il passe à l'outil la version d'Angular installée : rien à changer lors d'une montée de version.

Le chemin de base `/api` vient du contrat (`servers`) : le client généré l'utilise sans configuration. En local,
`npm start` transmet les appels `/api` à l'API sur http://localhost:8080 (`proxy.conf.json`) : le web et l'API restent
sur la même origine, comme le demande le cookie de session (ADR 0008).

## Image Docker

`web/Dockerfile` construit l'image du service `web` du compose (`docker compose up --build --wait`, puis
http://localhost:4200) :

1. génère le client de l'API depuis le contrat, avec la même image figée que `tool/generate-api.mjs` ;
2. construit l'application par `npx ng build` : `npm run build` lancerait Docker dans le build ;
3. la sert avec nginx, sans droits root, sur le port 8080 du conteneur.

`nginx.conf` sert les fichiers construits, renvoie `index.html` pour toute autre adresse (une page comme `/login`
marche donc après un rechargement) et transmet tout `/api/` au service `api`, fichiers de `/api/docs/` compris. Seuls
les scripts et styles à empreinte d'Angular sont gardés en cache longtemps ; `security-headers.conf` ajoute les mêmes
en-têtes de sécurité à chaque réponse. Le site reste servi quand l'API est arrêtée :
seules les requêtes `/api/` échouent alors, en `502`.

Sur le produit déployé, `nginx.conf` sert aussi l'APK Android à `/area.apk`, depuis un volume monté sur `/srv/apk`
(ADR 0028). Sans ce volume, comme en local, l'adresse répond `404`, jamais `index.html`. L'APK du compose local
reste `artifacts/area.apk`.
