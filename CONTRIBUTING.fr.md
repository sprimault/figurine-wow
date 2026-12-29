# Contribuer

English: [CONTRIBUTING.md](CONTRIBUTING.md)

## Avant d'écrire du code

Ouvrir une issue d'abord, pour tout ce qui dépasse une correction. La conception
est écrite dans [`docs/conception.md`](docs/conception.md) et fait foi : la
changer est une discussion, pas un correctif.

## Aucun fichier du jeu

**Ni modèle, ni table, ni texture, ni maillage tiré d'un personnage n'entre dans
ce dépôt**, pas même dans une issue. Un défaut se reproduit avec un identifiant
de fichier et une version du jeu, ou avec un fichier fabriqué par un test.

Une fiche `.json` porte le nom d'un personnage et son royaume : retirer les deux
avant de la joindre à une issue.

## Ce sur quoi une contribution est jugée

Les conventions de code et la doctrine de test sont dans
[`docs/go.md`](docs/go.md). Ce qui suit en est le résumé exigible.

- `make lint && make test && make race && make vulncheck && make sec` passent.
- Le maillage écrit est fermé, orienté, et chaque arête y est partagée par
  exactement deux triangles.
- Aucune dépendance : ni module Go, ni programme externe.
- Toute déclaration a sa documentation. Les commentaires disent *pourquoi*, ils
  ne paraphrasent jamais la ligne suivante.
- Pas de bannière, pas d'emoji décoratif, ni dans le code, ni dans les messages.

## Livraison

**Un lot, une branche, un commit.** La branche part de `master` à jour et se
nomme `<type>/<sujet>`, où le type est le préfixe conventionnel de son commit :
`feat/`, `fix/`, `docs/`, `chore/`, `test/`, `refactor/`. Elle retourne dans
`master` par une pull request.

**La documentation part avec le changement**, comme la section du
[`CHANGELOG.md`](CHANGELOG.md) : elle est relue en pull request, donc au moment où
elle compte.

**Un message dit ce qui change et pourquoi**, en quelques lignes. Le défaut est
le titre seul : un corps n'existe que s'il porte quelque chose que le titre ne
dit pas et que le diff ne montre pas.

## Langue

Les identifiants sont en anglais. La documentation est en français : godoc,
commentaires, messages d'erreur. Les options de la ligne de commande et les clés
de la fiche `.json` sont en français aussi, et ne changent pas sans raison : des
fiches enregistrées en dépendent.

Messages de commit en français d'abord, anglais ensuite, dans un seul texte
séparé par `***`. Jamais `---` : `git am` le traite comme un séparateur de patch
et tronque tout ce qui suit.

Les contributions en anglais sont bienvenues et ne sont pas soumises à la règle
bilingue.
