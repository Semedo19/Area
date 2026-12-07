# PoC échec d'un nœud : nouvel essai, arrêt et rejeu

Décision : `docs/adr/0013-node-failure-semantics.md` (#25). Le PoC part de celui de la file de travail
(`spikes/work-queue`, ADR 0010) : même River, même PostgreSQL.

Il vérifie que les règles de l'ADR 0013 se tiennent avec River, sur un run de trois réactions `r1 → r2 → r3`.
`r2` affiche la clé publiée par `r1` (`{{ r1.message_id }}`). Les pannes sont programmées sur `r2`.

| Composant | Rôle dans le PoC |
| --------- | ---------------- |
| `cmd/worker` | exécute les runs : reprise au premier nœud non réussi, puis arrêt, nouvel essai ou mise en attente selon l'erreur ; arrêt sans rien exécuter si le nœud en échec a été supprimé (`node_removed`) |
| `cmd/connector` | faux connecteur **et** faux service extérieur. Il classe chaque erreur (temporaire ou définitive) avant de répondre au worker |
| `cmd/cli` | ce que feraient le planificateur et l'API : créer un run, rejouer, reconnecter (un run en attente d'un workflow désactivé est ignoré), rattraper les runs perdus (`sweep`) |
| `db/init.sql` | runs, étapes, journal des essais, et le faux service : effets produits (`fake_effects`) et pannes programmées (`fake_script`) |

Un **effet** est un message réellement posté par le faux service. Plus d'un effet pour un même nœud d'un même run est
un **doublon**.

## Limites

- Pas de trigger ni de condition : la règle « le nœud en échec n'est plus dans la branche prise » n'est pas testée.
- Le refus du rejeu d'un workflow **en pause** est écrit dans `cmd/cli`, mais aucun scénario ne le joue.
- La fenêtre de rétention des runs en attente (ADR 0010) n'est pas testée.
- Le rattrapage `worker_lost` est lancé à la main (`cli sweep`), pas par une tâche périodique.
- Le service extérieur est simulé : les codes réels de GitHub, Discord ou Gmail restent à vérifier dans chaque
  connecteur.
- Le PoC se connecte à PostgreSQL en superutilisateur, sans les rôles de l'ADR 0005.
- La substitution des key paths est réduite au texte (ADR 0009).
- Le `401` n'est pas simulé : le refus du jeton passe par `invalid_grant` ou par une Subscription déjà « à
  reconnecter » (scénario 6).
- Aucun scénario n'ajoute un nœud avant le nœud en échec, ne lance deux rejeux simultanés, ni ne reprend une tâche
  sur un run déjà terminé : les protections correspondantes sont dans le code, sans scénario qui les joue.

## Réglages

Politique de nouvel essai, en configuration (`.env`) : 4 essais par run (`RETRY_MAX_ATTEMPTS`), délai de 1 s
doublé à chaque essai (`RETRY_BASE_DELAY`, `internal/jobs`). Délai d'appel au connecteur : 2 s
(`CONNECTOR_TIMEOUT`), 30 s au scénario 8 pour avoir le temps de tuer le worker pendant l'appel. River : `JobTimeout`
15 s, `RescueStuckJobsAfter` 20 s.

## Lancer

```bash
cp .env.example .env
./test.sh
```

Le script supprime les conteneurs et les données du PoC à la fin. Un lancement complet prend environ trois minutes,
surtout à cause du scénario 8.

## Résultats

Machine : Windows 11, Docker Desktop (moteur 29.10.1).

- 06/12/2026 : deux lancements. Le premier s'est arrêté au scénario 6 sur un bug de `cmd/cli` (champs non exportés,
  que pgx ne remplit pas), corrigé ; les scénarios 1 à 5 ont donné les mêmes résultats aux deux lancements.
- 07/12/2026 : ajout des scénarios 6b et 6c, qui jouent la reprise d'un run en attente après une modification du
  workflow. Deux lancements complets : les scénarios 1 à 8 redonnent les mêmes statuts, étapes et effets. Les délais
  varient de quelques dixièmes de seconde, et l'abandon de la tâche au scénario 8 arrive après 13 à 33 s selon le
  moment où le worker est tué.

Les valeurs du tableau sont celles du 06/12, et du 07/12 pour 6b et 6c. La colonne « Section de l'ADR » donne la
section de l'ADR 0013 que le scénario vérifie.

