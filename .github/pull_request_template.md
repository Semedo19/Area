## Quoi

<!-- Le changement en 1 à 3 phrases. Une PR = une seule préoccupation. -->

## Pourquoi (tâche, exigence du sujet)

Closes #

<!-- L'exigence du sujet, l'invariant ou le besoin qui motive la PR. -->

## Décisions prises (ADR le cas échéant)

<!-- Choix faits ici et leur justification. Lien vers docs/adr/NNNN-<slug>.md pour un choix d'architecture. « Aucune » sinon. -->

## Comment vérifier

<!-- Commandes et étapes que le relecteur peut rejouer, avec le résultat attendu. -->

## Hors zone touché

<!-- Fichiers modifiés hors de ta zone et fichiers à fort risque de conflit (contrat OpenAPI, docker-compose, CI, migrations, catalogue, traductions, lockfiles). « Rien » sinon. -->

## Reste à faire / questions ouvertes

<!-- Ce qui n'est pas fait, ce qui bloque, ce qui reste à trancher. -->

## Checklist

- [ ] Rebasée sur `origin/main`
- [ ] Un seul label `type:*`, au moins un `zone:*`, milestone renseignée
- [ ] Tests ajoutés ou mis à jour (succès et échec), lint et build passent
- [ ] Aucun secret, jeton ou chaîne de connexion (code, logs, fixtures, commits)
- [ ] Un changement de contrat (OpenAPI, catalogue, schéma BDD) passe par une PR dédiée
