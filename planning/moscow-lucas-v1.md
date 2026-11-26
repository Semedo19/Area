# MoSCoW — features additionnelles

Seuil du sujet : D ≥ 2 × M = **8 points** (M = 4).
Les Must visent **8 + 3 = 11 points** : 3 est la catégorie maximale du catalogue. Si une seule Must n'est pas livrée, quelle qu'elle soit, le seuil reste atteint.

Catégories : 1 = Small, 2 = Medium, 3 = Large.

## Must have — 11 points

| Id | Sujet | Pts | Pourquoi |
|---|---|---|---|
| SYS-OBS | Observability | 3 | Le mobile doit montrer ce que les workflows ont fait : l'historique des runs est nécessaire de toute façon. Il devient le store unique pour l'historique, les métriques et le dashboard. |
| ENG-EXT | Extensible connectors | 2 | Recoupe le socle : endpoint de découverte, pas de catalogue codé en dur côté client. Ajouter les Services demandés (S ≥ 5) coûte moins cher. |
| SEC-CRYPTO | Encryption at rest | 2 | Les jetons OAuth2 délégués sont stockés pour que les hooks tournent. C'est la donnée la plus sensible du produit. |
| ENG-ADR | Architecture decision records | 1 | Les ADR sont déjà attendus au bootstrap et au M1. |
| SYS-HEALTH | Health checks | 1 | Indique quelle dépendance tombe dans la stack Docker Compose. Le coût est faible. |
| SYS-SECRETS | Secrets management | 1 | Prolonge la règle des secrets uniquement par variables d'environnement, avec un `.env.example` complet. |
| SEC-DEPS | Dependency scanning | 1 | S'ajoute à la CI lint + tests + build exigée au M2, sur le serveur et les deux clients. |
| **Total** | | **11** | |

## Should have — 9 points

| Id | Sujet | Pts | Pourquoi |
|---|---|---|---|
| ENG-ASYNC | Asynchronous execution | 3 | Un partenaire lent ne bloque plus le serveur. Les hooks profitent d'un worker séparé. |
| ENG-RETRY | Retries and idempotency | 2 | Les API tierces échouent de façon transitoire. Évite qu'une REAction produise son effet en double. |
| SEC-SSRF | SSRF protection | 2 | Couvre toute REAction qui appelle une URL fournie par l'utilisateur (webhook, requête HTTP). |
| SYS-BACKUP | Backup and restore | 2 | Démonstration simple. S'appuie sur SEC-CRYPTO pour les jetons présents dans les backups. |

## Could have — 9 points

| Id | Sujet | Pts | Pourquoi |
|---|---|---|---|
| SYS-RELEASE | Release automation | 2 | Images versionnées et rollback, en prolongement du déploiement automatisé exigé au M3. |
| SEC-AUTH | Authentication hardening | 2 | Rate limiting et callbacks OAuth/OIDC protégés, à démontrer aussi sur le mobile. |
| ENG-ADMIN | Administration area | 2 | Support sans accès à la base. Pointe vers les runs de SYS-OBS. |
| AI-NODE | Autonomous AI node | 3 | Ajoute un type de node à forte valeur. Bénéficie directement de l'interface commune d'ENG-EXT. |

## Won't have this time

| Id | Sujet | Pts | Pourquoi |
|---|---|---|---|
| SYS-K8S | Container orchestration | 3 | Docker Compose suffit au besoin. Une deuxième cible de déploiement est trop coûteuse. |
| ENG-TEMPLATES | Shareable templates | 3 | Format d'export versionné, plus import et liaison des subscriptions : gros morceau, surtout côté web. |
| SEC-THREAT | Threat modeling | 3 | Une chaîne d'attaque jouée de bout en bout avec des indicateurs de détection, coût élevé. |
| SEC-GDPR | Personal data compliance | 2 | Inventaire, export, suppression et rétention : beaucoup de transverse pour un gain limité. |
| AI-GUARD | Prompt injection defense | 2 | Démontrable sans modèle, mais n'a d'intérêt réel qu'une fois AI-NODE livrée. |
| AI-EVAL | Model evaluation | 2 | Exige AI-NODE : les deux comptent ensemble dans la sélection. |
| AI-MULTIMODAL | Multimodal inputs | 2 | Aucun cas d'usage audio ou image identifié parmi les Services envisagés. |
| AI-REVIEW | Human validation | 2 | Il faut suspendre les runs et les faire survivre à un redémarrage, ce qui pèse lourd sur le moteur. À reconsidérer si ENG-ASYNC est livrée. |
| AI-PROMPT | Prompt versioning | 1 | Sans prompt en production, il n'y a rien à versionner. |

## Récapitulatif

| Catégorie | Points | Domaines |
|---|---|---|
| Must | 11 | ENG 3 · SEC 3 · SYS 5 |
| Should | 9 | ENG 5 · SEC 2 · SYS 2 |
| Could | 9 | ENG 2 · SEC 2 · SYS 2 · AI 3 |
| Won't | 20 | ENG 3 · SEC 5 · SYS 3 · AI 9 |
