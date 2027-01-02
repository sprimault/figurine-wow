# Journal des versions

Le format suit [Keep a Changelog](https://keepachangelog.com/fr/1.1.0/).

SemVer avec la clause du zéro : **en `0.x`, rien n'est imposé**. Le mineur
marque une étape de [`ROADMAP.md`](ROADMAP.md), pas une rupture — tout le reste
s'accumule en correctif.

Un titre de section s'écrit `## [version] — date — titre`. La publication en tire
le nom et les notes de la version : ce qui est relu ici est ce qui sera lu sur la
page des versions. **Une section absente arrête la publication.**

La section en cours s'écrit `## [Non publié]`, et chaque lot y ajoute ce qu'il
change. Elle prend son numéro et sa date au moment du tag.

Chaque section est **bilingue, français d'abord, séparé par `***`**. Ce préambule
reste en français : il n'est jamais publié.

## [Non publié]

### Ajouté

- Lecture d'un personnage par l'API de Blizzard, pour Retail, Classic, Era,
  Anniversary et Forever, avec repli sur l'équipement quand l'apparence n'est pas
  publiée.
- Lecture des modèles dans l'installation du jeu, avec repli sur wago.tools.
- Assemblage du corps, de l'armure et des armes, en pose debout.
- Un morceau qui ne touche rien est relié au reste quand l'écart reste sous deux
  épaisseurs de paroi. Les surfaces d'un modèle du jeu n'ont pas à se toucher,
  il leur suffit de se recouvrir à l'écran : une partie de l'arc d'un chasseur
  flottait à deux millimètres et demi du reste. La soudure suit toute la
  longueur où les deux se côtoient plutôt que leur seul point le plus proche,
  sans quoi la pièce tiendrait en porte-à-faux. Ce qui pose au plateau n'est pas
  relié, et ce qui est trop loin reste signalé.
- Un socle sous la figurine, par `-socle` en millimètres ; aucun par défaut. Sa
  forme suit l'emprise au sol plutôt qu'un disque qui la circonscrirait, et il
  entre dans le maillage avant la solidification, si bien que le personnage et
  son familier sortent d'une seule pièce. Il noie le bas de la figurine de la
  moitié de son épaisseur : un orteil ou une griffe n'est plus en porte-à-faux,
  et la hauteur ne gagne que ce qui reste dessous.
- Quatre habillages de socle, par `-socle-dessin` : `lisse`, `dalles`, `rocher`
  et `gradin`. Ils travaillent la surface et laissent le contour suivre
  l'emprise, un dessin ne coûtant ainsi aucune largeur.
- Maillage STL fermé, avec une épaisseur minimale.
- Les pièces dont le relief n'est qu'une texture sont nommées, au lieu d'être
  passées sous silence.
- Les éclats plus fins que l'épaisseur minimale sont écartés du maillage et
  comptés à part.
- Une animation de pose absente est signalée, au lieu de sortir une figurine
  bras écartés ou une arme dans une main ouverte.
- Un sommet qu'aucun os n'entraîne arrête le modèle, au lieu de le disloquer
  sans un mot.
- Un personnage introuvable nomme les causes possibles : l'API ne publie pas
  tous les personnages qu'on voit en jeu.
- `-sans-casque` et `-sans-cape` retirent une pièce que le joueur masque en
  jeu, ce que l'API ne publie pas. Le casque rend au crâne les sections qu'il
  masquait.
- Une ceinture réduite à sa boucle le dit : la sangle est peinte et n'a pas de
  forme à imprimer.
- Le familier de sortie d'un chasseur est posé au sol à côté de lui, à la taille
  qu'il a en jeu. `-sans-familier` le laisse de côté.
- L'arme à distance des éditions Classic, qui y a son propre emplacement, est
  désormais posée : un arc dans la main qui ne tire pas, une arme à feu et une
  arbalète de l'autre côté. Elle disparaissait sans un mot.
- Un emplacement d'équipement que l'outil ne connaît pas se signale, au lieu
  d'être écarté en silence comme un bijou.
- La fiche porte `sans_casque`, `sans_cape` et `sans_armes`. L'API ne publie
  nulle part qu'un joueur masque une pièce : la réponse vient du joueur, et elle
  s'enregistre au lieu d'être redemandée à chaque lancement.
- La fiche porte `race_de_repli`, pour les races qu'une édition ajoute : leurs
  objets n'ont de modèle que pour les races d'origine, et un casque disparaissait
  faute de déclinaison. L'échec nomme désormais les races qui en ont un, et le
  modèle emprunté est annoncé.
- `-apercu` écrit, à côté du maillage, une planche en PNG : à gauche le modèle
  assemblé, à droite le solide qu'on imprime, sous quatre angles — la face, les
  deux profils et le dos. Ce que l'impression coûte en détail se lit ligne par
  ligne. Juger une figurine demandait jusqu'ici de l'ouvrir dans un trancheur.
- `-page` ouvre une page locale où les deux tournent ensemble : rotation, zoom
  et déplacement, au même angle des deux côtés. L'écoute est sur 127.0.0.1
  seulement, sur un port choisi par le système, et dure jusqu'à Ctrl+C.
- Des découpes laissaient voir le fond à travers l'équipement dans l'aperçu.
  L'alpha d'une texture y taillait toujours la surface, alors que son mode de
  fusion le fait ignorer ; le mode est désormais lu. Le maillage n'en dépend
  pas.
- Le relief des textures est gravé dans le maillage. Le modèle du jeu est
  lisse : le rivet et le joint de plaque sont peints. La surface se creuse là
  où l'image est plus sombre que son voisinage, sans jamais ajouter de
  matière, donc sans support à poser. `-relief` règle la profondeur. Ce qui est
  plus fin qu'une cellule de la grille ne passe pas.
- L'épaisseur minimale des parois passe de 0,8 à 1,5 mm, pour qu'une gravure
  visible tienne dedans.
- La peau du personnage est composée. Elle n'existe nulle part telle quelle :
  le jeu l'assemble à partir de la carnation, du visage, de la pilosité et
  d'une couche par pièce portée. Les pièces sans modèle propre — plastron,
  pantalon, bottes, gants — y sont peintes dans l'ordre où le jeu les
  superpose. Sur un guerrier, les surfaces peintes passent de huit à
  vingt-deux sur vingt-trois. Un manque reste et se dit : les calques d'un
  mode de fusion non traité sont écartés.
- La table qui mène une section du modèle à son image était lue au mauvais
  décalage : on prenait les transparences, qui n'ont presque jamais qu'une
  entrée. Presque aucune section ne trouvait sa texture, et le journal n'avait
  rien à en dire. Il nomme maintenant la chevelure, les yeux et les bijoux, et
  signale la pièce d'équipement qui réclame une image sans l'obtenir. Le
  maillage ne change pas.
- Les creux internes sont refermés. Les modèles du jeu sont des coques ouvertes
  quelque part — une patte par l'arrière, un torse par le cou — et ces creux
  recevaient des supports qu'on ne peut plus retirer une fois la pièce
  imprimée. Les espaces que la figurine doit garder, entre deux bottes ou sous
  un bras, sont préservés ; un corps de créature, largement ouvert, reste
  creux.
- Les facettes du modèle sont courbées d'après les normales de leurs sommets
  avant d'être échantillonnées. Un personnage du jeu tient en treize mille
  triangles et sortait taillé au couteau ; il sort maintenant rond, sans qu'une
  arête vive comme le tranchant d'une lame s'en trouve émoussée.
- La page montre les textures du jeu sur l'équipement et sur le familier. La
  peau du personnage en reste dépourvue : le jeu la compose, et cette
  composition n'est pas encore faite. Le journal compte les surfaces peintes et
  dit, pour les autres, quelle image elles attendent.

### Modifié

- La fiche et le maillage sont écrits dans `characters/`, que l'outil crée au
  besoin, au lieu du répertoire courant. Un chemin donné à `-sortie` prime
  toujours.
- L'aperçu se dessine en bandes réparties sur les cœurs disponibles, et sort
  environ quatre fois plus vite.

### Corrigé

- Une lamelle détachée par la grille n'est plus annoncée comme une pièce à
  soutenir : un morceau dont une dimension n'atteint pas l'épaisseur est écarté
  comme un éclat, sa longueur ne le rendant pas imprimable. Une figurine sortait
  en neuf morceaux quand huit étaient des débris de moins d'un cinquième de
  millimètre d'épaisseur.
- Le découpage des facettes courbées s'arrête au pas de quantification du champ
  et non au quart d'une cellule, valeur quatorze fois trop lâche. Le relief tiré
  des textures était échantillonné plus grossièrement que le motif qu'il porte :
  la fourrure rayée d'un familier sortait en plis confus au lieu de ses rayures.
  La figurine met environ moitié plus de temps à se fermer.
- Le familier et son maître reposent sur le même sol. Il se mesurait sur les
  sommets des modèles, alors que la fermeture bombe chaque facette : sous une
  patte ce renflement passe le millimètre, sous une semelle il est négligeable.
  Le personnage sortait en l'air d'un millimètre, et ne tenait pas au plateau.

### Sécurité

- La chaîne d'outils Go est fixée à la 1.27.5, qui corrige quatorze failles de
  la bibliothèque standard.

***

### Added

- Character lookup through Blizzard's API, for Retail, Classic, Era, Anniversary
  and Forever, falling back to equipment when appearance is not published.
- Models read from the game installation, falling back to wago.tools.
- Body, armour and weapons assembled in a standing pose.
- A piece that touches nothing is joined to the rest when the gap stays below
  two wall thicknesses. A game model's surfaces need not touch, overlapping on
  screen is enough: part of a hunter's bow floated two and a half millimetres
  from the rest. The weld follows the whole length where the two run alongside
  each other rather than their single closest point, without which the piece
  would be held in cantilever. What stands on the plate is left alone, and what
  is too far away is still reported.
- A base under the figurine, through `-socle` in millimetres; none by default.
  Its shape follows the footprint rather than a disc circumscribing it, and it
  joins the mesh before solidification, so the character and its pet come out
  as a single piece. It sinks the bottom of the figurine by half its thickness:
  a toe or a claw no longer overhangs, and the height only gains what stays
  underneath.
- Four base designs, through `-socle-dessin`: `lisse`, `dalles`, `rocher` and
  `gradin`. They work the surface and let the outline follow the footprint, so
  a design costs no width.
- Closed STL mesh, with a minimum thickness.
- Pieces whose relief is only a texture are named instead of silently skipped.
- Specks thinner than the minimum thickness are dropped from the mesh and
  counted separately.
- A missing pose animation is reported, instead of producing a figure with its
  arms spread or a weapon in an open hand.
- A vertex no bone drives stops the model, instead of dislocating it silently.
- A character not found names the possible causes: the API does not publish
  every character that shows up in game.
- `-sans-casque` and `-sans-cape` drop a piece the player hides in game, which
  the API does not publish. Dropping the helmet gives the skull back the
  sections it hid.
- A belt that comes down to its buckle says so: the strap is painted and has no
  shape to print.
- A hunter's summoned pet is placed on the ground beside them, at the size it
  has in game. `-sans-familier` leaves it out.
- The ranged weapon of Classic editions, which have a slot of their own for it,
  is now placed: a bow in the hand that does not draw, a gun or crossbow on the
  other side. It used to vanish without a word.
- An equipment slot the tool does not know about is reported, instead of being
  dropped as silently as a ring.
- The sheet carries `sans_casque`, `sans_cape` and `sans_armes`. The API nowhere
  publishes that a player hides a piece: the answer comes from the player, and
  it is recorded instead of being asked again on every run.
- The sheet carries `race_de_repli`, for races an edition adds: their items only
  carry a model for the original races, and a helmet used to vanish for want of
  a variant. The failure now names the races that do have one, and a borrowed
  model is reported.
- `-apercu` writes a PNG sheet next to the mesh: the assembled model on the
  left, the solid that gets printed on the right, from four angles — front, both
  profiles and back. What printing costs in detail reads row by row. Judging a
  figure used to mean opening it in a slicer.
- `-page` opens a local page where both sides turn together: rotate, zoom and
  pan, at the same angle on each side. It listens on 127.0.0.1 only, on a port
  the system picks, and waits for Ctrl+C.
- Cut-outs let the background show through equipment in the preview. A
  texture's alpha always carved the surface there, while its blend mode makes
  it irrelevant; the mode is now read. The mesh does not depend on it.
- The textures' relief is engraved into the mesh. The game's model is smooth:
  the rivet and the plate seam are painted. The surface sinks where the image
  is darker than its surroundings, never adding matter, so no support to
  place. `-relief` sets the depth. Anything finer than a grid cell does not
  make it.
- Minimum wall thickness goes from 0.8 to 1.5 mm, so that a visible engraving
  fits within it.
- The character's skin is composed. It exists nowhere as such: the game
  assembles it from skin tone, face, hair and one layer per worn piece. On a
  Pieces with no model of their own — chest, legs, boots, gloves — are painted
  on it in the order the game stacks them. On a warrior, painted surfaces go
  from eight to twenty-two out of twenty-three. One gap remains and is
  reported: layers using a blend mode that is not handled are left out.
- The table leading a model's section to its image was read at the wrong
  offset: we took the transparencies, which almost never hold more than one
  entry. Hardly any section found its texture, and the log had nothing to say
  about it. It now names hair, eyes and jewellery, and reports the armour piece
  that asks for an image without getting one. The mesh is unchanged.
- Internal hollows are closed again. Game models are shells open somewhere — a
  paw at the back, a torso at the neck — and those hollows used to receive
  supports that cannot be removed once the piece is printed. The gaps the
  figure must keep, between two boots or under an arm, are preserved; a
  creature's body, wide open, stays hollow.
- The model's facets are curved from their vertex normals before being
  sampled. A game character holds thirteen thousand triangles and came out
  carved with a knife; it now comes out round, without blunting a sharp edge
  such as a blade's.
- The page shows the game's textures on equipment and on the pet. The
  character's own skin has none: the game composes it, and that composition is
  not written yet. The log counts the painted surfaces and says, for the
  others, which image they are waiting for.

### Changed

- The sheet and the mesh are written to `characters/`, which the tool creates as
  needed, instead of the working directory. A path given to `-sortie` still
  wins.
- The preview is drawn in bands spread over the available cores, and comes out
  about four times faster.

### Fixed

- A sliver the grid tore off is no longer reported as a part to support: a piece
  with one dimension below the wall thickness is dropped as a speck, its length
  not making it printable. One figurine came out in nine pieces when eight were
  shards less than a fifth of a millimetre thick.
- Curved facets are now split down to the field's quantisation step rather than
  to a quarter of a cell, a value fourteen times too loose. Relief taken from
  the textures was sampled more coarsely than the pattern it carries: a pet's
  striped fur came out as muddled folds instead of its stripes. Sealing a
  figurine takes about half as long again.
- A pet and its master now rest on the same ground. It was measured on the
  models' vertices, while sealing bulges every facet: under a paw that bulge
  passes a millimetre, under a sole it is negligible. The character came out a
  millimetre in the air, and would not stick to the plate.

### Security

- The Go toolchain is pinned to 1.27.5, which fixes fourteen standard library
  vulnerabilities.
