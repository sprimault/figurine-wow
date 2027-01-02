# Conception

**Ce document fait foi.** Un désaccord entre lui et le code est un défaut du
code.

## La chaîne

```
nom ─▶ fiche ─▶ identifiants ─▶ modèles posés ─▶ solide ─┬▶ STL
      blizzard   figurine        m2, figurine     stl    └▶ aperçu, page
                 gamedata        gamedata, casc             render, viewer
```

| Paquet | Rôle | Ne connaît pas |
|---|---|---|
| `internal/blizzard` | API Profile, fiche du personnage | les modèles |
| `internal/gamedata` | tables et fichiers du jeu, cache | leur contenu |
| `internal/casc` | archives d'une installation locale | le réseau |
| `internal/chunk` | lecture des fichiers binaires du jeu | ce qu'ils décrivent |
| `internal/blp` | textures du jeu | où elles se posent |
| `internal/m2` | modèles, squelettes, pose | l'équipement |
| `internal/figurine` | règles d'habillage, assemblage | les archives, l'impression |
| `internal/stl` | fermeture et écriture du maillage | le jeu |
| `internal/render` | vues en niveaux de gris d'un maillage | d'où il vient |
| `internal/viewer` | la page locale et la géométrie qu'elle demande | où elle est servie |

`internal/casc`, `internal/stl`, `internal/render` et `internal/blizzard`
n'importent aucun autre paquet du dépôt ; `internal/m2` et `internal/blp` n'en
importent qu'un, `internal/chunk`.

Ce paquet-là existe pour qu'il n'y ait **qu'une façon de lire un octet venu du
jeu**. Un modèle et une texture n'ont rien en commun, mais tous deux sortent du
disque de quelqu'un d'autre et peuvent être tronqués, chiffrés ou d'une autre
version : le premier débordement est mémorisé, les lectures suivantes rendent
des zéros, et l'erreur se teste une fois en fin de bloc au lieu de champ en
champ. Deux mécaniques voudraient dire deux façons de se tromper, et c'est sur
celle-ci que repose le refus de lire au-delà d'un bloc.

## La fiche

La fiche `.json` sépare ce qui demande un compte chez Blizzard de tout le reste.
Elle s'enregistre à chaque appel de l'API et se relit avec `-depuis` : changer de
hauteur ou retirer une cape ne redemande rien au réseau.

Elle part, avec le maillage, dans `characters/` sous le répertoire courant, que
l'outil crée au besoin : rien n'est à préparer avant le premier lancement, et
ces fichiers restent groupés au lieu de se mêler au reste. Un chemin donné à
`-sortie` prime, le dossier étant un défaut commode et non une contrainte.

Elle porte aussi `sans_casque`, `sans_cape` et `sans_armes`, que l'API ne donne
pas : le masquage d'une pièce est un réglage du client, et la pièce masquée
figure dans l'apparence comme les autres. La réponse ne venant que du joueur,
elle est enregistrée plutôt que redemandée — le drapeau correspondant s'inscrit
dans la fiche, et les reprises par `-depuis` n'ont plus à le redonner. Rien ne
rallume une pièce que la fiche éteint : le masquage est une propriété du
personnage, pas de la fois où on l'imprime.

Elle porte enfin `race_de_repli`, pour la même raison. Une édition qui ajoute
une race lui donne son propre corps sans dire de laquelle elle s'inspire : ni
colonne parente, ni repli déclaré, ni fichier de corps partagé. Les objets, eux,
n'ont de modèle que pour les races d'origine, si bien qu'un casque disparaît
faute de déclinaison. La ressemblance se voit à l'écran et nulle part dans les
tables ; la clé la déclare, et le modèle emprunté est annoncé. Faute de clé,
l'échec nomme les races qui ont un modèle, pour que le choix soit immédiat.

Elle porte aussi le familier, pour un chasseur : une route à part le donne, et
seule la classe 3 l'a.

Forever n'a pas de royaume : un personnage y est désigné par son prénom et son
nom. Il garde en revanche une région, que l'API exige et qui ne se devine pas :
elle ne sert pas les mêmes personnages de l'une à l'autre, et c'est la seule
cause qui reste quand un nom sans royaume ne répond pas.

