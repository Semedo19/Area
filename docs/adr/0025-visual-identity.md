# 0025. Identité visuelle : logo Relais, encre et accent indigo

- **Statut :** Accepté le 2026-12-27 (#293)
- **Date :** 2026-12-15
- **Décideurs :** Guillaume (client web), à valider par Lucas (client mobile), Orion et Thiago
- **Relations :** remplace la partie « couleurs » de l'ADR 0021 : le web n'emprunte plus les couleurs du mobile, les
  deux clients partagent cette identité. Angular Material (ADR 0021) reste la bibliothèque de composants.
- **Pourquoi un ADR :** l'identité visuelle fixe l'apparence des deux clients, et le sujet exige qu'ils restent
  cohérents. La changer engage donc aussi le mobile.

## Contexte

- Jusqu'ici, le web reprenait les couleurs générées par Flutter à partir de `Colors.indigo` (ADR 0021) : une palette
  Material standard, sans logo ni identité propre. Le produit ressemblait à un exemple Material.
- Le M3 se termine par une démonstration en direct et une défense. Une identité claire rend la démonstration
  lisible et le produit reconnaissable.
- Le sujet demande deux clients « cohérents visuellement » : un changement d'identité doit être appliqué aux deux.

## Options envisagées

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Nouvelle identité sobre, sur la même bibliothèque** : logo, encre presque noire, un seul accent indigo, police du système | un produit reconnaissable ; Angular Material et ses composants accessibles restent ; l'accent indigo reste dans la famille de couleur du mobile | le mobile doit adopter les mêmes couleurs ; les palettes du web sont à régénérer |
| Moderniser la mise en page sans changer les couleurs | aucun travail sur le mobile | pas de logo ni d'identité : le défaut de départ reste |
| Changer aussi de bibliothèque (CSS maison, Tailwind) | liberté totale de style | tous les écrans et leurs tests à reprendre, et l'accessibilité des composants à refaire, à quelques semaines de la fin |

## Décision

> AREA adopte une identité sobre et épurée, dans un esprit Apple légèrement futuriste, commune au web et au mobile.

- **Logo « Relais »** : un « A » dessiné comme un petit workflow. Le nœud indigo du sommet est le déclencheur, les
  deux nœuds du bas sont les réactions. Retenu parmi quatre pistes (Relais, Flux, Orbite, Lien) : il raconte le produit
  sans un mot et reste lisible dès 16 px.
- **Couleurs** :

  | Rôle | Clair | Sombre | Variable du web |
  | ---- | ----- | ------ | --------------- |
  | Accent (un seul) : logo, nœuds du builder, pastilles | `#5E5CE6` | `#7D7AFF` | `--area-accent` |
  | Encre | `#1D1D1F` | `#F5F5F7` | `--area-ink` |
  | Fond de page | `#F5F5F7` | `#000000` | `--area-canvas` |
  | Cartes | `#FFFFFF` | `#1C1C1E` | `--area-card` |
  | Texte secondaire | `#6E6E73` | `#A1A1A6` | `--area-muted` |
  | Filets et bordures, sans texte | `#D2D2D7` | `#38383A` | `--area-hairline` |
  | Texte posé sur l'accent (initiale de l'utilisateur) | `#FFFFFF` | `#000000` | `--area-on-accent` |
  | Accent en texte, sur une teinte claire de l'accent (pastille « Relié », option choisie) | `#4846C7` | `#A5A3FF` | `--area-accent-text` |

  Les deux dernières lignes existent pour le contraste : l'accent seul, sous du texte ou en texte sur sa propre teinte,
  descend sous 4,5 (WCAG AA). Avec elles, chaque texte dépasse 4,5 dans les deux thèmes (#293).

  Les composants Material (boutons pleins, cases, barres de chargement) prennent leurs couleurs dans des palettes
  Material 3 générées à partir de l'accent et de l'encre, dans `web/src/_theme-colors.scss`, à ne pas modifier à la main :

  ```bash
  cd web && npx ng generate @angular/material:theme-color --primary-color='#5E5CE6' --neutral-color='#1D1D1F'
  ```

  Ces palettes donnent deux teintes à reprendre telles quelles sur le mobile :

  | Rôle | Clair | Sombre |
  | ---- | ----- | ------ |
  | Fond des boutons pleins (`primary`, tons 40 et 80) | `#4D4AD5` | `#C2C1FF` |
  | État « À reconnecter » d'un service (`tertiary-container`, tons 90 et 30, texte tons 30 et 90) | `#FFD7F6`, texte `#7E0C7F` | `#7E0C7F`, texte `#FFD7F6` |

  Le générateur tire le magenta de « À reconnecter » de l'accent. C'est la seule couleur hors de la famille indigo : un
  service à reconnecter doit se voir dans la liste.

  Le mode sombre suit toujours le réglage du système.
- **Police** : celle du système (San Francisco sur les appareils Apple, Segoe UI, Roboto…). Rien n'est téléchargé
  chez un tiers.
- **Formes** : cartes à grands arrondis (24 px ; 28 px pour les trois grandes cartes de l'accueil), champs à 14 px,
  listes déroulantes à 16 px, boutons d'action en pilule, beaucoup d'espace, barre du haut translucide.
- **Mouvement** : les pages et les listes apparaissent en glissant, et le logo de l'accueil lance une onde. Toute
  animation s'arrête d'elle-même en moins de 5 s (WCAG 2.2.2), et le réglage « mouvement réduit » du système les coupe,
  sauf les barres de chargement.

Mise en œuvre :
- web : ticket #96, en commençant par la page d'accueil et l'en-tête ;
- mobile : à faire par Lucas, avec les mêmes couleurs dans le thème Flutter (`mobile/lib/app.dart`) et le même logo.

## Conséquences

- **Positives :**
  - un produit reconnaissable, avec un logo qui explique le modèle Action → REActions ;
  - un seul accent, donc moins de décisions de couleur écran par écran ;
  - Angular Material reste : les composants, leur accessibilité et les tests existants ne changent pas.
- **Négatives :**
  - **le mobile doit suivre.** Tant que Lucas n'a pas appliqué les nouvelles couleurs, les deux clients diffèrent,
    ce que le sujet reproche. Nous l'acceptons pour quelques jours, en le signalant pendant la démonstration si besoin ;
  - l'argument de l'ADR 0021 « mêmes couleurs que le mobile, gratuitement » ne vaut plus : la cohérence se maintient
    maintenant à la main, des deux côtés ;
  - les captures d'écran déjà faites pour la documentation et l'audit devront être refaites.
- **Neutres :**
  - la police du système varie d'un appareil à l'autre, alors qu'une police téléchargée aurait été identique partout.

## Preuve

- Les quatre pistes de logo comparées, en icône, sur fond clair et avec le nom : page de travail partagée par
  Guillaume avec l'équipe.
- Page d'accueil et en-tête refaits sur la branche de #96, vérifiés dans Chrome en clair, en sombre et à 390 px de
  large, sans erreur.
- Toutes les pages du web (13 écrans, dont le builder avec une condition), vérifiées le 25/12/2026 sur une stack
  lancée depuis la branche de #293, en 390, 820 et 1440 px de large : aucune ne déborde en largeur (#293, « Comment
  vérifier »).
