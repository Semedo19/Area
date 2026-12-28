# 0020. Hachage des mots de passe : Argon2id, paramètres de l'OWASP

- **Statut :** Accepté le 2026-12-11 (#189) ; complété par l'ADR 0032 : limite des tentatives
- **Date :** 2026-12-10
- **Décideurs :** Orion (proposition, #37), à valider par Thiago (base, SEC-DEPS), Guillaume (client web) et Lucas
  (client mobile)
- **Pourquoi un ADR :** l'algorithme fixe ce que coûterait à nos utilisateurs une copie de la table des comptes, et le
  format des hachés stockés. En changer après la mise en service obligerait à garder deux vérifications, ou à faire
  changer chaque mot de passe.
- **Relations :** cet ADR **tranche un point laissé ouvert** par l'ADR 0008 (« algorithme de hachage des mots de
  passe : #37 »).

## Contexte

- ADR 0008 : connexion locale par mot de passe, puis session opaque. Le contrat (`Credentials`) accepte un mot de
  passe de 8 à 128 caractères Unicode, et exige qu'il soit haché en entier : bcrypt s'arrête à 72 octets, alors que
  128 caractères peuvent faire 512 octets en UTF-8.
- Le contrat refuse un mot de passe hors de ces bornes comme incorrect, sans le hacher. Il ne distingue pas un compte
  inconnu d'un mauvais mot de passe (`invalid_credentials`).
- L'API tourne dans un conteneur, éventuellement en plusieurs exemplaires (ADR 0005). Chaque connexion hache une fois.
- ADR 0001 : Go. La bibliothèque standard ne propose que PBKDF2 (`crypto/pbkdf2`, depuis Go 1.24). Argon2, scrypt et
  bcrypt sont dans `golang.org/x/crypto`, maintenu par l'équipe Go.
- SEC-DEPS (Must) : chaque dépendance est surveillée.

## Options envisagées

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Argon2id** (`x/crypto/argon2`), 19 MiB, 2 passes, 1 voie | premier choix de l'OWASP et de la RFC 9106 ; la mémoire exigée freine les attaques par GPU ; aucune limite de longueur ; le format PHC porte les paramètres | 19 MiB par hachage en cours, donc à borner ; `x/crypto` ne fournit que la dérivation : le format PHC est à écrire |
| scrypt (`x/crypto/scrypt`), N = 2^17, r = 8, p = 1 | deuxième choix de l'OWASP ; aucune limite de longueur | 128 MiB par hachage avec les paramètres de l'OWASP ; pas de format standard des paramètres non plus |
| bcrypt (`x/crypto/bcrypt`), précédé de SHA-256 | le plus répandu ; format et vérification fournis | tronque à 72 octets : le pré-hachage est une construction maison (encodage, octets nuls) que l'OWASP met en garde contre ; peu de mémoire, donc moins résistant aux GPU |
| PBKDF2-HMAC-SHA256, 600 000 itérations (`crypto/pbkdf2`) | bibliothèque standard : aucune dépendance | aucune résistance par la mémoire ; l'OWASP ne le recommande que lorsque FIPS-140 est exigé |

## Décision

> Les mots de passe sont hachés par **Argon2id** (`golang.org/x/crypto/argon2`), avec la configuration minimale de
> l'OWASP : **19 MiB de mémoire, 2 passes, 1 voie**, un sel aléatoire de 16 octets et une clé de 32 octets. Le haché
> est stocké au **format PHC**, qui porte ses paramètres. L'API hache **au plus un mot de passe par cœur à la fois**.

- **format** : `$argon2id$v=19$m=19456,t=2,p=1$<sel>$<clé>`, sel et clé en base64 standard sans remplissage
  (`server/internal/auth/password.go`). La vérification relit les paramètres du haché : on peut relever ceux des
  nouveaux hachés sans rendre illisibles les anciens. La comparaison se fait en temps constant (`crypto/subtle`).
- **entrée** : le mot de passe est haché tel que reçu, en UTF-8, sur toute sa longueur, sans normalisation Unicode.
- **compte inconnu** : pour une adresse sans compte, ou un compte sans mot de passe (OIDC, ADR 0008), l'API vérifie
  quand même le mot de passe contre un haché factice. Le temps de réponse ne dit donc pas si l'adresse a un compte.
  Un mot de passe hors bornes est refusé sans hachage, comme le veut le contrat : ce temps-là ne révèle que la
  longueur, que l'appelant connaît déjà.
- **mémoire** : un sémaphore de `GOMAXPROCS` places borne les hachages simultanés. Go règle `GOMAXPROCS` sur la limite
  CPU du conteneur (depuis Go 1.25). La mémoire du hachage reste ainsi sous `GOMAXPROCS × 19 MiB`. Les requêtes en
  surplus attendent leur tour, jusqu'à la fin de leur contexte.
- **base** : la colonne `user_account.password_hash` refuse une valeur qui ne commence pas par `$argon2id$`. Un bug qui
  enregistrerait un mot de passe en clair échoue au lieu de passer inaperçu.

Raisons qui ont tranché :
- **Une copie de la table coûte cher** : chaque essai d'un attaquant exige 19 MiB de mémoire, ce que bcrypt et PBKDF2
  n'imposent pas.
- **Aucune troncature, sans construction maison** : les 128 caractères du contrat comptent tous.
- **Des paramètres qui évoluent** : ils voyagent avec chaque haché, donc les relever ne demande ni migration ni
  réinitialisation.

### Preuve

`BenchmarkVerifyPassword` (`server/internal/auth/password_test.go`) mesure une vérification : sur un AMD Ryzen 7
7735U, 17 ms et 19 Mio alloués, sur trois passages. Avec 16 cœurs, au plus 16 hachages ont lieu à la fois, soit
environ 320 Mio au pire.

| Test (`server/internal/auth`) | Montre |
| ----------------------------- | ------ |
| `TestHashPasswordTruncatesNothing` | 128 caractères de 2 octets (256 octets) : un mot de passe qui ne diffère que par son dernier caractère est refusé |
| `TestVerifyPasswordReadsTheParametersOfTheHash` | un haché aux paramètres plus faibles reste vérifiable |
| `TestVerifyPasswordRefusesAMalformedHash` | 13 hachés malformés ou d'un autre algorithme, tous refusés |
| `TestPostgresStoreRefusesAPasswordThatIsNotHashed` | la base refuse un mot de passe en clair |
| `TestLoginRefusesAnUnknownAccountLikeAWrongPassword` (`server/internal/api`) | même réponse pour un compte inconnu et un mauvais mot de passe |

L'égalité des temps de réponse entre compte inconnu et mauvais mot de passe découle du haché factice, mais n'est pas
mesurée.

Options écartées, pour ce projet :
- **scrypt** : une résistance comparable pour sept fois plus de mémoire par hachage.
- **bcrypt** : il faudrait défendre un pré-hachage maison pour tenir la longueur du contrat.
- **PBKDF2** : il éviterait une dépendance, mais une copie de la table se casserait bien plus vite sur GPU.

## Conséquences

- **Positives :**
  - une copie de `user_account` coûte à l'attaquant 19 MiB et environ 17 ms de calcul par essai et par compte ;
  - tout le mot de passe compte, quelle que soit sa longueur ;
  - les paramètres se relèvent sans migration.
- **Négatives :**
  - **une dépendance de plus**, `golang.org/x/crypto`, à surveiller pour SEC-DEPS. Elle vient de l'équipe Go et
    figurait déjà dans le graphe des modules ; PBKDF2 l'aurait évitée.
  - **un coût par connexion** : 17 ms et 19 MiB. Une rafale de connexions attend son tour au lieu d'épuiser la
    mémoire, mais ralentit toutes les connexions et occupe les cœurs de l'API. Seule une limite des tentatives (`429`
    du contrat, ADR 0032) empêche cet abus.
  - **un format écrit à la main** : `x/crypto` ne fournit que la dérivation. L'écriture et la lecture du format PHC,
    une quarantaine de lignes, sont à nous, et testées contre des hachés malformés.
  - **pas de normalisation Unicode** : un même mot de passe saisi avec des caractères composés autrement (« é » en un
    ou en deux points de code) ne correspond pas. Risque accepté : une normalisation devrait être identique sur le web
    et le mobile, et l'ajouter plus tard rendrait faux les hachés des mots de passe concernés.
  - **pas de re-hachage à la connexion** : un haché aux anciens paramètres le reste jusqu'au prochain changement de
    mot de passe. À écrire le jour où les paramètres changent.
- **Neutres :**
  - limite des tentatives (`429 too_many_requests`) : hors de cette décision, tranchée par l'ADR 0032 ;
  - confirmation des comptes (#79) et comptes OIDC (#80) : sans effet sur le hachage. Un compte OIDC n'a pas de haché
    (`password_hash` vide).

## Sources

- OWASP, [Password Storage Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html) :
  paramètres d'Argon2id, de scrypt, de bcrypt et de PBKDF2, mise en garde sur le pré-hachage de bcrypt.
- IETF, [RFC 9106, Argon2](https://www.rfc-editor.org/rfc/rfc9106).
- Password Hashing Competition, [PHC string format](https://github.com/P-H-C/phc-string-format/blob/master/phc-sf-spec.md).
- Go, [`golang.org/x/crypto/argon2`](https://pkg.go.dev/golang.org/x/crypto/argon2) et
  [notes de version de Go 1.25](https://go.dev/doc/go1.25) (`GOMAXPROCS` réglé sur la limite CPU du conteneur).