La route `/appearance` donne l'essentiel. Quand l'édition ne la publie pas, le
profil et l'équipement prennent le relais, et la fiche porte `partiel` : le
visage et la coiffure sont alors ceux par défaut. L'API répond 404 pour un
personnage qu'elle ne connaît pas et 403 pour un espace de noms qu'elle refuse ;
ce qu'elle rend sur une route qu'une édition ne publie pas n'a pas encore été
observé. Le repli se tente donc dans les deux cas.

**Le compte ne sert qu'à cette étape.** Un nom de personnage n'a qu'une source,
l'API Profile, et elle est authentifiée par construction : apparence et
équipement sont des données adossées à un compte. Rien d'autre dans la chaîne
n'en demande — les tables et les fichiers du jeu viennent de l'installation ou de
wago.tools sans identifiant, et la fermeture du maillage ne parle à personne. Une
fiche écrite à la main fait donc tourner l'outil entier hors ligne, et c'est ce
qui reste quand l'API ne répond pas.

**Le jeton représente l'application, pas une personne.** Il est pris en
`client_credentials`, et les routes interrogées sont celles du profil public d'un
personnage, non la liste des personnages d'un compte. N'importe quel personnage
publié se lit donc, pas seulement les siens.

Deux façons de se passer du compte sont écartées. Lire la page de l'Armurerie
troquerait un contrat documenté contre une page qui change sans prévenir. Un
addon qui exporterait la fiche depuis le client ne couvrirait que les personnages
où l'on peut se connecter, et serait un programme de plus à maintenir là où
l'outil fait tout lui-même.

## Les tables et les fichiers

**Les tables viennent de wago.tools, en CSV.** Les lire dans l'installation
demanderait la description de chaque table pour chaque version, donc une seconde
source à tenir à jour.

**Les modèles viennent de l'installation d'abord.** Ce que sert wago.tools ne
correspond pas toujours à la version demandée, et un modèle dont le `.skin` vient
d'une autre version donne des indices hors limites. L'installation, elle, est
cohérente par construction. wago.tools reste le repli pour ce que le lanceur n'a
pas téléchargé, et pour une édition qui n'est pas installée.

Quand l'installation est là, sa version commande aussi celle des tables.

## Le corps

La race et le sexe donnent un `ChrModel`, qui donne le fichier du corps. Un
réglage peut le remplacer : c'est ainsi qu'un orc se tient droit.

Un corps contient toutes les coiffures, toutes les manches, toutes les bottes, en
sections numérotées `groupe × 100 + valeur`. Trois couches décident de ce qui
reste :

1. les valeurs d'usine, `01` le plus souvent ;
2. les réglages de l'écran de création ;
3. l'équipement, qui remplace les deux premières dans les groupes qu'il touche.

Le casque vient en dernier : il masque des groupes entiers, selon la race.

Quand deux pièces touchent un même groupe, la plus visible l'emporte, **sauf si
elle n'y change rien** : un plastron sans jupe laisse les jambes au pantalon.

## L'équipement

Un modèle d'équipement se pose de deux façons :

- **rigide**, sur un point d'attache : casque, épaulières, armes, boucle ;
- **souple**, en suivant le squelette du corps : robes, ceintures, bottes. Ses os
  sont reconnus par leur pivot et l'empreinte de leur nom, jamais par leur rang.

Une même pièce a une déclinaison par race et par sexe. La race commande, puis
celles dont elle emprunte les modèles, puis la déclinaison commune.

**Les éditions Classic ont un emplacement de plus**, celui de l'arme à distance,
là où Retail l'a fondu dans la main droite. Un arc s'y tient de la main qui ne
tire pas, une arme à feu et une arbalète de l'autre.

**Un emplacement que l'outil ne connaît pas se signale.** Bijoux et babioles
sont écartés par leur nom, un par un ; tout le reste parle. Écarter au contraire
tout ce qui n'est pas connu laisse disparaître sans un mot ce à quoi personne
n'a pensé, et c'est ce qui est arrivé à l'arme à distance.

**Le masquage d'une pièce n'est publié nulle part.** Un casque que le joueur
masque en jeu figure dans l'apparence comme les autres pièces, sans rien qui le
distingue. L'outil ne peut donc pas le déduire : `-sans-casque` et `-sans-cape`
sont la seule façon de retrouver la silhouette qu'on a sous les yeux. Le retrait
a lieu avant la lecture des tables, parce qu'une pièce commande aussi des
sections du corps : un casque retiré trop tard laisserait le crâne dégarni qu'il
masquait.

