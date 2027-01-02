// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

// Package figurine assemble le corps, la personnalisation et l'équipement
// d'un personnage en un seul maillage.
package figurine

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"math"

	"github.com/sprimault/figurine-wow/internal/blizzard"
	"github.com/sprimault/figurine-wow/internal/gamedata"
	"github.com/sprimault/figurine-wow/internal/m2"
	"github.com/sprimault/figurine-wow/internal/stl"
)

// Triangle est exprimé dans le repère du jeu : z vers le haut, en mètres
// environ. UV situe chaque sommet sur l'image de sa surface.
type Triangle struct {
	Points [3]m2.Vec3
	// Normals donne la direction de la surface à chaque sommet. Deux
	// facettes voisines se partagent ces directions, ce qui décrit la
	// surface courbe que le modèle n'a pas les moyens de représenter.
	Normals [3]m2.Vec3
	UV      [3][2]float64
}

// Surface est un morceau de figurine qui partage une même image.
//
// Le découpage suit celui des sections du modèle, parce que c'est à ce
// niveau-là que l'image est décidée. Une surface se dessine d'un seul tenant,
// ce qui est aussi ce qu'attend une carte graphique.
type Surface struct {
	// Texture porte m2.TextureNone quand la section n'en désigne aucune. Un
	// Kind autre que m2.TextureFile dit que l'image existe mais vient du
	// contexte, et que l'identifiant est nul pour cette raison.
	Texture m2.Texture
	// Opaque reprend m2.Section.Opaque : l'alpha de l'image ne découpe pas
	// la surface. Ce qui s'imprime n'en dépend pas, seul l'aperçu le lit.
	Opaque    bool
	Triangles []Triangle
}

// Figure est le personnage assemblé, encore fait de surfaces ouvertes.
type Figure struct {
	Surfaces []Surface
	// Hauteur du corps seul, casque et armes exclus.
	BodyMin, BodyMax float64
	// Skin donne, par nature de texture, les calques à empiler pour fabriquer
	// l'image que le modèle réclame sans la porter. Canvas est la toile sur
	// laquelle ils se posent. Les deux sont vides quand l'édition ne publie pas
	// les tables qu'il faut.
	Skin   map[int][]SkinLayer
	Canvas [2]int
}

// Count rend le nombre de triangles de la figurine entière.
func (f *Figure) Count() int {
	n := 0
	for _, s := range f.Surfaces {
		n += len(s.Triangles)
	}
	return n
}

// All parcourt tous les triangles, surfaces confondues. C'est ce que veut qui
// se moque de l'image : la fermeture du maillage, une mesure d'encombrement.
func (f *Figure) All() iter.Seq[Triangle] {
	return func(yield func(Triangle) bool) {
		for _, s := range f.Surfaces {
			for _, t := range s.Triangles {
				if !yield(t) {
					return
				}
			}
		}
	}
}

// Options regroupe les choix de composition. Chaque champ dit ce qu'on garde.
type Options struct {
	Weapons bool
	Helmet  bool
	Cloak   bool
	Pet     bool
}

// dropped rend les emplacements que les options écartent.
//
// Casque et cape se masquent en jeu par transmogrification, et l'API ne publie
// ce masquage nulle part : la pièce masquée figure dans l'apparence comme les
// autres. L'outil ne peut donc pas le déduire, et ces options sont la seule
// façon de retrouver la silhouette que le joueur a sous les yeux.
func (o Options) dropped() map[int]bool {
	d := map[int]bool{}
	if !o.Weapons {
		d[blizzard.SlotMainHand], d[blizzard.SlotOffHand] = true, true
		d[blizzard.SlotRanged] = true
	}
	if !o.Helmet {
		d[blizzard.SlotHead] = true
	}
	if !o.Cloak {
		d[blizzard.SlotBack] = true
	}
	return d
}

// Points d'attache du squelette.
const (
	attachShield        = 0
	attachHandRight     = 1
	attachHandLeft      = 2
	attachShoulderRight = 5
	attachShoulderLeft  = 6
	attachHelmet        = 11
	attachBack          = 12
	attachBuckle        = 53
)

// Types d'inventaire qui changent la main ou le bras porteur.
const (
	invShield = 14
	invBow    = 15
)

// visibleSlots porte les emplacements dont une pièce se voit sur la figurine.
var visibleSlots = set(
	blizzard.SlotHead, blizzard.SlotShoulder, blizzard.SlotShirt, blizzard.SlotChest,
	blizzard.SlotWaist, blizzard.SlotLegs, blizzard.SlotFeet, blizzard.SlotWrist,
	blizzard.SlotHands, blizzard.SlotBack, blizzard.SlotMainHand, blizzard.SlotOffHand,
	blizzard.SlotRanged, blizzard.SlotTabard,
)

