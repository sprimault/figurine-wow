# figurine-wow

English: [README.md](README.md)

[![Vérification](https://github.com/sprimault/figurine-wow/actions/workflows/ci.yml/badge.svg)](https://github.com/sprimault/figurine-wow/actions/workflows/ci.yml)

Du nom d'un personnage de World of Warcraft à un STL fermé, prêt à trancher.
Retail, Classic et Forever, en un seul exécutable : ni Blender, ni visionneuse de
modèles, ni réparateur de maillage.

Apache 2.0 — [`LICENSE`](LICENSE), et [`THIRD-PARTY-NOTICES`](THIRD-PARTY-NOTICES)
pour ce que le binaire incorpore.

> [!IMPORTANT]
> Ce projet n'est ni affilié à Blizzard Entertainment, ni approuvé par Blizzard.
> Il ne contient aucun fichier du jeu. Les modèles qu'il lit appartiennent à
> Blizzard : une figurine se garde pour soi, elle ne se vend pas et son maillage
> ne se diffuse pas.

## État

**La chaîne tourne de bout en bout sur Retail et sur Forever** : API, lecture de
l'installation, pose, habillage et STL fermé. Elle reste par ailleurs éprouvée
par des tests sur des fichiers fabriqués.

Restent à confronter Classic, Era et Anniversary, le repli sur wago.tools pour un
modèle que le lanceur n'a pas téléchargé, l'épaulière gauche quand elle diffère
de la droite — et l'impression elle-même. La première étape de la
[feuille de route](ROADMAP.md) n'est donc pas close.

## Utiliser

L'API de Blizzard demande un client gratuit, à créer sur
<https://develop.battle.net>. L'outil le lit dans l'environnement :

```powershell
$env:BLIZZARD_CLIENT_ID = "..."
$env:BLIZZARD_CLIENT_SECRET = "..."

figurine-wow -jeu retail  "Nom-Royaume"
figurine-wow -jeu forever "Prénom Nom"
```

Ces deux variables peuvent aussi vivre dans un fichier `.env` du dossier
courant, une ligne `NOM=valeur` chacune, que `.gitignore` écarte :

```ini
BLIZZARD_CLIENT_ID=...
BLIZZARD_CLIENT_SECRET=...
```

Une variable déjà définie dans l'environnement l'emporte sur le fichier. Le
secret ne se passe jamais en option de la ligne de commande : il s'afficherait
dans la liste des processus et dans l'historique du terminal.

Deux fichiers en sortent, dans `characters/` que l'outil crée au besoin : la
fiche du personnage (`.json`) et le maillage (`.stl`). La fiche se corrige à la
main et se reprend sans repasser par l'API, avec
`-depuis characters/personnage.json`.

`-apercu` en ajoute un troisième : une planche en PNG qui met côte à côte le
modèle assemblé et le solide qu'on imprime, sous quatre angles — la face, les
deux profils, le dos. Ce que l'impression coûte en détail s'y lit sans ouvrir de
trancheur. Elle montre la géométrie seule, ni couleur ni texture.

`-page` montre les deux mêmes côtés, mais qu'on manipule : l'outil ouvre un
serveur sur une adresse locale, affiche son URL et attend `Ctrl+C`. La page fait
tourner, zoomer et déplacer les deux ensemble, au même angle. Elle n'écoute que
sur `127.0.0.1`.

Elle montre les textures du jeu sur l'équipement, sur le familier et sur le
corps. **La peau du personnage n'existe nulle part telle quelle** : le jeu
l'assemble à partir de la carnation, du visage, de la pilosité et d'une couche
par pièce portée, et l'outil refait cet assemblage.

Les pièces sans modèle propre — plastron, pantalon, bottes, gants — sont peintes
sur le corps, dans l'ordre où le jeu les superpose. Reste un manque, que le
journal nomme : les calques d'un mode de fusion non traité, un teint ou un
visage, sont écartés, le corps gardant sa carnation.

Le modèle du jeu est lisse : le rivet, le joint de plaque et le grain du cuir
sont peints, pas sculptés. L'outil les grave, en creusant la surface là où
l'image est plus sombre que son voisinage — un joint s'enfonce, un aplat reste
plat, quelle que soit sa teinte. La gravure n'enlève que de la matière, donc
elle n'ajoute aucun support à poser.

**Ce qui est plus fin qu'une cellule de la grille ne passe pas.** Sur une
figurine de quinze centimètres, un pixel de texture couvre deux à cent fois
moins qu'une cellule : les rivets disparaissent, l'échelle des plaques reste.
C'est aussi la profondeur qui décide de ce qui se voit : sous le millimètre,
le relief varie moins qu'une cellule et la figurine ressort lisse. `-relief` la
règle. Une pièce plus mince que le creux n'est pas percée — l'épaisseur
minimale s'applique après la gravure — mais elle perd sa forme, et le
dépassement se dit.

Le client ne sert qu'à lire le personnage : `-depuis` rejoue toute la chaîne sans
lui et sans réseau. Il n'est lié à aucun compte de jeu, et donne accès à tout
personnage que l'API publie — pas seulement aux vôtres.

| Option | Défaut | Rôle |
|---|---|---|
| `-jeu` | `retail` | `retail`, `classic` (progression), `era`, `anniversary`, `forever` |
| `-region` | `eu` | `eu`, `us`, `kr`, `tw` |
| `-hauteur` | `150` | hauteur du corps en mm, casque et armes en plus |
| `-epaisseur` | `1.5` | épaisseur minimale des parois en mm |
| `-resolution` | `0.3` | finesse du maillage en mm |
| `-relief` | `1.2` | profondeur de la gravure tirée des textures en mm, `0` pour une surface lisse |
| `-sans-armes` | | mains vides |
| `-sans-casque` | | retirer le casque, et rendre au crâne ce qu'il masquait |
| `-sans-cape` | | retirer la cape |
| `-sans-familier` | | ne pas poser le familier du chasseur |
| `-apercu` | | écrire aussi un PNG comparant le modèle et le solide |
| `-page` | | ouvrir une page locale où les deux tournent ensemble |
| `-installation` | `auto` | dossier de World of Warcraft ; `""` pour s'en passer |
| `-sortie` | `characters/` | fichier STL à écrire |
| `-depuis` | | reprendre une fiche enregistrée |

Les trois options de silhouette s'inscrivent dans la fiche, sous les clés
`sans_casque`, `sans_cape` et `sans_armes` : l'API ne publie nulle part qu'un
joueur masque son casque, donc la réponse vient de toi — et une fois donnée,
elle se relit avec la fiche sans être redemandée. Elles s'y écrivent aussi à la
main.

La fiche accepte aussi `race_de_repli`. Une édition qui ajoute une race lui
donne son propre corps, mais les objets n'ont de modèle que pour les races
d'origine : un casque disparaît alors, et l'outil nomme les races qui en ont un.
Mettre l'une d'elles sous cette clé lui fait emprunter ses modèles, ce qu'il
annonce à chaque pièce concernée.

`figurine-wow version` affiche la version installée.

### Ce que l'outil lit sur le réseau

- **l'API de Blizzard**, pour l'apparence du personnage ;
- **[wago.tools](https://wago.tools)**, pour les tables du jeu, et pour les
  modèles qui manquent à l'installation locale. Tout est gardé en cache, par
  version du jeu.

## Limites

- Un détail découpé dans la transparence d'une texture n'est pas repris : il
  manquerait une ouverture là où la figurine sort pleine. Ce qui est peint,
  lui, se grave. Les facettes sont courbées d'après les normales du modèle
  avant l'impression : un personnage du jeu tient en treize mille triangles et
  sortirait sinon taillé au couteau.
- Les surfaces sont gonflées d'une demi-épaisseur, soit 0,75 mm par défaut : c'est
  ce qui donne du corps aux capes et aux cheveux.
- Les creux internes sont refermés, et le trancheur n'a plus à les garnir de
  supports qu'on ne peut pas retirer. Seuls le sont ceux dont l'entrée est plus
  étroite que le rayon de comblage : le corps d'une créature, largement ouvert
  sous le ventre, reste creux là où un personnage sort plein. Les angles
  rentrants y gagnent un congé.
- Quand l'édition du jeu ne publie pas l'apparence détaillée, le visage et la
  coiffure sont ceux par défaut, et l'outil le dit.
- Les worgens et les dracthyrs sortent sous leur forme non humaine.

## Construire

```
make build     # binaire dans .tmp/
make test
make lint
```

Go suffit, le module n'a aucune dépendance. Voir
[`docs/construction.md`](docs/construction.md).

## Pour aller plus loin

- [`docs/conception.md`](docs/conception.md) — la chaîne complète, et ce que
  chaque choix écarte
- [`docs/go.md`](docs/go.md) — conventions de code et doctrine de test
- [`ROADMAP.md`](ROADMAP.md) — les étapes, et ce qui est hors périmètre
- [`CONTRIBUTING.fr.md`](CONTRIBUTING.fr.md) — ce sur quoi une contribution est
  jugée

Les règles d'habillage — les correspondances entre équipement et sections de
modèle, l'ordre de recouvrement des pièces, et les sections montrées par défaut
— viennent de [wow.export](https://github.com/Kruithne/wow.export), sous licence
MIT.