**Une pièce illisible est signalée et ignorée, un corps illisible arrête tout.**
Une épaulière absente se voit et s'explique ; une figurine sans corps ne sert à
rien.

Les surfaces uniquement lumineuses — halos, reflets — sont écartées : elles n'ont
pas de matière.

Chaque section garde par ailleurs le mode de fusion de sa matière, qui dit si
l'alpha de son image la taille ou n'est qu'un canal de plus. Rien de ce qui
s'imprime n'en dépend : c'est l'aperçu qui le lit, et une image posée pleine par
le jeu y trouait l'armure tant qu'on découpait sans distinction.

## Le familier

Un chasseur garde jusqu'à seize bêtes, dont cinq actives ; une seule est
invoquée, et c'est elle qu'on voit à côté de lui. C'est donc la seule qui
s'imprime.

Son modèle ne vient pas de l'équipement mais de la table des créatures. Son
échelle est celle du modèle et celle des bêtes apprivoisées, **et pas celle de
l'affichage** : la seconde remplace la troisième au lieu de s'y ajouter. Le jeu
normalise la taille d'un familier, et apprivoiser un rare surdimensionné n'en
donne pas un ; les multiplier rendrait des bêtes plusieurs fois plus hautes que
le joueur. **Un facteur nul vaut un** : la colonne est laissée à zéro sur les
créatures qu'on n'apprivoise pas.

Il se pose au sol, de côté, et les deux regardent dans la même direction. Ce
sol se mesure sur la surface courbée, et non sur les sommets des modèles : la
fermeture bombe chaque facette d'après les normales de ses coins, et le
renflement passe le millimètre sous une patte là où il est négligeable sous une
semelle. Prendre les sommets laissait le personnage en l'air d'autant une fois
la figurine posée. Aucune
mise à l'échelle ne les sépare : **l'agrandissement final s'applique aux deux**,
et c'est lui qui leur rend le rapport de taille qu'ils ont en jeu. La hauteur
demandée reste celle du personnage.

## La courbure

**Un modèle du jeu est taillé pour être vu de loin.** Un personnage complet tient
en treize mille triangles : ramené à quinze centimètres, chaque facette couvre
plusieurs millimètres, et la figurine sort taillée au couteau. Le jeu ne le
montre pas parce qu'il éclaire avec les normales par sommet, qui décrivent une
surface ronde là où la géométrie est plate.

Ces normales sont employées ici pour la géométrie et non pour l'éclairage. Chaque
facette est remplacée par le carreau de Bézier cubique qui passe par ses trois
sommets en y épousant leurs normales, puis découpée en facettes plus petites
posées sur ce carreau. Ce qui s'imprime suit la surface que le modèle
représente, au lieu des plans dont il est fait.

**La construction ne demande rien d'autre que la facette.** Deux facettes
voisines partagent leurs sommets, donc leurs normales, donc la même courbe le
long de leur arête commune : aucune ne doit connaître l'autre. C'est ce qui
permet de découper chaque facette indépendamment, d'autant plus qu'elle est
courbée, sans que des découpages différents ouvrent une fente — et de ne jamais
garder les millions de facettes produites, puisqu'elles sont reportées sur la
grille puis oubliées.

Le découpage s'arrête quand l'écart au carreau passe sous le pas de
quantification du champ. En deçà, deux écarts tombent dans le même niveau et
ressortent identiques : affiner ne changerait plus le maillage extrait. Ce pas
dépend de l'épaisseur demandée autant que de la résolution, et la tolérance le
suit ; une fraction de cellule manquerait cette dépendance, et s'est révélée
quatorze fois trop lâche.

Une facette dont les normales se contredisent — un modèle abîmé, un sommet
partagé entre deux surfaces qui se coupent — demanderait des milliers de
sous-triangles pour rien. La division est donc plafonnée, et sur une facette
très bombée c'est le plafond qui arrête le découpage avant la tolérance.

