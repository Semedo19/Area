# 0032. Limite des tentatives par adresse du client et par e-mail visé

- **Statut :** Accepté le 2026-12-28 (#296) ; complété par l'ADR 0034 : les deux opérations du rattachement d'une
  identité, avec une session, partagent ces compteurs
- **Date :** 2026-12-28
- **Décideurs :** Orion (proposition et choix, #196), à valider par Thiago (compose, déploiement), Guillaume (client
  web) et Lucas (client mobile)
- **Pourquoi un ADR :** la clé choisie décide qui peut être bloqué, et par qui : une mauvaise clé laisse n'importe qui
  fermer le compte d'un autre, ou bloque tous les utilisateurs du web d'un coup. L'API doit aussi décider pour la
  première fois à quel proxy elle fait confiance, ce que chaque déploiement devra régler.
- **Relations :** cet ADR **complète** l'ADR 0020, qui borne les hachages simultanés mais pas les tentatives, l'ADR
  0029 (opérations OIDC) et l'ADR 0030 (e-mails de confirmation). Il remplit une des conditions que l'ADR 0028 pose
  avant la mise en ligne publique. Il applique l'ADR 0015 : stdlib d'abord, rien de personnel dans les logs.

## Contexte

- Le contrat déclare `429 too_many_requests` sur sept opérations sans session : inscription, renvoi du lien de
  confirmation, connexion web, connexion mobile, et les trois appels `POST` de la connexion OIDC. Le serveur ne le
  renvoyait jamais. Les deux clients affichent déjà un message pour ce code.
- Chaque connexion coûte un hachage Argon2id à l'API, environ 17 ms et 19 MiB (ADR 0020). Chaque inscription fait
  partir un e-mail vers une adresse choisie par l'appelant (ADR 0030).
- L'API est jointe de deux façons : en direct sur le port 8080 (mobile), et par le nginx du client web, qui ajoute
  l'adresse de son client à `X-Forwarded-For`. Vue de l'API, toute requête du web vient de la même adresse, celle du
  conteneur `web`. En direct, `X-Forwarded-For` est écrit par le client, qui y met ce qu'il veut.
- L'API est une instance unique (ADR 0028).

## Options envisagées

### Clé

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Adresse du client et e-mail visé** | arrête une machine qui essaie beaucoup de comptes, et beaucoup de machines qui visent un compte | deux compteurs à régler ensemble ; plusieurs adresses réunies peuvent bloquer un compte pour un temps |
| Adresse seule | le plus simple ; personne ne peut bloquer le compte d'un autre | une attaque répartie contre un seul compte n'est pas arrêtée |
| E-mail seul | pas besoin de connaître l'adresse du client | une seule machine bloque le compte de quelqu'un en quelques requêtes ; un mot de passe courant essayé sur beaucoup de comptes n'est pas limité |

### Compteurs

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Mémoire de l'API** | ni table, ni migration, ni dépendance ; une attaque ne coûte rien à la base | remis à zéro à chaque redémarrage ; faux avec plusieurs instances |
| Table PostgreSQL | survit aux redémarrages, partagée entre instances | au moins une écriture par tentative : l'attaque se reporte sur la base ; une purge à écrire |
| `golang.org/x/time/rate` | seau à jetons déjà écrit | un limiteur par clé : la table et sa purge restent à écrire ; une tentative déjà comptée ne se rembourse pas |

### Adresse du client

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Proxys de confiance (`TRUSTED_PROXIES`)** | l'en-tête n'est cru que s'il vient d'un proxy connu | une variable à régler selon le déploiement |
| Toujours croire `X-Forwarded-For` | aucun réglage | qui joint le port 8080 change d'adresse à chaque requête : plus de limite |
| Ne jamais le croire | rien à falsifier | un seul attaquant bloque la connexion de tous les utilisateurs du web |

## Décision

### Seuils

| Opérations | Par adresse du client | Par e-mail visé |
| ---------- | --------------------- | --------------- |
| `POST /auth/session`, `POST /auth/token` | 30 tentatives en 15 min, réussies ou non | 100 mots de passe refusés en 15 min |
| `POST /auth/register`, `POST /auth/confirm/resend` | 10 appels en 1 h | 30 e-mails en 1 h |
| `POST /auth/oidc/authorize`, `/session`, `/token` | 60 appels en 15 min | aucun : l'e-mail n'est pas connu avant la fin |

- Les opérations d'une même ligne partagent leurs compteurs : changer de client ne donne pas de tentatives de plus.
- **Le seuil par e-mail dépasse le double du seuil par adresse.** Une adresse épuise au plus deux fenêtres à elle
  pendant une fenêtre de l'e-mail : seule, elle ne peut donc jamais bloquer le compte de quelqu'un. En IPv6, cela vaut
  pour un réseau `/64`, pas pour un abonné qui en a plusieurs (voir « Conséquences »).
- Une connexion réussie compte pour l'adresse, parce qu'elle coûte un hachage, mais pas pour l'e-mail. Une inscription
  refusée (`409`, `422`) ne compte pas pour l'e-mail, puisque rien ne part.
- Un e-mail sans compte est compté comme les autres : le `429` ne dit pas si le compte existe.
- Une connexion web refusée pour son `Origin` ne compte pas.
- Ces sept opérations refusent un corps qui n'est pas annoncé en `application/json` (`400 invalid_request`), sans le
  compter. Une page d'un autre site peut faire envoyer du texte ou un formulaire par le navigateur de ses visiteurs, et
  épuiserait ainsi leur limite, ou celle d'un e-mail. Le JSON exige un accord préalable (CORS) que l'API ne donne jamais.
- `POST /auth/confirm` n'est pas limitée : le contrat n'y déclare pas `429` (voir « Conséquences »).
- Pas d'en-tête `Retry-After` : les clients affichent « Réessayez dans quelques minutes », et rien ne le lirait.
- Les seuils sont des constantes de `server/internal/api/limits.go`, sans variable d'environnement.

### Compteurs

- Une fenêtre par clé, ouverte par sa première tentative. Une tentative refusée ne la prolonge pas : personne
  n'attend plus d'une fenêtre.
- La tentative est comptée avant de vérifier le mot de passe, puis remboursée s'il est juste : des requêtes
  simultanées ne dépassent pas le seuil.
- L'e-mail est gardé sous forme d'empreinte SHA-256, sans tenir compte de la casse, comme le fait la base.
- Une adresse IPv6 est comptée par réseau `/64`, dans lequel un client change d'adresse à volonté. Un abonné reçoit
  souvent plus grand, un `/56` par exemple : il compte alors pour plusieurs clients.
- Au plus 100 000 clés par compteur, soit environ 10 Mo. Au-delà, une clé prise au hasard est oubliée : refuser les
  nouvelles bloquerait tout le monde.

### Adresse du client

- `X-Forwarded-For` n'est lu que si la connexion vient d'un réseau de `TRUSTED_PROXIES`. Il est lu de droite à gauche,
  jusqu'à la première adresse qui n'est pas un proxy : ce qui est plus à gauche a été écrit par le client.
- Le compose y met par défaut les réseaux privés (`10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`), d'où Docker tire
  l'adresse du conteneur `web`, différente d'une machine à l'autre. Hors du compose, aucun proxy n'est cru par défaut.

### Preuve

- `server/internal/api/limits_test.go` : chaque seuil à travers le routeur, l'adresse falsifiée, l'e-mail et l'adresse
  absents des logs, et `TestOneAddressCannotBlockAnEmail`, qui échoue si un seuil modifié rompt la règle du double.
- `server/internal/ratelimit/ratelimit_test.go` : fenêtre, remboursement, tentatives simultanées, mémoire bornée.

## Conséquences

- **Positives :**
  - une attaque par dictionnaire est arrêtée, et non plus seulement ralentie, depuis une machine comme depuis
    plusieurs ;
  - depuis une adresse, personne ne peut plus inonder une boîte d'e-mails, ni remplir `oidc_login` sans limite ;
  - une tentative refusée coûte moins d'une milliseconde et n'atteint pas la base.
- **Négatives :**
  - **plusieurs adresses réunies peuvent bloquer un compte**, au moins deux, pour 15 minutes à la fois. Les sessions
    ouvertes et la connexion avec Google continuent. Nous l'acceptons : sans ce seuil, une attaque répartie contre un
    compte n'aurait pas de limite.
  - **un seul abonné IPv6 peut suffire à bloquer un compte.** Un `/56` contient 256 réseaux `/64`, chacun avec sa propre
    limite : 100 mots de passe refusés, envoyés depuis quatre d'entre eux, bloquent le compte visé. La limite par
    adresse arrête donc mal un tel client ; restent la limite par e-mail et la borne des hachages simultanés (ADR 0020).
    Nous l'acceptons pour la même raison. Compter aussi par `/56`, avec un seuil plus haut, réduirait ce risque.
  - **deux adresses réunies peuvent aussi épuiser les 30 e-mails d'une adresse** : son propriétaire ne peut plus
    s'inscrire ni demander un lien pendant une heure, et l'attaquant peut recommencer. Un compte déjà confirmé n'est
    pas touché.
  - **`POST /auth/confirm` reste sans limite.** Qui s'inscrit avec sa propre adresse reçoit un lien valable 24 h, et un
    mauvais mot de passe ne le consomme pas : il peut faire hacher des mots de passe en boucle et ralentir les
    connexions des autres. La borne de l'ADR 0020 protège la mémoire, pas l'attente. Y ajouter `429` change le
    contrat, donc d'abord une PR à part.
  - **un mot de passe très courant reste trouvable** : 100 essais par quart d'heure font 9 600 par jour contre un
    compte. Un seuil plus bas rendrait le blocage d'un compte plus facile. Refuser les mots de passe les plus courants
    à l'inscription serait le vrai remède, hors de cette décision.
  - **des utilisateurs derrière la même adresse partagent leur limite** : école, entreprise, opérateur mobile. Onze
    inscriptions en une heure depuis une salle, et la onzième est refusée.
  - **un redémarrage de l'API remet les compteurs à zéro**, donc chaque déploiement. L'attaquant ne le provoque pas.
  - **plusieurs instances de l'API** autoriseraient chacune le seuil. Il faudrait alors des compteurs partagés.
  - **un client que l'API voit avec une adresse privée peut la falsifier**, en direct comme par nginx : il passe pour
    un proxy, et l'en-tête qu'il écrit est cru. La limite par adresse ne l'arrête plus, seule reste celle par e-mail.
    C'est le cas en local et sur le réseau de la machine.
  - **c'est aussi le cas d'un client d'Internet, si Docker remplace son adresse par celle de sa passerelle** (IPv6 vers
    un réseau IPv4, Docker sans privilèges) et que les ports `8080` ou `4200` sont ouverts. En ligne, il faut donc les
    fermer, comme l'ADR 0028 le prévoit avec Caddy, et que le proxy TLS remplace l'en-tête reçu au lieu de le
    compléter. À vérifier dans #113, en IPv4 et en IPv6, avec un en-tête falsifié.
- **Neutres :**
  - un `429` se voit dans la ligne `request served` de l'API, avec son statut et sa route, sans adresse ni e-mail ;
  - les opérations avec une session ne sont pas limitées, sauf les deux du rattachement d'une identité (ADR 0034).

## Sources

- OWASP, [Authentication Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Authentication_Cheat_Sheet.html) :
  limite des tentatives, risque de blocage du compte d'un autre.
- IETF, [RFC 6585](https://www.rfc-editor.org/rfc/rfc6585), §4 : `429 Too Many Requests`.
- nginx, [`$proxy_add_x_forwarded_for`](https://nginx.org/en/docs/http/ngx_http_proxy_module.html#var_proxy_add_x_forwarded_for).