// plainSlots porte les emplacements qu'on écarte sciemment : un bijou ne pose
// aucun modèle sur le personnage, et se taire à son sujet est juste.
//
// Les nommer un par un plutôt que de tout écarter sauf les emplacements connus
// est ce qui permet à un emplacement inattendu de se signaler. L'arme à
// distance des éditions Classic a disparu des mois sans un mot, parce qu'une
// liste blanche ne distingue pas ce qu'on ignore de ce qu'on n'a pas prévu.
var plainSlots = set(
	blizzard.SlotNeck, blizzard.SlotFinger1, blizzard.SlotFinger2,
	blizzard.SlotTrinket1, blizzard.SlotTrinket2,
)

// handSlots porte les emplacements dont le modèle se pose dans une main.
var handSlots = set(blizzard.SlotMainHand, blizzard.SlotOffHand, blizzard.SlotRanged)

// assembler accumule la figurine autour d'un corps déjà posé.
type assembler struct {
	*lookup
	sex, class int
	load       m2.Loader
	log        func(string, ...any)
	body       *m2.Model
	pose       []m2.Mat
	figure     *Figure
}

// strip retire de la fiche les pièces que les options écartent, et dit
// lesquelles le personnage portait vraiment.
//
// Le retrait a lieu avant la résolution des tables, et non après : une pièce
// ne fait pas que poser son modèle, elle commande aussi des sections du corps.
// Un casque retiré trop tard laisserait le crâne dégarni qu'il masquait, et la
// figurine sortirait chauve sous un casque absent.
func strip(ch *blizzard.Character, opt Options, log func(string, ...any)) *blizzard.Character {
	dropped := opt.dropped()
	kept := make([]blizzard.Item, 0, len(ch.Items))
	for _, it := range ch.Items {
		if !dropped[it.Slot] {
			kept = append(kept, it)
			continue
		}
		if visibleSlots[it.Slot] {
			log("%s retiré à la demande", blizzard.SlotName(it.Slot))
		}
	}
	beast := ch.Pet
	if beast != nil && !opt.Pet {
		log("familier retiré à la demande")
		beast = nil
	}
	if len(kept) == len(ch.Items) && beast == ch.Pet {
		return ch
	}
	trimmed := *ch
	trimmed.Items, trimmed.Pet = kept, beast
	return &trimmed
}

// Build assemble la figurine. Une pièce illisible est signalée et ignorée ; un
// corps illisible arrête tout.
func Build(ctx context.Context, src *gamedata.Source, ch *blizzard.Character, opt Options) (*Figure, error) {
	ch = strip(ch, opt, src.Log)
	l, err := resolve(ctx, src, ch)
	if err != nil {
		return nil, err
	}
	a := &assembler{
		lookup: l, sex: sexOf(ch), class: ch.Class, log: src.Log,
		figure: &Figure{Skin: l.skin, Canvas: l.canvas},
		load:   func(id int) ([]byte, error) { return src.File(ctx, id) },
	}
	if err := a.addBody(); err != nil {
		return nil, err
	}
	for _, s := range l.skinned {
		if s.empty() {
			continue
		}
		if err := a.addWorn(s.file, func(g int) bool { return g == s.geoset }, nil); err != nil {
			a.log("%s ignorée : %v", s.describe(), err)
		}
	}
	for _, it := range l.items {
		a.addItem(it)
	}
	// Le familier vient en dernier : il se place par rapport à la figurine
	// entière, épaulières et armes comprises.
	if l.pet != nil {
		if err := a.addPet(l.pet); err != nil {
			a.log("familier ignoré : %v", err)
		}
	}
	return a.figure, ctx.Err()
}

// addBody charge le corps, fixe la pose et mesure sa hauteur.
func (a *assembler) addBody() error {
	body, err := m2.Load(a.bodyFile, a.load)
	if err != nil {
		return err
	}
	right, left := false, false
	for _, it := range a.items {
		switch it.attachment() {
		case attachHandRight:
			right = true
		case attachHandLeft:
			left = true
		}
	}
	pose, err := body.Skeleton.Pose(right, left)
	switch {
	case errors.Is(err, m2.ErrIncompletePose):
		a.log("corps %d : %v", a.bodyFile, err)
	case err != nil:
		return err
	}
	points, normals, err := body.Skin(pose)
	if err != nil {
		return fmt.Errorf("corps %d : %w", a.bodyFile, err)
	}
	a.body, a.pose = body, pose
	f := a.figure
	f.add(body, points, normals, a.visible(), nil)
	if f.Count() == 0 {
		return fmt.Errorf("le modèle de corps %d n'a aucune surface visible", a.bodyFile)
	}
	f.BodyMin, f.BodyMax = math.Inf(1), math.Inf(-1)
	for _, s := range f.Surfaces {
		for _, t := range s.Triangles {
			for _, v := range t.Points {
				f.BodyMin, f.BodyMax = math.Min(f.BodyMin, v[2]), math.Max(f.BodyMax, v[2])
			}
		}
	}
	return nil
}

