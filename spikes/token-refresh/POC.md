# PoC renouvellement des jetons délégués : plusieurs exemplaires, refresh token à usage unique

Question : `docs/architecture/questions/orion.md`. Décision : `docs/adr/0008-auth-sessions-and-delegated-tokens.md`.
Code : branche `spike/token-refresh` (`main.go`, `connector.go`, `provider.go`, `test.sh`), qui n'est pas mergée dans
`main`.

Un programme Go joue huit exemplaires du service connecteurs. Tous utilisent la même Subscription, rangée dans
PostgreSQL 17, auprès d'un faux fournisseur OAuth2 aussi strict qu'une GitHub App : chaque renouvellement invalide le
refresh token précédent. Chaque exemplaire appelle le service toutes les 20 ms et renouvelle le jeton quand il expire
bientôt. Les durées sont ramenées à l'échelle du PoC : un jeton d'accès de 3 s au lieu d'une heure, et un
renouvellement 1 s avant l'expiration au lieu d'une minute.

Trois scénarios :
- **verrou** : la règle de l'ADR, `SELECT … FOR UPDATE` sur la Subscription pendant tout le renouvellement ;
- **sans verrou** : le contrôle, la même chose sans verrou ;
- **verrou, puis révocation** : l'utilisateur retire l'accès chez le fournisseur au bout de 5 s.

## Limites

- Le faux fournisseur tourne dans le même processus : aucune latence réseau réelle, ni limite de débit.
- Les jetons ne sont pas chiffrés (SEC-CRYPTO, #75), et une seule Subscription est testée.
- La session des clients et la liaison OIDC ne sont pas testées.
- Le détecteur de courses de Go (`-race`) n'a pas tourné : l'image Alpine n'a pas le compilateur C qu'il demande.

## Lancer

```bash
git fetch origin
git switch spike/token-refresh
spikes/token-refresh/test.sh
```

Il faut Docker, avec les images `postgres:17-alpine` et `golang:1.27-alpine`. Le module `pgx` est téléchargé au
premier lancement. Les conteneurs et le réseau sont supprimés à la fin, et aucun port n'est exposé. Le script sort en
erreur dès qu'un scénario ne se comporte pas comme annoncé. Un passage dure environ 50 s.

## Résultats

Date : 04/12/2026. Machine : AMD Ryzen 7 7735U, 14 Go de RAM, Docker 29.8.1, PostgreSQL 17.11, Go 1.27. Quatre
passages, avec les mêmes conclusions à chaque fois :

| Scénario | Appels en échec | Refresh token présenté deux fois | Renouvellements | État final |
| -------- | --------------- | -------------------------------- | --------------- | ---------- |
| Verrou, 20 s | 0 | 0 | 9 ou 10 | active |
| Sans verrou, 20 s | 0 | 1 à 7 | 1 | « à reconnecter » après 1,99 à 2,01 s |
| Verrou, révocation à 5 s | 0 | 0 | 2 | « à reconnecter » 7 à 16 ms après la révocation |

Dans le scénario de révocation, aucun exemplaire n'appelle plus le fournisseur une fois la Subscription « à
reconnecter » : 0 appel à `/token`, 0 appel à l'API.

## Ce que j'en conclus

Je retiens le **renouvellement à l'usage, sous verrou de ligne**. Le contrôle sans verrou a pesé le plus : à la
première expiration, plusieurs exemplaires présentent le même refresh token, un seul est accepté, et les autres
reçoivent `invalid_grant`. La Subscription passe alors « à reconnecter » alors que l'utilisateur n'a rien révoqué. Ça
arrive dès 2 s, à chaque passage.

Avec le verrou, il y a un seul renouvellement par expiration, et non un par exemplaire : 9 ou 10 en 20 s pour un jeton
de 3 s. Le nombre d'appels au fournisseur ne dépend donc pas du nombre d'exemplaires.

Le défaut que j'accepte : la ligne reste verrouillée pendant l'appel au fournisseur. Ici, cet appel prend quelques
millisecondes. Avec un vrai fournisseur lent, les autres appels de la même Subscription attendent, au plus le délai
HTTP.

La révocation est vue au premier appel refusé, en quelques millisecondes, et elle arrête tous les appels. Une
Subscription que personne n'utilise ne la verrait qu'au prochain run. C'est le prix du renouvellement à l'usage sans
vérification périodique.
