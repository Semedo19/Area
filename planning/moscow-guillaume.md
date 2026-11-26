# MoSCoW — proposition de Guillaume

Proposition personnelle, avant la mise en commun dans [moscow-project.md](moscow-project.md).
Les éléments imposés par le sujet (socle commun, B1 à B16) sont Must pour tout le monde
et ne sont pas repris ici.

**Rappel :** M = 4, il faut **D ≥ 8**, et une fonctionnalité non terminée vaut 0.

## Fonctionnalités additionnelles

### Must have

| Id | Fonctionnalité | Points |
| -- | -------------- | ------ |
| F1 | AI-NODE : nœud IA autonome | 3 |
| F12 | ENG-EXT : connecteurs extensibles | 2 |
| F13 | ENG-RETRY : relances et idempotence | 2 |
| TODO | une fonctionnalité à 1 point (ENG-ADR, SYS-HEALTH, SEC-DEPS ou SYS-SECRETS) | 1 |
| | **Total** | **8** |

### Should have

| Id | Fonctionnalité | Points |
| -- | -------------- | ------ |
| F20 | AI-PROMPT : versionnage des prompts | 1 |
| F15 | SEC-CRYPTO : chiffrement au repos | 2 |

### Won't have this time

| Id | Fonctionnalité | Pourquoi |
| -- | -------------- | -------- |
| F7 | AI-EVAL : évaluation de modèle | exige AI-NODE : 5 points sur une seule personne, trop concentré |

TODO : le reste du catalogue.

## Au-delà du minimum (L1 à L9)

### Could have

Des ajouts réalistes, peu coûteux, à faire seulement si les Must de la milestone en cours sont finis.

| Id | Élément | Poids | Pourquoi |
| -- | ------- | ----- | -------- |
| L8 | Troisième langue | 1 | peu coûteux une fois que les deux premières marchent |
| L4 | Notifications push sur mobile | 2 | pratique pour suivre ses workflows sans ouvrir l'app |
| L9 | Mode sombre / finition visuelle | 1 | aide la démo, sans remplacer les preuves techniques |

### Won't have this time

| Id | Élément | Pourquoi |
| -- | ------- | -------- |
| L1 | Builder en canvas glisser-déposer | long à coder et difficile à rendre accessible (WCAG AA) ; la liste d'étapes suffit pour les workflows du sujet |

TODO : L2, L3, L5, L6, L7.

## Justification

- **L'IA est essentielle pour un projet abouti.** Sans elle, une AREA ne fait que déplacer
  des données ou tester des conditions simples (« le sujet contient "urgent" »). Avec un
  nœud IA, un workflow comprend ce qu'il transporte : il classe un mail, résume un message,
  extrait une date. Le sujet insiste : chaque workflow doit faire gagner du vrai temps, et
  enchaîner des services juste parce que c'est possible n'apporte rien. C'est ce nœud qui
  rend la démo à 4 réactions vraiment utile, par exemple : nouveau mail → l'IA le classe →
  si c'est une réclamation, résumé sur Discord, ticket créé, réponse d'attente envoyée,
  ligne ajoutée dans un tableur.
- **Un bloc indépendant.** AI-NODE est un type de nœud comme les autres : il se développe
  derrière une interface, avec son implémentation déterministe, sans bloquer le reste de
  l'équipe ni dépendre d'un fournisseur d'IA.
- **3 points plutôt que 4.** La moyenne est de 2 points par membre. Prendre AI-NODE et
  AI-PROMPT en Must m'en aurait donné 4, la moitié de D. AI-PROMPT passe donc en Should,
  comme marge.
- **Un combo cohérent avec le reste de l'équipe.** ENG-EXT définit l'interface commune
  des nœuds, et le nœud IA prouve qu'on peut en ajouter un sans toucher au moteur.
  ENG-RETRY protège les appels au modèle contre les erreurs passagères, sans payer deux fois.
- **Deux domaines couverts** : IA et génie logiciel. SEC-CRYPTO en Should ajouterait la
  sécurité, et les jetons OAuth comme la clé d'API du modèle devront de toute façon être protégés.
- **Point de vigilance :** le nœud IA dépend du moteur de workflow et des clés `{{ ... }}`.
  L'interface d'un nœud doit être fixée tôt avec l'équipe.
