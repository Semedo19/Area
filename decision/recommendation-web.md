# Recommandation — front web

## Framework choisi

**Angular** (105 / 125), à égalité avec React (105), devant Vue 3 (95). Source : `decision/matrix-web.md`, complétée par les spikes de #23.

## Les deux critères qui ont décidé

- **Sécurité côté client (poids 5), le critère décisif.** Angular assainit lui-même le HTML, les styles et les URL insérés, et fournit routeur, formulaires et client HTTP : moins de dépendances tierces à auditer. Vue n'assainit pas les URL : sa documentation renvoie à une bibliothèque tierce. Écart : 5 points sur React, 10 sur Vue.
- **Builder de workflows (poids 5).** Le sujet impose une chaîne linéaire avec au plus une condition : une liste réordonnable suffit, sans éditeur de nœuds visuel. Avec ce modèle, CDK `drag-drop` et Reactive Forms font passer Angular à 5 et React à 4, soit Angular 110, React 100.

## Compromis accepté

L'i18n officielle (`@angular/localize`) produit un build par langue et ne permet pas de changer de langue à chaud. On dépend donc de Transloco, une bibliothèque tierce. La prise en main est aussi la plus lente des trois (C7 : 3) : injection de dépendances, Observables, signals.

**Comment y survivre** : l'i18n est la première brique à poser. Le spike Angular a buté dessus, ses pièges sont documentés dans `spikes/angular/SPIKE.md`.

## Désaccord et arbitrage

Un membre défendait React : la même base de connaissances servirait au client mobile avec React Native, une seule techno front à apprendre.

**Tranché par la sécurité** : à égalité de total, l'équipe a donné la priorité au critère de plus fort poids. Le client web affiche du contenu venu des services tiers, et Angular le traite comme non fiable par défaut. La mutualisation avec le mobile reste un gain de prise en main, qui ne se paie qu'une fois.