**Une arête vive n'est pas une courbe.** Sur la tranche d'une lame, les deux
bouts d'une arête portent les normales des deux faces opposées ; la courber
gonflerait l'arme en fuseau. Ce qui sépare les deux cas n'est pas l'écart entre
les normales — il vaut un angle droit sur une surface simplement très courbée,
comme un octaèdre qui prétend être une boule — mais l'inclinaison de la normale
dans l'axe de l'arête : elle y est parallèle sur une tranche, jamais sur un arc.
Le calcul ne tient qu'à l'arête, donc les deux facettes qui la partagent
concluent pareil et leur bord commun reste joint.

La planche d'aperçu montre le modèle d'origine à gauche et le solide à droite :
le gain s'y lit, puisque seule la colonne de droite passe par la courbure.

## Le maillage

Les surfaces du jeu sont ouvertes, se traversent, et n'ont pas d'épaisseur. Un
trancheur les refuse ou les remplit de travers.

L'assemblage est donc rééchantillonné. Chaque cellule d'une grille reçoit sa
distance à la surface courbée ; l'extérieur est ce qu'on atteint depuis le bord
sans approcher la surface à moins d'une demi-épaisseur, et **tout le reste est de
la matière**. Trois propriétés en découlent :

- les volumes fermés sont pleins ;
- une cape ou une mèche reçoit l'épaisseur demandée ;
- un trou plus étroit que l'épaisseur se bouche tout seul.

Le prix est un gonflement d'une demi-épaisseur. Réparer les surfaces d'origine
l'éviterait, mais aucune méthode ne le fait à coup sûr sur des morceaux qui se
traversent.

**Mais la première propriété ne vaut que pour les volumes fermés, et peu le
sont.** Les modèles du jeu sont des coques dont l'intérieur ne s'affiche jamais,
et beaucoup s'ouvrent quelque part : une patte de créature par l'arrière, un
torse par le cou. L'inondation entre par là et laisse la pièce creuse, quand la
voisine, fermée, sort pleine. Le trancheur garnit alors ces cavités de supports
qu'on ne peut plus atteindre une fois la pièce imprimée.

**La règle est donc : l'extérieur aussi détaillé que possible, l'intérieur
plein.** Ce qui est plein dans le fichier ne l'est pas dans la machine — un
solide sans cavité laisse le trancheur choisir son remplissage, là où une coque
creuse le lui retire.

Le vide subit pour cela une ouverture morphologique : une cellule ne reste vide
que si une boule d'un rayon donné la couvre sans mordre sur la matière, et si
cette boule peut rouler depuis le bord de la grille. Un creux dont l'entrée est
plus étroite que le rayon n'admet aucune boule venue du dehors, et se remplit.
Le résultat contient toujours la matière d'avant, jamais moins, donc la
fermeture du maillage reste acquise.

**Le rayon est une proportion de la figurine**, et non une mesure fixe : un
creux de modèle est une fraction de celui-ci, et un rayon absolu se comporterait
autrement à chaque taille demandée. Il est borné des deux côtés, et les deux
bornes se touchent presque. Trop petit, les cavités restent ouvertes ; trop
grand, les épaulières rejoignent le casque et les bottes se soudent au ras du
plateau. La marge de la grille s'élargit d'autant, faute de quoi aucune boule ne
tiendrait entre la figurine et le bord et tout se refermerait jusqu'à la face.

La contrepartie, elle, est inévitable : une boule qui longe une paroi n'atteint
pas le fond d'un angle rentrant, qui reçoit un congé de son rayon. C'est le seul
endroit où la méthode s'écarte du modèle.

**Un morceau qui ne tient à rien est relié au reste**, tant que l'écart reste
sous deux épaisseurs de paroi. Un modèle du jeu n'a aucune raison d'être d'un
seul tenant : la corde d'un arc, une lame rapportée, une boucle sont des
surfaces séparées que rien n'oblige à se toucher, puisqu'à l'écran il suffit
qu'elles se recouvrent. Ce qui passe inaperçu de loin donne une pièce en l'air
dans le trancheur.

Le comblement des creux ne peut pas s'en charger : il agit partout, et l'élargir
assez pour franchir l'écart souderait ailleurs des pièces qui doivent rester
distinctes. La soudure ne s'adresse qu'à un morceau qui ne touche rien, et ne
fait qu'ajouter de la matière, donc la fermeture reste acquise.

