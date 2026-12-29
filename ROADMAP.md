# Feuille de route

Un mineur de version marque une étape franchie. Voir `CHANGELOG.md` pour la
clause du zéro.

**Les numéros ordonnent les dépendances, pas le calendrier.** Ils ne se
renumérotent jamais : une étape qui apparaît s'ajoute à la fin. Un bout de code
non écrit rend `errors.New("à implémenter : étape N")` avec ce numéro.

---

## 1 — Un vrai personnage

La chaîne tourne sur Retail et sur Forever, de l'API au STL, modèles lus dans
l'installation. Restent les autres éditions, et les cas que ces deux personnages
n'ont pas exercés.

À regarder, parce que rien ne les exerce encore :

- le repli sur wago.tools pour un modèle que le lanceur n'a pas téléchargé ;
- la pose debout quand l'animation est à part et non dans le squelette ;
- l'épaulière gauche quand elle diffère de la droite.

Livrée quand un personnage de Retail et un de Forever sortent reconnaissables,
équipement compris, et s'impriment sans réparation. Les trois autres éditions
sont l'étape 2.

## 2 — Classic, Era et Anniversary

Même confrontation pour les trois autres éditions. L'inconnue est l'apparence
détaillée : si l'API ne la publie pas, la fiche `.json` doit permettre de choisir
visage et coiffure à la main sans aller lire les tables.

Livrée quand chaque édition sort un personnage, avec ou sans apparence publiée.

## 3 — Les autres formes

Forme humaine des worgens et des dracthyrs. L'API rend les réglages des deux
formes ensemble ; seuls ceux de la première sont lus aujourd'hui.

Livrée quand une option choisit la forme.

## 4 — Les surfaces ajourées

Une mèche ou une frange est souvent une plaque pleine que la texture découpe par
transparence. Sans la texture, la plaque entière s'imprime.

Livrée quand la découpe se lit sur le maillage.

## 5 — Le familier du chasseur

Le familier de sortie se pose au sol, à côté du personnage, à la taille qu'il a
en jeu : c'est l'agrandissement final qui s'applique aux deux. L'écurie compte
jusqu'à seize bêtes dont cinq actives ; une seule est invoquée, et c'est elle
qu'on voit.

Livrée quand un chasseur sort avec son familier, tous deux reconnaissables.

---

## Hors périmètre

Couleurs et textures, poses et animations au choix, interface graphique,
génération des supports ou du G-code, montures. Et, quoi qu'il arrive, la
diffusion de modèles du jeu ou de maillages qui en sont tirés.
