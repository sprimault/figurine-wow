// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

// Commande figurine-wow : du nom d'un personnage de World of Warcraft à un STL
// prêt à trancher.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"

	"github.com/sprimault/figurine-wow/internal/blizzard"
	"github.com/sprimault/figurine-wow/internal/casc"
	"github.com/sprimault/figurine-wow/internal/figurine"
	"github.com/sprimault/figurine-wow/internal/gamedata"
	"github.com/sprimault/figurine-wow/internal/render"
	"github.com/sprimault/figurine-wow/internal/stl"
	"github.com/sprimault/figurine-wow/internal/viewer"
)

// usage ouvre l'aide ; les drapeaux suivent, écrits par le paquet flag.
const usage = `Utilisation :
  figurine-wow -jeu retail  "Nom-Royaume"
  figurine-wow -jeu forever "Prénom Nom"
  figurine-wow -depuis personnage.json
  figurine-wow version

L'API de Blizzard demande un client (https://develop.battle.net), lu dans les
variables BLIZZARD_CLIENT_ID et BLIZZARD_CLIENT_SECRET, ou dans un fichier .env
du dossier courant.

Options :
`

// config porte les drapeaux une fois lus. Rien d'autre que ce fichier ne les
// connaît : internal/ reçoit ses paramètres.
type config struct {
	game, region, install, from, out string
	height, thickness, voxel, relief float64
	base                             float64
	design                           string
	noWeapons, noHelmet, noCloak     bool
	noPet, preview, serve            bool
	name                             string
}

// version est posée à la compilation par -ldflags.
var version = "dev"

// main ne fait que rendre le code de sortie : os.Exit n'exécute aucun defer.
func main() {
	os.Exit(start())
}

// start lit les drapeaux et rend le code de sortie : 2 pour un appel mal formé,
// 1 pour tout autre échec.
func start() int {
	var c config
	flag.StringVar(&c.game, "jeu", "retail", "retail, classic, era, anniversary ou forever")
	flag.StringVar(&c.region, "region", "eu", "eu, us, kr ou tw")
	flag.StringVar(&c.install, "installation", "auto", "dossier de World of Warcraft ; vide pour ne passer que par wago.tools")
	flag.StringVar(&c.from, "depuis", "", "reprendre une fiche déjà enregistrée au lieu d'interroger l'API")
	flag.StringVar(&c.out, "sortie", "", "fichier STL à écrire (par défaut, le nom du personnage sous characters/)")
	flag.Float64Var(&c.height, "hauteur", 150, "hauteur du corps en mm, casque et armes en plus")
	flag.Float64Var(&c.thickness, "epaisseur", 1.5, "épaisseur minimale des parois en mm")
	flag.Float64Var(&c.voxel, "resolution", 0.3, "finesse du maillage en mm")
	flag.Float64Var(&c.relief, "relief", 1.2, "profondeur de la gravure tirée des textures en mm, 0 pour une surface lisse")
	flag.Float64Var(&c.base, "socle", 0, "épaisseur en mm d'un socle sous la figurine, 0 pour aucun ; s'ajoute à la hauteur")
	flag.StringVar(&c.design, "socle-dessin", string(stl.Smooth), "habillage du socle : lisse, dalles, rocher ou gradin")
	flag.BoolVar(&c.noWeapons, "sans-armes", false, "ne pas mettre les armes en main ; s'inscrit dans la fiche")
	flag.BoolVar(&c.noHelmet, "sans-casque", false, "retirer le casque, comme le joueur qui le masque en jeu ; s'inscrit dans la fiche")
	flag.BoolVar(&c.noCloak, "sans-cape", false, "retirer la cape, comme le joueur qui la masque en jeu ; s'inscrit dans la fiche")
	flag.BoolVar(&c.noPet, "sans-familier", false, "ne pas poser le familier du chasseur à côté du personnage")
	flag.BoolVar(&c.preview, "apercu", false, "écrire aussi un PNG comparant le modèle et le solide, à côté du maillage")
	flag.BoolVar(&c.serve, "page", false, "ouvrir une page locale où les deux tournent ensemble, et attendre")
	flag.Usage = func() {
		fmt.Fprint(os.Stderr, usage)
		flag.PrintDefaults()
	}
	flag.Parse()
	c.name = strings.Join(flag.Args(), " ")
	if c.name == "version" {
		fmt.Println("figurine-wow", version)
		return 0
	}
	if (c.name == "") == (c.from == "") {
		flag.Usage()
		return 2
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, c); err != nil {
		fmt.Fprintln(os.Stderr, "erreur :", err)
		return 1
	}
	return 0
}