**Elle se fait partout où les deux se frôlent**, et non au seul endroit où ils
sont le plus proches. Une pièce détachée longe en général celle dont elle s'est
détachée : la partie libre de l'arc d'un chasseur côtoyait son bras sur trois
centimètres de haut. Un trait unique entre les deux points les plus proches la
tiendrait par un bout, donc en porte-à-faux, et quelques dizaines de grammes
appliquées à son extrémité suffiraient à le rompre. Répartie sur toute la
longueur du contact, la même matière ne travaille plus en flexion, et la pièce
paraît tenue plutôt que rapportée.

**Ce qui pose au sol n'est pas relié.** Une pièce qui descend jusqu'au plateau
s'imprime telle quelle, et c'est aussi ce qui distingue l'éclat de la pièce
qu'on a voulue séparée : le familier d'un chasseur se tient à quelques
millimètres de son maître, et rien d'autre ne dirait qu'il n'est pas un morceau
tombé de l'arme. Au-delà du seuil, le morceau reste séparé et se signale : une
épaulière réellement flottante vaut mieux annoncée que rattrapée par une barre
plus visible que le défaut.

**Un socle se pose sous la figurine** quand on le demande, et il n'est pas
demandé par défaut. Il apporte trois choses qu'aucune correction de pose ne
remplace : l'adhérence au plateau, là où un personnage ne tient que par deux
semelles de quelques dizaines de millimètres carrés ; une pièce unique, le
personnage et son familier cessant d'être des morceaux disjoints une fois pris
dans la même assise ; et la tenue à l'arrachement, une cheville de trois
millimètres y résistant mal.

Sa forme suit l'emprise au sol au lieu d'être choisie d'avance. Un chasseur et
son familier occupent trois cents millimètres de large : le disque qui les
circonscrirait serait deux fois trop grand, alors que l'enveloppe convexe de ce
qui touche le sol, dilatée d'une marge, serre au plus près quelle que soit la
pose. Ne comptent comme posés que les points à moins de cinq millimètres du
sol — assez pour prendre la semelle et la patte, pas assez pour qu'une arme
suspendue étale l'assise sur toute sa portée.

**Il monte au-dessus du plan de pose et noie le bas de la figurine**, de la
moitié de son épaisseur. Ce qui passe sous son dessus — un orteil, une griffe,
le bas d'un pan de tissu — cesse d'être en porte-à-faux, et ce sont là les
supports les plus pénibles à retirer, courts et logés dans des recoins. La
figurine ne bouge pas pour autant : c'est l'assise qui monte autour d'elle, et
la hauteur totale ne gagne que ce qui reste en dessous.

La moitié, et non un réglage de plus : en deçà, rien n'est gagné sur les
supports ; au-delà, il resterait sous les semelles moins que l'épaisseur
minimale d'une paroi.

**Il entre dans la soupe de facettes, avant la grille**, comme un volume
trianglé ordinaire. La solidification le fusionne avec les pieds par le même
chemin que le reste : pas de cas particulier, et la fermeture reste acquise par
construction. Le coller sur un maillage déjà fermé serait immédiat et romprait
l'invariant.

Le signalement des morceaux disjoints survit au socle, et c'est voulu : le socle
ne réunit que ce qui pose au sol, de sorte qu'une pièce réellement suspendue
continue de se compter à part.

**Son habillage travaille la surface, jamais le contour.** Quatre sont
proposés : le dessus plan, un quadrillage de joints, un bruit doux, et un flanc
en deux paliers. Une forme imposée — disque, hexagone — aurait été le choix
naturel et se paie en largeur : le contour suit l'emprise, et l'étendre à un
polygone régulier ajouterait des centimètres à une assise qui en occupe déjà
trente.

Un dessin se creuse et ne monte jamais. Le dessus du socle est le plan sur
lequel les semelles reposent ; une bosse y noierait une cheville et déplacerait
le contact, là où un creux ne touche à rien. Près du bord, le creux s'éteint sur
deux millimètres et demi, faute de quoi le dessus ne rejoindrait plus le haut du
flanc.

La surface est extraite par *surface nets*. La méthode produit une arête partagée
par quatre faces quand deux parties se touchent par un coin : ces cellules sont
comblées avant l'extraction, ce qui garantit un maillage que tout trancheur
accepte.

