# PoC microservices : base partagée ou base par service

Question : `docs/architecture/questions/guillaume.md`. Décision : `docs/adr/0005-microservices.md`.

Deux services Go, `comptes` et `workflows`, lancés avec les mêmes tests dans deux modes :

- `shared` : une base PostgreSQL, un rôle par service, les deux tables reliées par une clé étrangère ;
- `separate` : une base par service, les services s'appellent en HTTP.

## Limites

- Les services connecteurs, planificateur et worker ne sont pas codés.
- L'option « un schéma par service » n'est pas testée.
- Trois lancements par mode, sans charge : la mémoire donne un ordre de grandeur.
- Le mode `separate` supprime les workflows par un appel direct. Un système d'événements se comporterait autrement.

## Lancer

```bash
cp .env.example .env
./test.sh shared
./test.sh separate
```

Le script supprime les conteneurs et les données du PoC à la fin. Ports utilisés : 18081 et 18082.

## Résultats

Date : 03/12/2026. Machine : AMD Ryzen 7 7730U, 15 Go de RAM, Docker 29.2.1. Trois lancements par mode, avec les mêmes
résultats fonctionnels à chaque fois.

| Test | Base partagée | Base par service |
| ---- | ------------- | ---------------- |
| 1. Supprimer un utilisateur | ses workflows disparaissent (clé étrangère) | ses workflows disparaissent (appel HTTP) |
| 2. Désactiver un utilisateur | lancement refusé (403) | lancement refusé (403) |
| 3. Supprimer pendant que `workflows` est arrêté | supprimé, 0 workflow restant | refusé (502), 1 workflow restant |
| 4. Arrêter la base (celle de `workflows` si séparée) | les deux services signalent la panne (503), puis repartent | seul `workflows` signale la panne (503), puis repart |
| 5. Lire les jetons, par rôle | refusé à `workflows` et à `comptes`, permis à `connecteurs` | non testé |
| Conteneurs et mémoire | 3 conteneurs, 33 à 42 Mio | 4 conteneurs, 55 à 57 Mio |

## Ce que j'en conclus

Je retiens la **base partagée, avec un rôle PostgreSQL par service**. Le test 3 a pesé le plus : avec la base
partagée, on peut supprimer un compte même si `workflows` est arrêté. Avec une base par service et un appel direct, la
suppression est bloquée. Le test 5 montre que partager la base n'oblige pas à partager les jetons.

Le défaut que j'accepte est celui du test 4 : si la base s'arrête, tous les services sont touchés. Avec une base par
service, la panne reste limitée.

Les tests 1 et 2 ne départagent pas les deux options. Ce PoC ne prouve rien sur le nombre de services : le découpage en
quatre repose sur les arguments de l'ADR 0005.