// floorOf rend l'altitude la plus basse qu'atteindra la matière de ces
// surfaces, bombement des carreaux compris. C'est `stl` qui sait courber, donc
// c'est lui qui répond : refaire le calcul ici le dédoublerait, et les deux
// copies divergeraient au premier changement de la règle de courbure.
func floorOf(surfaces []Surface) float64 {
	n := 0
	for _, s := range surfaces {
		n += len(s.Triangles)
	}
	soup := make([]stl.Facet, 0, n)
	for _, s := range surfaces {
		for _, t := range s.Triangles {
			var f stl.Facet
			for k := range 3 {
				f.Points[k] = stl.Point(t.Points[k])
				f.Normals[k] = stl.Point(t.Normals[k])
			}
			soup = append(soup, f)
		}
	}
	lo, _ := stl.Bounds(soup)
	return lo[2]
}

// attachment désigne la main ou le bras qui porte l'objet, -1 pour le reste.
func (it wornItem) attachment() int {
	switch {
	case it.display.models == [2]int{}:
		return -1
	case it.invType == invShield && it.slot == blizzard.SlotOffHand:
		return attachShield
	case !handSlots[it.slot]:
		return -1
	// Un arc se tient de la main qui ne tire pas ; une arme à feu et une
	// arbalète s'épaulent de l'autre côté, comme une arme de mêlée.
	case it.invType == invBow, it.slot == blizzard.SlotOffHand:
		return attachHandLeft
	}
	return attachHandRight
}

// addItem répartit les modèles d'un objet entre points d'attache et squelette.
//
// La plupart des pièces d'armure n'ont pas de modèle : un plastron, un pantalon
// ou des gants ne sont qu'une texture posée sur le corps, au plus complétée de
// sections. Le cas est donc banal et non une anomalie — mais il se dit, faute
// de quoi la figurine paraît avoir perdu son armure.
func (a *assembler) addItem(it wornItem) {
	if it.display.models == [2]int{} {
		a.log("%s : aucun modèle à poser ; sa forme tient aux sections du corps, son détail est peint et ne s'imprime pas", blizzard.SlotName(it.slot))
		return
	}
	// place rend vrai quand le modèle a effectivement rejoint la figurine.
	place := func(model, side, attachment int) bool {
		resource := it.display.models[model]
		if resource == 0 {
			return false
		}
		file := a.pickFile(resource, a.sex, a.class, side)
		if file == 0 {
			if races := a.racesWithModel(resource); len(races) > 0 {
				a.log("%s : aucun modèle pour la race %d ; les races %v en ont un, race_de_repli dans la fiche en désigne une", blizzard.SlotName(it.slot), a.races[0], races)
			} else {
				a.log("%s : aucun modèle pour cette race, apparence %d", blizzard.SlotName(it.slot), it.display.id)
			}
			return false
		}
		// Un modèle emprunté se dit : la ressemblance vient du joueur, et une
		// épaulière mal ajustée s'explique d'abord par là.
		if c, ok := a.components[file]; ok && c.race == a.fallbackRace && c.race != a.races[0] {
			a.log("%s : modèle emprunté à la race %d, faute d'un modèle pour la race %d", blizzard.SlotName(it.slot), c.race, a.races[0])
		}
		var err error
		skin := a.itemSkin(it, model)
		if attachment >= 0 {
			err = a.addAttached(file, attachment, skin)
		} else {
			err = a.addWorn(file, wornGeosets(it), skin)
		}
		if err != nil {
			a.log("%s ignoré : %v", blizzard.SlotName(it.slot), err)
		}
		return err == nil
	}

	switch it.slot {
	case blizzard.SlotHead:
		place(0, -1, attachHelmet)
		place(1, -1, -1)
	case blizzard.SlotBack:
		place(0, -1, attachBack)
		place(1, -1, -1)
	case blizzard.SlotShoulder:
		if it.left {
			place(0, 0, attachShoulderLeft)
		} else if it.display.models[1] != 0 {
			place(1, 1, attachShoulderRight)
		}
	case blizzard.SlotMainHand, blizzard.SlotOffHand, blizzard.SlotRanged:
		place(0, -1, it.attachment())
	case blizzard.SlotWaist:
		// La sangle vient du groupe que la pièce réclame au corps ; sans lui,
		// elle est peinte et seule la boucle a une forme.
		buckle, strap := false, it.display.groups[0] != 0
		for i, resource := range it.display.models {
			if resource == 0 {
				continue
			}
			// Une boucle n'est pas déclinée par race, à la différence des
			// pièces qui épousent le corps.
			if _, fitted := a.components[a.pickFile(resource, a.sex, a.class, -1)]; fitted {
				if place(i, -1, -1) {
					strap = true
				}
			} else if place(i, -1, attachBuckle) {
				buckle = true
			}
		}
		if buckle && !strap {
			a.log("%s : seule la boucle a une forme ; la sangle est peinte et ne s'imprime pas", blizzard.SlotName(it.slot))
		}
	default:
		for i := range it.display.models {
			place(i, -1, -1)
		}
	}
}