// logf écrit l'avancement sur la sortie d'erreur.
func logf(format string, args ...any) { fmt.Fprintf(os.Stderr, format+"\n", args...) }

// run enchaîne les étapes, de la fiche du personnage au fichier STL.
func run(ctx context.Context, c config) error {
	if c.height <= 0 {
		return errors.New("la hauteur doit être positive")
	}
	ch, err := character(ctx, c)
	if err != nil {
		return err
	}
	game, ok := blizzard.Games[ch.Game]
	if !ok {
		return fmt.Errorf("jeu inconnu : %s", ch.Game)
	}
	c.out = outputPath(c.out, ch)
	// La fiche part dans le même dossier que le maillage, donc une seule
	// création suffit aux deux écritures.
	if err := os.MkdirAll(filepath.Dir(c.out), 0o750); err != nil {
		return err
	}
	recordSilhouette(ch, c)
	if c.from == "" {
		sheet := strings.TrimSuffix(c.out, filepath.Ext(c.out)) + ".json"
		if err := writeSheet(sheet, ch); err != nil {
			return err
		}
		logf("fiche : %s", sheet)
	}
	if ch.Partial {
		logf("cette édition ne publie pas l'apparence détaillée : visage et coiffure par défaut")
	}
	switch {
	case ch.Pet != nil && !c.noPet:
		logf("familier : %s, %s", ch.Pet.Name, ch.Pet.Species)
	case ch.Class == blizzard.ClassHunter && ch.Pet == nil:
		logf("aucun familier de sortie : la figurine en sortira sans, comme le personnage")
	}

	cache, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	if c.install == "auto" {
		c.install = findInstall(game.Product)
	}
	src, err := gamedata.Open(ctx, game.Product, c.install, filepath.Join(cache, "figurine-wow"), gamedata.DefaultURL, logf)
	if err != nil {
		return err
	}
	logf("données : %s %s, %s", game.Product, src.Version, origin(src))

	// Le familier reste sur le seul drapeau : l'API le publie, donc son absence
	// se lit dans la fiche au lieu de s'y déclarer. Les trois autres y sont
	// parce que rien ne les y met.
	fig, err := figurine.Build(ctx, src, ch, figurine.Options{
		Weapons: !ch.NoWeapons, Helmet: !ch.NoHelmet, Cloak: !ch.NoCloak, Pet: !c.noPet,
	})
	if err != nil {
		return err
	}
	logf("%d triangles assemblés, fermeture du maillage…", fig.Count())
	return export(ctx, src, fig, ch.Name, c)
}

// sealRatio donne le rayon de comblage des creux à partir de la hauteur du
// corps : un millimètre pour les cent cinquante par défaut.
//
// La proportion plutôt qu'une mesure fixe, parce qu'un creux de modèle est une
// fraction de celui-ci. Un rayon d'un millimètre souderait les bottes d'une
// figurine de soixante exactement comme trois millimètres le font à cent
// cinquante. Au-delà du double de cette valeur, les épaulières rejoignent le
// casque ; en deçà, les pattes du familier restent ouvertes.
const sealRatio = 150

// bridgeWalls donne en épaisseurs de paroi l'écart jusqu'auquel un morceau
// isolé est relié au reste : trois millimètres pour le millimètre et demi par
// défaut.
//
// En épaisseurs plutôt qu'en millimètres, parce que c'est l'imprimabilité qui
// décide ici et non la taille du modèle. Qui demande des parois de trois
// millimètres imprime gros, et deux de ses parois restent la bonne mesure de
// ce qu'un pont peut franchir sans se voir.
//
// Deux et non davantage : au-delà, le pont devient plus long que large, donc
// plus visible que le défaut qu'il répare, et un morceau vraiment détaché vaut
// mieux signalé que rattrapé par une barre.
const bridgeWalls = 2