L'épaisseur vaut au moins deux fois la résolution. En deçà, une feuille pourrait
passer entre deux cellules et laisser l'extérieur entrer.

**La grille détache de la poussière** là où le modèle est plus fin qu'une paroi :
une pointe de cheveu, le bout d'un sabot, une lamelle devant un visage. Un
morceau dont une dimension n'atteint pas l'épaisseur est écarté, et leur nombre
est dit.

Le seuil porte sur la plus petite dimension, et non sur la plus grande, parce
que la solidification donne à toute pièce légitime au moins l'épaisseur demandée
dans les trois directions. Un morceau plus mince que cela ne peut être qu'un
fragment sectionné par la grille, dont les faces de coupe n'ont pas été
gonflées ; sa longueur ne le rend pas imprimable pour autant.

Les retirer ne touche pas à la fermeture, chaque morceau sortant fermé de la
grille. Et si tout passait sous le seuil, rien n'est retiré : mieux vaut un
fichier douteux qu'un fichier vide.

Affiner la grille recollerait ces fragments au corps au lieu de les détacher,
mais ne les rendrait pas imprimables : ils resteraient sous la buse, sans que
rien ne le dise. Les écarter en les comptant est le parti inverse, et c'est
celui que le troisième invariant commande.

## L'aperçu

`-apercu` pose, à côté du maillage, une planche en niveaux de gris : à gauche le
modèle assemblé, à droite le solide qu'on imprime, sur quatre lignes — la face,
les deux profils, le dos. Sans elle, regarder une figurine demande de l'ouvrir
dans un trancheur, et toute vérification coûte ce que coûte un trancheur.

Quatre angles et non un, parce qu'un seul ne montre pas ce qu'on cherche : une
arme couchée à plat ne se distingue pas d'une arme tenue tant qu'on regarde le
personnage de face.

Deux colonnes, parce que la question n'est pas seulement à quoi ressemble la
figurine, mais ce que l'impression lui coûte. À gauche le maillage tel
qu'assemblé, lisse et ouvert ; à droite ce que la grille et la solidification en
ont fait. Les deux colonnes partagent un cadrage unique et le même déplacement :
cadrée chacune sur son maillage, la plus petite serait agrandie pour remplir sa
case, et la planche mentirait sur la seule chose qu'elle prétend montrer.

Le rendu est calculé en Go. Le confier à une page demanderait quelques centaines
de lignes de JavaScript que les tests n'atteindraient pas, pour la même image ;
ici le calcul reste éprouvable, et il sert sans navigateur.

La projection est orthographique : on compare des proportions, qu'une
perspective fausse. Le cadrage se prend sur la sphère englobante et non sur la
silhouette. Celle-ci serre mieux, mais elle change à chaque degré de rotation :
la figurine enflerait en tournant, et deux vues qu'on compare cesseraient de se
superposer.

Les faces tournées de l'autre côté sont dessinées comme les autres, et la
lumière les traite de même. Les écarter ne coûterait rien sur un maillage fermé,
mais le même rastériseur montre les surfaces du jeu, qui sont ouvertes : une
cape se verrait percée de part en part.

L'aperçu ne porte ni couleur ni texture. Il montre la géométrie, c'est-à-dire ce
qui s'imprime, et rien de ce qui est peint.

## La page

`-page` ouvre un serveur sur une adresse locale et attend. La page y montre les
mêmes deux côtés, mais qu'on manipule : tourner, zoomer, déplacer, les deux
ensemble et sous le même angle.

**Le dessin est fait par le navigateur**, en WebGL, et c'est la seule part de
l'outil que les tests n'atteignent pas. Le choix vient d'une mesure : sur le plus
gros maillage d'essai, six millions sept cent mille triangles, le rastériseur
réparti sur tous les cœurs tient 152 ms par vue, soit trois images par seconde
pour les deux côtés — une diapositive, pas un objet qu'on manipule. Le coût est
dans la géométrie et non dans les pixels, si bien qu'aucun réglage ne le
rattrape, là où une carte graphique avale ces triangles sans se forcer.

Le serveur ne sert donc que la géométrie, en binaire et telle quelle. Il
n'ajoute aucun service à ceux que l'outil interroge déjà : il parle à la page
que l'outil a lui-même écrite, sur la machine où il tourne.

