# 0021. Composants et thème du client web : Angular Material

- **Statut :** Accepté le 2026-12-13 (#195) ; couleurs remplacées par l'ADR 0025 (identité visuelle)
- **Date :** 2026-12-11
- **Décideurs :** Guillaume (client web), Lucas (client mobile, couleurs partagées)
- **Relations :** précise l'ADR 0003 (bibliothèque de composants du client web ; le CDK y est déjà prévu pour le
  glisser-déposer du builder) et reprend les couleurs du client mobile de l'ADR 0004.
- **Pourquoi un ADR :** la bibliothèque de composants fixe l'apparence de tous les écrans du web, leur accessibilité et une
  dépendance de plus à surveiller. En changer après le builder voudrait dire reprendre chaque écran.

## Contexte

- Le sujet exige deux clients responsives, cohérents visuellement et intuitifs, au niveau WCAG AA.
- Le client mobile est en Flutter (ADR 0004), en Material 3, avec un thème généré à partir de la couleur indigo
  (`Colors.indigo`, `#3F51B5`), clair ou sombre selon le réglage du téléphone.
- Le client web est en Angular (ADR 0003). Ses premiers écrans (inscription, confirmation, connexion) n'avaient qu'une
  feuille de style minimale.
- Le builder, l'écran le plus complexe, est encore à faire : il demandera des listes, des menus, des boîtes de dialogue
  et des champs de formulaire accessibles au clavier.

## Options envisagées

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Angular Material** | Material 3, le même langage visuel que le mobile, avec les mêmes palettes ; `mat-form-field` relie seul les erreurs aux champs ; composants maintenus par l'équipe d'Angular | une dépendance de plus ; +43 Ko compressés au chargement (+232 Ko non compressés) ; un rendu « Google » si le thème n'est pas personnalisé |
| CDK et CSS maison | le CDK, déjà prévu par l'ADR 0003, fournit menus, boîtes de dialogue, listes et focus accessibles (`cdk/menu`, `cdk/dialog`, `cdk/listbox`, `cdk/a11y`), sans apparence imposée ; application plus légère | l'apparence, les champs de formulaire et leurs erreurs sont à écrire et à tester ; la cohérence avec le mobile se fait à la main |
| Tailwind CSS | mise en page rapide | un outil de build de plus ; aucun composant accessible fourni ; rien de commun avec le Material du mobile |

## Décision

> Le client web utilise **Angular Material**, avec un thème Material 3 dont les palettes reprennent les couleurs que le
> mobile produit réellement, clair ou sombre selon le réglage du système, et la police du système.

**Remplacé en partie par l'ADR 0025.** Angular Material, la police du système, le mode sombre et le contour de focus
restent. Ce qui suit sur les couleurs ne vaut plus : le web ne reprend plus les palettes du mobile, les deux clients
adoptent les couleurs de l'ADR 0025, et le thème est personnalisé au-delà de la couleur de base. Les passages concernés
sont marqués « (ADR 0025) ».

Raisons qui ont tranché :
- **Cohérence avec le mobile** : même langage visuel, mêmes couleurs, même suivi du mode sombre. Flutter
  (`colorSchemeSeed: Colors.indigo`) applique la variante `tonalSpot`, qui atténue la couleur de base ; le générateur
  d'Angular, lui, la garde telle quelle. Les palettes du web sont donc générées à partir des couleurs obtenues côté
  mobile (principale `#515b92`, tertiaire `#77536d` en mode clair), et non de la couleur de base `#3F51B5`.
  (ADR 0025 : c'est maintenant le mobile qui reprend les couleurs du web.)
- **Accessibilité fournie** : les champs relient leurs erreurs (`aria-describedby`), signalent les champs obligatoires
  (`aria-required`), et les boutons et menus gèrent le clavier et le focus.
- **Le builder** : listes, menus et boîtes de dialogue accessibles sont déjà disponibles.

Options écartées, pour ce projet :
- **CDK et CSS maison** : l'alternative la plus sérieuse, puisque le CDK fournit déjà les comportements accessibles.
  Il resterait à dessiner chaque composant et à écrire les champs de formulaire, avec leurs erreurs reliées : du temps
  pris au builder, et une apparence à rapprocher du mobile à la main.
- **Tailwind CSS** : il accélère la mise en page, mais ne fournit ni composant accessible ni lien avec le mobile.

Mise en œuvre :
- palettes générées par `ng generate @angular/material:theme-color --primary-color='#515b92'
  --tertiary-color='#77536d'` dans `web/src/_theme-colors.scss`, à ne pas modifier à la main (ADR 0025 : générées
  maintenant à partir de l'accent `#5E5CE6` et de l'encre `#1D1D1F`, commande dans l'ADR 0025) ;
- contour de focus visible sur les composants Material (`mat.strong-focus-indicators`, WCAG 2.4.7), qui retirent
  sinon celui du navigateur ;
- les couleurs viennent des variables du thème (`--mat-sys-*`), jamais de valeurs écrites en dur, pour que le mode
  sombre suive (ADR 0025 : aussi des variables `--area-*` de l'identité, définies une fois pour le clair et le sombre
  dans `web/src/styles.scss`) ;
- police du système plutôt qu'une police téléchargée : aucune requête vers un service tiers au chargement ;
- une erreur de champ s'affiche dès que le champ a été touché, et non après l'envoi du formulaire : un mot de passe vidé
  après un échec de connexion n'affiche pas « obligatoire ». En contrepartie, chaque formulaire appelle
  `markAllAsTouched()` à l'envoi, sinon un champ vide jamais touché n'affiche pas son erreur.

## Conséquences

- **Positives :**
  - le web et le mobile se ressemblent sans charte à tenir à la main (ADR 0025 : la cohérence se tient maintenant à la
    main, des deux côtés) ;
  - mode sombre automatique ;
  - composants accessibles pour le builder et l'audit WCAG AA.
- **Négatives :**
  - **application plus lourde** : 562 Ko au chargement (127 Ko compressés), contre 327 Ko (84 Ko) avant. Le seuil
    d'avertissement du build passe de 500 Ko à 700 Ko. Ce poids vient de ce qu'importe l'en-tête (barre d'outils, menu,
    boutons à bascule) ; les écrans, builder compris, restent chargés à la demande et ne comptent pas dans ce seuil.
  - **une dépendance de plus** (`@angular/material`, `@angular/cdk`) à surveiller (SEC-DEPS) et à monter en même temps
    qu'Angular.
  - **rendu proche des applications Google** : nous le personnalisons par la couleur de base et quelques variables, sans
    surcharger les composants. (ADR 0025 : le thème surcharge maintenant les jetons de plusieurs composants, par
    `mat.*-overrides` dans `web/src/styles.scss`, pour les arrondis, les fonds et les listes déroulantes.)
- **Neutres :**
  - si le mobile change de couleur de base ou de variante (`mobile/lib/app.dart`), les palettes du web sont régénérées
    à partir des nouvelles couleurs du mobile. (ADR 0025 : ne vaut plus, le sens est inversé.)
