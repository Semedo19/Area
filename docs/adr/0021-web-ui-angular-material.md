# 0021. Composants et thème du client web : Angular Material

- **Statut :** Proposé
- **Date :** 2026-12-11
- **Décideurs :** Guillaume (client web), à valider par Lucas (client mobile)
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
| **Angular Material** | Material 3, le même langage visuel que le mobile ; thème généré depuis la même couleur, avec le même algorithme ; composants accessibles (rôles, focus, erreurs reliées aux champs) maintenus par l'équipe d'Angular | une dépendance de plus ; ~100 Ko de plus au chargement ; un rendu « Google » si le thème n'est pas personnalisé |
| CSS maison | aucune dépendance ; contrôle total ; application plus légère | chaque composant et son accessibilité sont à écrire et à tester ; la cohérence avec le mobile se fait à la main |
| Tailwind CSS | mise en page rapide | un outil de build de plus ; aucun composant accessible fourni ; rien de commun avec le Material du mobile |

## Décision

> Le client web utilise **Angular Material**, avec un thème Material 3 généré à partir de la couleur de base du mobile
> (`#3F51B5`), clair ou sombre selon le réglage du système, et la police du système.

Raisons qui ont tranché :
- **Cohérence avec le mobile** : même langage visuel, même couleur de base, même algorithme de palette, même suivi du
  mode sombre.
- **Accessibilité fournie** : les champs relient leurs erreurs (`aria-describedby`), signalent les champs obligatoires
  (`aria-required`), et les boutons et menus gèrent le clavier et le focus.
- **Le builder** : listes, menus et boîtes de dialogue accessibles sont déjà disponibles.

Options écartées, pour ce projet :
- **CSS maison** : il conviendrait à un site sans builder. Ici, écrire et rendre accessibles nous-mêmes menus, listes et
  boîtes de dialogue prendrait le temps du builder.
- **Tailwind CSS** : il accélère la mise en page, mais ne fournit ni composant accessible ni lien avec le mobile.

Mise en œuvre :
- palette générée par `ng generate @angular/material:theme-color` dans `web/src/_theme-colors.scss`, à ne pas modifier
  à la main ;
- les couleurs viennent des variables du thème (`--mat-sys-*`), jamais de valeurs écrites en dur, pour que le mode
  sombre suive ;
- police du système plutôt qu'une police téléchargée : aucune requête vers un service tiers au chargement ;
- une erreur de champ s'affiche dès que le champ a été touché, et non après l'envoi du formulaire : un mot de passe vidé
  après un échec de connexion n'affiche pas « obligatoire ».

## Conséquences

- **Positives :**
  - le web et le mobile se ressemblent sans charte à tenir à la main ;
  - mode sombre automatique ;
  - composants accessibles pour le builder et l'audit WCAG AA.
- **Négatives :**
  - **application plus lourde** : 559 Ko au chargement (127 Ko compressés), contre 327 Ko avant. Le seuil
    d'avertissement du build passe de 500 Ko à 700 Ko. Les écrans restent chargés à la demande, et le seuil sera revu si
    le builder le dépasse.
  - **une dépendance de plus** (`@angular/material`, `@angular/cdk`) à surveiller (SEC-DEPS) et à monter en même temps
    qu'Angular.
  - **rendu proche des applications Google** : nous le personnalisons par la couleur de base et quelques variables, sans
    surcharger les composants.
- **Neutres :**
  - une couleur de base changée doit l'être aussi dans le mobile (`mobile/lib/app.dart`), puis la palette du web
    régénérée.