// addAttached pose un modèle rigide sur un point d'attache.
func (a *assembler) addAttached(file, attachment int, skin supplier) error {
	m, err := m2.Load(file, a.load)
	if err != nil {
		return err
	}
	for _, at := range a.body.Attachments {
		if at.ID != attachment || at.Bone >= len(a.pose) {
			continue
		}
		place := a.pose[at.Bone].Mul(m2.Translation(at.Pos))
		points := make([]m2.Vec3, len(m.Vertices))
		normals := make([]m2.Vec3, len(m.Vertices))
		for i, v := range m.Vertices {
			points[i] = place.Apply(v.Pos)
			normals[i] = place.Rotate(v.Normal)
		}
		a.figure.add(m, points, normals, func(int) bool { return true }, skin)
		return nil
	}
	return fmt.Errorf("point d'attache %d absent du corps", attachment)
}

// itemSkin rend la fourniture d'images d'une pièce : la texture que son
// affichage pose sur le modèle désigné, quand la table la donne.
func (a *assembler) itemSkin(it wornItem, model int) supplier {
	file := a.textures[it.display.materials[model]]
	if file == 0 {
		return nil
	}
	return func(kind int) int {
		if kind == m2.TextureObjectSkin {
			return file
		}
		return 0
	}
}

// addWorn ajoute un modèle qui suit le squelette du personnage.
func (a *assembler) addWorn(file int, visible func(int) bool, skin supplier) error {
	m, err := m2.Load(file, a.load)
	if err != nil {
		return err
	}
	points, normals, err := m.Skin(m.Skeleton.Borrow(a.body.Skeleton, a.pose))
	if err != nil {
		return fmt.Errorf("modèle %d : %w", file, err)
	}
	before := a.figure.Count()
	a.figure.add(m, points, normals, visible, skin)
	if a.figure.Count() == before {
		return fmt.Errorf("aucune section du modèle %d ne correspond", file)
	}
	return nil
}

// supplier rend le fichier de l'image qu'un modèle ne désigne pas lui-même,
// pour une nature donnée, ou zéro quand l'appelant ne l'a pas.
//
// Un modèle du jeu ne porte presque jamais ses propres textures : il dit « ici
// va une peau de personnage », « ici une texture d'équipement », et c'est ce
// qui l'emploie qui sait laquelle. Un objet la tient de son affichage, un
// familier de la créature qu'il est.
type supplier func(kind int) int

// add retient les sections visibles d'un modèle, halos exclus. Chaque section
// retenue devient une surface, avec son image quand elle est connue : celle que
// le modèle désigne, ou celle que l'appelant fournit pour sa nature.
func (f *Figure) add(m *m2.Model, points, normals []m2.Vec3, visible func(int) bool, supply supplier) {
	for _, s := range m.Sections {
		if s.Glow || !visible(s.Geoset) {
			continue
		}
		surface := Surface{
			Triangles: make([]Triangle, len(s.Triangles)),
			Texture:   m2.Texture{Kind: m2.TextureNone},
			Opaque:    s.Opaque,
		}
		if s.Texture >= 0 {
			surface.Texture = m.Textures[s.Texture]
			if surface.Texture.FileID == 0 && supply != nil {
				surface.Texture.FileID = supply(surface.Texture.Kind)
			}
		}
		for i, t := range s.Triangles {
			for c, v := range t {
				surface.Triangles[i].Points[c] = points[v]
				surface.Triangles[i].Normals[c] = normals[v]
				surface.Triangles[i].UV[c] = m.Vertices[v].UV
			}
		}
		f.Surfaces = append(f.Surfaces, surface)
	}
}