**L'écoute est sur 127.0.0.1**, et le port laissé au système. La page montre le
personnage de quelqu'un, et rien n'oblige à l'offrir au réseau du logement ou de
l'entreprise ; un port fixe, lui, se heurterait à ce qui tourne déjà.

Aucune bibliothèque n'est embarquée : les deux nuanceurs tiennent en quelques
lignes, et une bibliothèque de rendu serait une dépendance de plus à suivre,
exactement ce que le quatrième invariant écarte.

## Les textures

**Un modèle du jeu ne porte presque jamais ses propres images.** Il déclare des
natures — « ici une peau de personnage », « ici une texture d'équipement »,
« ici la première peau de créature » — et c'est ce qui l'emploie qui sait quel
fichier y poser. Une pièce d'armure tient la sienne de son affichage, un
familier de la créature qu'il est.

La figurine se découpe donc en **surfaces**, une par section de modèle, chacune
avec son image. C'est le découpage que le jeu impose, et aussi celui qu'attend
une carte graphique : un appel de dessin par image.

La texture d'équipement vient de la ressource que l'affichage de l'objet
désigne, les trois peaux de créature des variations de son affichage.

**La peau du personnage, elle, n'existe nulle part telle quelle** : le jeu
l'assemble à l'affichage. Le modèle donne une disposition, la disposition donne
une toile et les rectangles qui la découpent — le torse, la tête, un bras —, les
réglages du personnage donnent des matières, et chaque matière mène à un
fichier. Une table dit enfin dans quel ordre poser tout cela, et sur quelle
région.

Le découpage sépare la recette de sa réalisation. `internal/figurine` dit ce que
le personnage réclame : par nature de texture, la liste des calques avec leur
fichier, leur région et leur mode. La commande, qui décode déjà les `.blp`, les
empile par `internal/skin`. Faire composer l'habillage l'obligerait à manipuler
des pixels, ce qui n'est pas son objet.

**Un seul mode de fusion est traité, le report simple.** Les autres existent,
pour des effets de teinte dont aucune source ne publie la sémantique. Un calque
d'un mode inconnu est écarté et le journal le dit, plutôt que d'être approché :
une teinte devinée ne se distingue pas d'une teinte juste. Mais écarter un
calque n'est pas refuser la pile — le corps garde sa carnation quand son visage
manque, ce qui vaut mieux qu'un corps blanc.

**Une pièce portée peint souvent sur le corps lui-même.** Un plastron, un
pantalon, une botte n'ont aucun modèle : ils empruntent la forme du corps et
n'existent que par ce qu'ils y posent. Leurs calques viennent s'ajouter aux
autres, dans l'ordre des emplacements — une chemise sous un plastron, un
plastron sous des bracelets, une cape après tout le reste. Cet ordre ne se
déduit d'aucune table : c'est une règle du jeu, et elle est écrite comme telle.

Sans eux le personnage sortirait en sous-vêtements, ce qui se lirait comme un
défaut là où un corps sans couleur se lit comme une absence.

Une texture illisible n'arrête rien non plus : la surface sort sans couleur et
le manque se dit.

## La gravure

**Le modèle est lisse et l'image fait le détail.** Un rivet, un joint de
plaque, le grain d'un cuir : rien de cela n'est dans la géométrie du jeu, qui
n'a aucune raison de le porter puisqu'une carte graphique le peint. Une
figurine tirée de la seule géométrie sort donc étonnamment nue, et c'est ce qui
restait à gagner une fois la résolution cessant d'être le facteur limitant.

Le relief se grave dans le champ de distance, et non en découpant la géométrie
d'entrée. Le carreau est déjà subdivisé pour être échantillonné ; chacun de ses
points connaît ses coordonnées de texture, donc sa profondeur, et s'enfonce le
long de sa normale avant d'être reporté sur la grille. Rien n'est ajouté en
entrée, et la finesse du relief est exactement celle de ce qui s'imprime.

**C'est donc la tolérance de découpage qui décide de la finesse de la gravure**,
et pas seulement de la fidélité d'une courbe. Trop lâche, le relief est
échantillonné plus grossièrement que le motif qu'il porte, et une fourrure rayée
ressort en plis confus au lieu de ses rayures.

