# Conventions de code

Ce que ce dépôt attend d'un changement en Go, et pourquoi. Le découpage des
paquets est dans [`conception.md`](conception.md).

## 1. Aucune dépendance

Bibliothèque standard, et rien d'autre : ni module, ni programme externe appelé
en sous-main. C'est ce qui permet de tout compiler depuis une seule machine et de
n'avoir rien à installer. Une exception se discute avant de s'écrire.

## 2. La configuration entre par `cmd/`

Drapeaux et variables d'environnement sont lus dans `cmd/figurine-wow/`. Aucun
`flag` ni `os.Getenv` dans `internal/`.

Le secret du client Blizzard vient de l'environnement, jamais d'un drapeau : `ps`
et l'historique du terminal l'afficheraient.

## 3. Lire un format binaire

Un fichier du jeu peut être tronqué, chiffré ou d'une autre version. La lecture
échoue, elle ne panique jamais.

- Une lecture passe par `reader`, qui mémorise le premier débordement et rend des
  zéros ensuite. L'erreur se teste une fois, à la fin du bloc.
- Un nombre d'éléments lu dans un fichier est confronté à la taille du bloc avant
  toute allocation.
- Une chaîne de renvois — alias d'animation, os parents — a une borne.
- Un décalage est relatif au début de **son** bloc, qui n'est pas toujours le
  début du fichier.

## 4. Erreurs

Message en français, minuscules, sans point final, avec ce qui a échoué :
`modèle 1011653 : section 4 hors des indices`. Une sentinelle est exportée quand
l'appelant doit distinguer le cas : `casc.ErrMissing`, `blizzard.ErrNotFound`.

Pas de `panic`, pas de `log.Fatal`. Un bout non écrit rend
`errors.New("à implémenter : étape N")`, où N renvoie à
[`ROADMAP.md`](../ROADMAP.md).

## 5. Écriture de fichiers

`0o600` pour un fichier, `0o750` pour un dossier. Un cas qui s'en écarte porte un
`#nosec` et sa raison, jamais un assouplissement global.

Un fichier de cache s'écrit sous un nom provisoire, puis se renomme : une
interruption ne laisse pas de fichier tronqué.

## 6. Documentation

Toute déclaration a sa godoc, fonctions de test comprises. Une ligne quand elle
est évidente, un paragraphe quand il y a une décision à retrouver. Dans les
corps, un commentaire dit pourquoi ; il ne paraphrase pas la ligne suivante.

Chaque fichier commence par l'en-tête de copyright et l'identifiant SPDX, séparés
du commentaire de paquet par une ligne vide.

---

## 7. Tests

### Aucun fichier du jeu

Les tests fabriquent leurs modèles, leurs tables et leurs archives. Un extrait
réel poserait une question de droits et ne dirait pas ce qu'il vérifie.

### Aucun accès au réseau

L'API de Blizzard et wago.tools sont imités par un serveur local. La suite passe
sans connexion et sans identifiants.

### Ce qui garde le projet

- **Le maillage est fermé.** Des amas de triangles tirés au hasard, chaque arête
  comptée. C'est la propriété que l'outil vend.
- **Le bon morceau au bon endroit.** Dans le personnage d'essai, chaque section
  est un triangle posé à une position qui l'identifie : ce qui manque et ce qui
  est en trop se lisent dans la figurine assemblée.
- **Le squelette sous ses trois formes** : dans le modèle, à part, et dérivé d'un
  parent avec une animation externe.

### Un test se vérifie en le faisant échouer

Un test qui n'a jamais échoué ne prouve rien. L'éprouver une fois, en cassant
volontairement ce qu'il garde.

### Ce que les tests ne prouvent pas

Les fichiers fabriqués suivent la compréhension du format, erreurs comprises.
Seul un vrai personnage tranche : c'est l'étape 1 de la feuille de route.