| # | Scénario | Section de l'ADR | Résultat |
| - | -------- | ---------------- | -------- |
| 1 | `r2` : 503 deux fois, puis rétablissement | Classement des erreurs ; Exécution et nouvel essai | run réussi ; `r2` réussie au 3ᵉ essai, délais +1,1 s puis +2,2 s ; effets r1=1 r2=1 r3=1 |
| 2 | `r2` : salon supprimé (404) | Classement des erreurs ; Exécution et nouvel essai | run `failed` après **1** essai (`not_found`) ; `r3` `skipped` ; effets r1=1 |
| 3 | `r2` : 403 qui signale la limite de requêtes | Classement des erreurs | classé temporaire (`rate_limited`) ; run réussi au 2ᵉ essai |
| 3 | `r2` : 403 ordinaire | Classement des erreurs | classé définitif (`forbidden`) ; run `failed` après 1 essai |
| 4 | `r2` : 503 à chaque essai | Exécution et nouvel essai | run `failed` après **4** essais, délais +1,6 s, +2,1 s, +4,2 s |
| 4 | … cause supprimée, rejeu | Rejeu | rejeu accepté, run réussi ; effets r1=**1** r2=1 r3=1 |
| 5 | `r2` en échec (404), rejeu avec le workflow désactivé | Rejeu | refusé : « workflow désactivé » |
| 5 | … salon corrigé dans `r2`, workflow réactivé, rejeu | Rejeu | run réussi avec le **nouveau** salon ; effets r1=**1** |
| 5b | nœud en échec supprimé du workflow, rejeu | Rejeu | refusé : « le nœud en échec n'existe plus » |
| 6 | A : le fournisseur refuse le jeton de `r2` | Jeton refusé en plein run | run `held` après 1 essai (`token_revoked`), `r1` réussie ; Subscription « à reconnecter » |
| 6 | B : Subscription déjà « à reconnecter » | Jeton refusé en plein run | `held` (`subscription_to_reconnect`), sans appel au fournisseur |
| 6 | C : comme B, workflow réglé sur « ignorer » | Jeton refusé en plein run | `held` |
| 6 | … reconnexion | Jeton refusé en plein run | A et B reprennent à `r2` et réussissent, effets r1=**1** ; C passe `ignored`, **à moitié fait** (r1=1, pas de r2) |
| 6b | jeton refusé sur `r2` (« traiter »), workflow désactivé pendant l'attente, reconnexion | Jeton refusé en plein run | run `ignored` malgré « traiter », sans tâche River ; effets r1=1 |
| 6c | jeton refusé sur `r2`, `r2` supprimé pendant l'attente (désactiver, modifier, réactiver), reconnexion | Jeton refusé en plein run ; Rejeu | run `failed` sans appel au connecteur : `r2` `node_removed` (l'erreur d'origine `token_revoked` reste dans le message), `r3` `skipped`, effets r1=1 ; rejeu refusé |
| 7 | `r2` poste le message mais répond après le délai | Classement des erreurs | `timeout` réessayé, run réussi, effets **r2=2** : le doublon accepté par l'ADR |
| 8 | worker tué pendant le 4ᵉ et dernier essai | Run perdu par le worker | après 13 à 33 s selon les lancements, River marque la tâche `discarded` **sans rappeler le worker** : le run reste `running` |
| 8 | … `cli sweep` | Run perdu par le worker | run `failed` sur `r2` (`worker_lost`), `r3` `skipped` |
| 8 | … rejeu | Rejeu | run réussi ; effets r1=**1** |

## Ce que j'en conclus

Les règles de l'ADR 0013 tiennent avec River, sans compteur ni délai écrit à la main :
- une réaction réussie n'a **jamais** été refaite, ni par un nouvel essai (scénarios 1, 4) ni par un rejeu
  (scénarios 4, 5, 6, 8) : la reprise au premier nœud non réussi suffit ;
- les délais suivent la politique annoncée (1 s, 2 s, 4 s), avec une marge de 0,1 à 0,9 s ;
- le classement par le connecteur fait la différence entre deux 403 que le code HTTP seul confondrait ;
- `river.JobCancel` arrête bien une tâche sans nouvel essai : une erreur définitive coûte un seul appel ;
- le seul doublon observé est celui du délai dépassé (scénario 7), prévu par l'ADR et renvoyé à #136 ;
- un run en attente ne bloque pas la modification du workflow, et ne reprend ni sur un workflow désactivé
  (scénario 6b), ni sur un nœud supprimé (scénario 6c).

Le PoC a trouvé un trou, au scénario 8 : quand le worker meurt pendant le **dernier** essai, River abandonne la tâche
(`discarded`) sans rappeler le worker. Le run reste `running` pour toujours : il ne part pas en dead letter, ne se
rejoue pas, et bloque la modification du workflow (`409` de l'ADR 0007). Il faut un rattrapage. Le PoC le fait avec
`cli sweep` : un run « en cours » dont la tâche River est terminée ou absente passe `failed` sur le premier nœud non
réussi, avec le code `worker_lost`, et se rejoue ensuite normalement. L'ADR confie ce rattrapage à une tâche
périodique River exécutée par le worker : le PoC n'en prouve que la règle, pas le déclenchement périodique.

Autres points pour le vrai serveur :
- le résultat de chaque nœud doit être écrit **dès sa réussite** : c'est ce qui permet de reprendre sans refaire ;
- le worker ne doit prendre un run que s'il est `queued`, `retrying` ou `running` (`UPDATE … WHERE status IN …`
  dans `cmd/worker`), et le rejeu doit verrouiller le run (`FOR UPDATE` dans `cmd/cli`) : sans ces deux protections,
  une tâche reprise après un arrêt ou un double rejeu rappellerait le service ;
- un run ignoré après une pause peut rester à moitié fait (scénario 6, C) : l'historique doit montrer quels nœuds
  ont eu lieu.
