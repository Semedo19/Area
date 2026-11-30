# Recommandation — persistance

## Base choisie

**PostgreSQL** (78 / 90), devant MariaDB (67) et MongoDB (38). Source : `decision/matrix-persistence.md`, qui s'appuie sur les trois PoC de #28.

## Les deux critères qui ont décidé

- **Sécurité (poids 5).** Depuis PostgreSQL 15, l'utilisateur applicatif ne peut pas créer de table : les moindres privilèges sont le comportement par défaut. Chez MariaDB, l'utilisateur créé par l'image reçoit tous les droits sur la base. Chez MongoDB, le rôle `readWrite` peut supprimer des collections. Écart : 10 points sur chacune.
- **Intégrité et contraintes (poids 4).** Clés étrangères, `UNIQUE` pour dédupliquer les hooks, `CHECK` sur la structure, et refus de supprimer un utilisateur qui possède encore un workflow. MongoDB n'a pas de clé étrangère et laisse le workflow orphelin. Écart : 4 points sur MariaDB, 12 sur MongoDB.

Sans le feeling personnel, le classement ne change pas.

## Compromis accepté

La mise en route de l'utilisateur applicatif est plus lourde : un script d'init et `ALTER DEFAULT PRIVILEGES`. Ce script ne tourne qu'au premier démarrage : changer le mot de passe dans `.env` ne change rien en base.

**Comment y survivre** : le script est versionné avec le compose, et le changement de mot de passe passe par un `ALTER ROLE` documenté dans le README.

## Désaccord et arbitrage

D'après les heures estimées, le PoC MongoDB est le seul à atteindre les quatre critères en 30 minutes. Sur la prise en main, il plaidait donc pour MongoDB.

**Tranché par la méthode** : les poids ont été figés avant les notes, et la prise en main ne se paie qu'une fois, alors que l'intégrité et la sécurité pèsent sur tout le projet. L'absence d'outil de migration pour C#, Ruby et Rust a aussi joué contre MongoDB.