**La gravure ne fait qu'enlever.** Une bosse créerait un surplomb, donc un
support à poser pour un détail de surface ; un creux n'en crée aucun. C'est
aussi plus fidèle : sur une armure, ce qui se voit est en creux.

**Ce n'est pas la clarté de l'image qui se grave, mais son écart au voisinage.**
La clarté dit « cette zone est sombre », ce qui tient autant à la couleur qu'au
relief : un cuir noir se creuserait tout entier et un galon doré ressortirait
en marche. L'écart au voisinage dit « ici il y a une arête ». Une pièce unie,
claire ou sombre, sort alors lisse, et seuls ses joints s'enfoncent.

**Le voisinage se mesure sur trois échelles, et seulement là où la pièce est
peinte.** Un seul rayon ne suffit jamais : étroit, il ne trouve au milieu d'un
motif que le motif lui-même, l'écart est nul et il ne reste qu'un réseau de
filets d'un pixel, trop fins pour s'imprimer ; large, il retombe sur la clarté
brute et affaisse les aplats sombres. Les additionner grave le joint de la
plaque et le volume de la plaque. Et le voisinage ignore les pixels qu'aucune
facette ne lit : une toile de personnage est aux trois quarts vide, et moyenner
ce vide revient à comparer chaque point à du noir.

**Chaque carte est ensuite égalisée.** Sans cela une texture terne ne grave
rien là où une texture contrastée grave tout — un bracelet n'atteignait pas le
dixième du creux d'un torse —, et le creux moyen reste sous la cellule, donc
invisible. L'égalisation étale la masse de la distribution plutôt que ses
extrêmes : elle remonte le creux sans saturer. Forcer une pente le ferait, et
la carte deviendrait noire et blanche : la gravure ne ferait plus que des
marches, et des régions entières reculeraient en bloc au lieu d'être modelées.
Le relief naît de l'écart d'un point au suivant, jamais de la profondeur
moyenne. Les points qu'elle laisse à zéro y restent, faute de quoi une pièce
unie maigrirait de toute l'amplitude sans gagner un motif.

Le jeu ne publie aucune carte de hauteur : celle-ci vient de la luminance, donc
de l'ombrage que le graphiste a peint. C'est une habitude de métier et non une
règle, et l'approximation se voit là où une image peint un contraste sans
relief.

**La carte est d'abord moyennée à l'échelle de la grille.** Sur une figurine de
quinze centimètres, un pixel de texture couvre deux à cent fois moins qu'une
cellule selon les pièces. Un motif plus petit qu'une cellule ne devient pas un
petit creux : il devient du bruit, et la voxelisation tranche au hasard. Le
moyennage garde ce qui peut s'imprimer et jette le reste — ce qui veut dire que
les rivets ne passeront pas, et que ce qui ressort est l'échelle des plaques.

**La profondeur se mesure contre l'épaisseur des parois, mais le maillage n'y
risque rien.** L'épaisseur minimale s'applique à l'extraction, donc après la
gravure : une paroi ne peut pas sortir percée. Ce qu'une pièce plus mince que
le creux perd, c'est sa forme — ses deux faces s'enfoncent l'une vers l'autre
et la lamelle devient un jonc. La valeur par défaut reste en deçà de
l'épaisseur, et la dépasser se dit.

**Et la profondeur décide seule de ce qui se voit.** Une carte modelée ne fait
varier le relief que d'une fraction de son amplitude : sous le millimètre, ces
variations tombent en dessous de la cellule et la figurine ressort lisse,
quelle que soit la richesse de la carte. Aucun réglage de l'image ne rattrape
cela. C'est pourquoi l'épaisseur minimale par défaut est plus généreuse que ce
qu'une impression exigerait : elle est choisie pour qu'une gravure visible
tienne dedans, et non l'inverse.

**Ce qui s'imprime dépend donc des images**, ce qui n'était pas le cas avant la
gravure. Une texture absente ne coûte que son relief : la surface sort lisse, et
le manque se dit comme les autres.

Les `.blp` sont décodés puis envoyés à la page en PNG, que le navigateur sait
décoder lui-même. La planche en niveaux de gris, elle, les ignore : sa colonne
de droite montre le solide, qui sort d'une grille et n'a pas de coordonnées.