// export met la figurine à l'échelle, la ferme et l'écrit, puis la montre si on
// le demande.
func export(ctx context.Context, src *gamedata.Source, fig *figurine.Figure, name string, c config) error {
	scale := c.height / (fig.BodyMax - fig.BodyMin)
	box := newPaintbox(ctx, src)
	// La soupe se parcourt par surface et non par fig.All() : c'est la
	// surface qui porte l'image, donc la gravure.
	// Le maillage ne risque rien : l'épaisseur minimale s'applique à
	// l'extraction, donc après la gravure, et une paroi ne peut pas sortir
	// percée. Ce qu'une pièce plus mince que le creux perd, c'est sa forme —
	// ses deux faces s'enfoncent l'une dans l'autre et la lame devient un
	// jonc.
	if c.relief >= c.thickness {
		logf("gravure de %.1f mm sur des parois de %.1f : une pièce mince peut perdre sa forme",
			c.relief, c.thickness)
	}
	carve := reliefs(box, fig, scale, c.voxel)
	soup := make([]stl.Facet, 0, fig.Count())
	for i, s := range fig.Surfaces {
		for _, t := range s.Triangles {
			face := stl.Facet{UV: t.UV, Relief: carve[i]}
			for k := range 3 {
				// La mise à l'échelle est uniforme : elle déplace les
				// sommets sans tourner les normales.
				face.Points[k] = stl.Point(t.Points[k].Scale(scale))
				face.Normals[k] = stl.Point(t.Normals[k])
			}
			soup = append(soup, face)
		}
	}
	// Le socle entre dans la soupe comme un volume ordinaire : la
	// solidification le fusionne avec les pieds par le même chemin que le
	// reste, et la fermeture n'a pas de cas particulier à traiter.
	design, err := stl.ParseDesign(c.design)
	if err != nil {
		return err
	}
	if base := stl.Base(soup, c.base, design); base != nil {
		soup = append(soup, base...)
	}
	mesh, err := stl.Solidify(soup, stl.Params{
		Voxel:     c.voxel,
		Thickness: c.thickness,
		Seal:      c.height / sealRatio,
		Relief:    c.relief,
		Bridge:    bridgeWalls * c.thickness,
	})
	if err != nil {
		return err
	}
	if n := mesh.Prune(float32(c.thickness)); n > 0 {
		logf("%d éclats plus fins que %.1f mm écartés : l'imprimante ne les rendrait pas", n, c.thickness)
	}
	size, shift := mesh.Drop()
	f, err := os.OpenFile(c.out, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err = mesh.WriteTo(f); err == nil {
		err = f.Close()
	} else {
		_ = f.Close()
	}
	if err != nil {
		return err
	}
	logf("%s : %.0f × %.0f × %.0f mm, %d triangles", c.out, size[0], size[1], size[2], len(mesh.Triangles))
	if n := mesh.Parts(); n > 1 {
		logf("%d morceaux ne se touchent pas (épaulières flottantes, le plus souvent) : prévoir des supports", n)
	}
	if !c.preview && !c.serve {
		return nil
	}
	// Les deux côtés servent à l'image comme à la page : le modèle reçoit le
	// déplacement que Drop a appliqué au solide, pour qu'ils restent dans le
	// même repère.
	model, images := surfaces(box, fig, scale, shift)
	solid := render.Mesh{Points: mesh.Points, Triangles: mesh.Triangles}
	reportTextures(fig, model, images)
	if c.preview {
		png := previewPath(c.out)
		if err := writePreview(png, merge(model), solid); err != nil {
			return fmt.Errorf("aperçu : %w", err)
		}
		logf("aperçu : %s", png)
	}
	if c.serve {
		return serve(ctx, viewer.Figure{Name: name, Model: model, Solid: solid, Images: images, Size: size})
	}
	return nil
}

// character relit une fiche enregistrée, ou interroge l'API de Blizzard.
func character(ctx context.Context, c config) (*blizzard.Character, error) {
	if c.from != "" {
		raw, err := os.ReadFile(c.from)
		if err != nil {
			return nil, err
		}
		ch := &blizzard.Character{}
		if err := json.Unmarshal(raw, ch); err != nil {
			return nil, fmt.Errorf("%s : %w", c.from, err)
		}
		return ch, nil
	}
	if err := loadEnv(envFile); err != nil {
		return nil, err
	}
	id, secret := os.Getenv("BLIZZARD_CLIENT_ID"), os.Getenv("BLIZZARD_CLIENT_SECRET")
	if id == "" || secret == "" {
		return nil, errors.New("BLIZZARD_CLIENT_ID et BLIZZARD_CLIENT_SECRET doivent être définies, dans l'environnement ou dans un fichier .env")
	}
	name, realm := c.name, ""
	if game, ok := blizzard.Games[c.game]; ok && !game.Realmless {
		if name, realm, ok = strings.Cut(c.name, "-"); !ok {
			return nil, errors.New("préciser le royaume : \"Nom-Royaume\"")
		}
	}
	client := blizzard.NewClient(id, secret, c.region)
	ch, err := client.Character(ctx, c.game, strings.TrimSpace(name), realm)
	if err != nil {
		return nil, err
	}
	// Le familier est un supplément : son absence ne prive pas du personnage.
	if err := client.Pet(ctx, ch); err != nil {
		logf("familier introuvable, la figurine sortira sans : %v", err)
	}
	return ch, nil
}

// writeSheet enregistre la fiche, que l'option -depuis sait relire.
func writeSheet(path string, ch *blizzard.Character) error {
	raw, err := json.MarshalIndent(ch, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0o600)
}

// foldAccents déplie les accents pour le nom des fichiers produits. RealmSlug
// les garde, parce que l'API les attend telles quelles ; un `.stl` et une fiche
// `.json` voyagent mieux sans, d'une machine à l'autre comme d'un trancheur à
// l'autre.
var foldAccents = strings.NewReplacer(
	"à", "a", "â", "a", "ä", "a", "á", "a", "ç", "c", "é", "e", "è", "e", "ê", "e", "ë", "e",
	"î", "i", "ï", "i", "í", "i", "ô", "o", "ö", "o", "ó", "o", "û", "u", "ù", "u", "ü", "u",
	"ú", "u", "ñ", "n", "ß", "ss",
)

// fileName tire un nom de fichier sûr de celui du personnage.
func fileName(ch *blizzard.Character) string {
	base := ch.Name
	if ch.Realm != "" {
		base += "-" + ch.Realm
	}
	return foldAccents.Replace(blizzard.RealmSlug(base))
}

// charactersDir reçoit la fiche et le maillage, sous le répertoire courant.
//
// Un dossier à part plutôt que le répertoire courant lui-même : ces fichiers
// décrivent le personnage de quelqu'un, et les garder groupés vaut mieux que de
// les laisser s'accumuler là où l'outil a été lancé, mêlés au reste. Le dossier
// est créé à la demande, pour que rien ne soit à préparer avant le premier
// lancement.
const charactersDir = "characters"

// recordSilhouette reporte sur la fiche les pièces que la ligne de commande
// retire, avant qu'elle ne soit enregistrée.
//
// Drapeau et fiche se cumulent au lieu de s'écraser : un -sans-casque donné à un
// appel de l'API s'inscrit dans la fiche, et les reprises par -depuis n'ont plus
// à le redonner. Rien ne rallume une pièce que la fiche éteint — il faudrait
// sinon un drapeau contraire par pièce, pour un cas qui ne se présente pas : le
// masquage est une propriété du personnage, pas de la fois où on l'imprime.
func recordSilhouette(ch *blizzard.Character, c config) {
	ch.NoHelmet = ch.NoHelmet || c.noHelmet
	ch.NoCloak = ch.NoCloak || c.noCloak
	ch.NoWeapons = ch.NoWeapons || c.noWeapons
}

// outputPath rend le fichier STL à écrire : celui que -sortie demande, ou le nom
// du personnage sous charactersDir. Un chemin donné prime, y compris hors de ce
// dossier — la convention est un défaut commode, pas une contrainte.
func outputPath(out string, ch *blizzard.Character) string {
	if out != "" {
		return out
	}
	return filepath.Join(charactersDir, fileName(ch)+".stl")
}

// origin dit d'où viennent les fichiers du jeu, pour l'affichage.
func origin(src *gamedata.Source) string {
	if src.Local != nil {
		return "fichiers lus dans l'installation"
	}
	return "fichiers téléchargés depuis wago.tools"
}

// findInstall cherche le jeu aux emplacements habituels du lanceur.
func findInstall(product string) string {
	for _, dir := range []string{
		`C:\Program Files (x86)\World of Warcraft`,
		`C:\Program Files\World of Warcraft`,
		`D:\World of Warcraft`,
		"/Applications/World of Warcraft",
	} {
		if casc.Installed(dir, product) {
			return dir
		}
	}
	return ""
}
