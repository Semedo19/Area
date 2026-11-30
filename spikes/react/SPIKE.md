# Spike React (TypeScript)

## TIMEBOX

- **Temps passé :** ~20 minutes
- **Timebox prévue :** 30 minutes

## WHERE

Les deux points de la cible sont atteints :

- ✅ un écran appelle `GET /ping` sur le serveur du spike C# et affiche le `status` reçu, ou une erreur lisible si le serveur ne répond pas (testé en coupant le serveur)
- ✅ interface en 2 langues (français, anglais) avec un bouton de bascule, aucune chaîne d'interface en dur

Vérifié avec `npm run dev`, dans le navigateur, et `npm run lint` sans erreur.

**Démarrage simple :**

- **Template :** `npm create vite@latest spikes/react -- --template react-ts` génère un projet React + TypeScript prêt à lancer.
- **CORS :** le serveur du spike n'envoie pas d'en-têtes CORS. Le front appelle `/ping` en chemin relatif et le proxy de dev de Vite (`server.proxy` dans `vite.config.ts`) relaie vers le serveur C#. Aucune modification côté serveur.
- **Échappement :** React échappe par défaut tout ce qu'il affiche, les données reçues du serveur ne sont jamais interprétées comme du HTML.

## WHAT TOOK THE MOST TIME

**La mise en place de l'i18n.**

- React n'a pas d'i18n intégrée : il faut deux paquets, `i18next` (le moteur) et `react-i18next` (le hook `useTranslation`).
- La configuration vit dans un fichier à part (`src/i18n.ts`) qui doit être importé dans `main.tsx` **avant** le rendu, sinon `t()` ne trouve aucune traduction.
- `interpolation.escapeValue` doit être passé à `false` : React échappe déjà, sinon les valeurs insérées seraient échappées deux fois.
- `<html lang>` ne suit pas la langue tout seul : il faut le mettre à jour à chaque changement de langue pour les lecteurs d'écran.

**Les questions de `create-vite`.**

- La version 9 de `create-vite` pose des questions en plus du template : choix du linter (ESLint ou Oxlint), ajout de Vite DevTools. Il faut savoir quoi répondre sans que ce soit dans la cible.

## TO GO FURTHER

- Lint d'accessibilité (`eslint-plugin-jsx-a11y`) et des chaînes en dur (`eslint-plugin-i18next`).
- Client typé généré depuis le contrat OpenAPI, et tests de composants (Vitest + Testing Library).
