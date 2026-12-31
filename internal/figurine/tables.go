// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

package figurine

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	"github.com/sprimault/figurine-wow/internal/blizzard"
	"github.com/sprimault/figurine-wow/internal/gamedata"
)

// display est une ligne d'ItemDisplayInfo : ce à quoi ressemble un objet.
type display struct {
	id     int
	models [2]int
	// materials désigne, pour chacun des deux modèles, la ressource qui porte
	// sa texture. C'est elle qui donne sa couleur à une épaulière : le modèle
	// ne dit que « ici va une texture d'équipement ».
	materials [2]int
	groups    [6]int
	attach    [6]int
	helmet    [2]int
}

// component dit à qui s'adresse une déclinaison de modèle.
type component struct {
	gender, class, race, position int
}

// skinned est une pièce de personnalisation livrée dans son propre modèle,
// cornes ou membres mécaniques.
type skinned struct {
	file, group, geoset int
	label               string // l'option d'où vient le choix, pour le dire
}

// empty dit que le choix ne pose aucune section : la valeur 00 d'un groupe
// signifie son absence, et le modèle n'a donc rien à fournir.
//
// L'entrée se garde quand même, parce que c'est elle qui retire du corps le
// groupe qu'elle remplace — ici par rien. La filtrer ferait reparaître la
// section d'usine, et chercher la section 00 fait signaler un manque là où le
// choix était justement de ne rien montrer.
func (s skinned) empty() bool { return s.geoset == s.group*100 }

// describe nomme l'élément pour un message : l'option telle que l'API l'a
// libellée, son groupe de sections à défaut. Une édition qui ne publie pas
// l'apparence détaillée ne nomme rien, et un groupe reste plus parlant qu'un
// numéro de fichier.
func (s skinned) describe() string {
	if s.label != "" {
		return "personnalisation « " + s.label + " »"
	}
	return "personnalisation du groupe " + strconv.Itoa(s.group)
}

// wornItem est un objet dont l'apparence est résolue. Une paire d'épaulières en
// donne deux.
type wornItem struct {
	slot    int
	left    bool
	invType int
	display display
}

// lookup contient les seules lignes de tables utiles au personnage traité.
type lookup struct {
	model        int
	bodyFile     int
	races        []int // la race, puis celles dont elle emprunte les modèles
	helmRaces    []int
	fallbackRace int // la race déclarée dans la fiche, 0 si aucune

	geosets   map[int]map[int]bool // groupe → valeurs choisies
	skinned   []skinned
	items     []wornItem
	chosen    map[int]bool        // réglages retenus, pour la peau
	materials map[int]bool        // matières de personnalisation retenues
	skin      map[int][]SkinLayer // nature de texture → ses calques
	canvas    [2]int              // la toile sur laquelle ils se posent

	files      map[int][]int // ressource de modèle → fichiers
	textures   map[int]int   // ressource de texture → fichier
	components map[int]component
	hidden     []int // groupes masqués par le casque
	pet        *pet
}

// set bâtit un ensemble.
func set(ids ...int) map[int]bool {
	m := map[int]bool{}
	for _, id := range ids {
		m[id] = true
	}
	return m
}

// resolve traduit la fiche du personnage en identifiants de modèles et de
// sections.
func resolve(ctx context.Context, src *gamedata.Source, ch *blizzard.Character) (*lookup, error) {
	l := &lookup{
		geosets: map[int]map[int]bool{}, files: map[int][]int{}, textures: map[int]int{},
		components: map[int]component{}, materials: map[int]bool{}, skin: map[int][]SkinLayer{},
	}
	if err := l.resolveBody(ctx, src, ch); err != nil {
		return nil, err
	}
	if err := l.resolveChoices(ctx, src, ch); err != nil {
		return nil, err
	}
	if err := l.resolveItems(ctx, src, ch); err != nil {
		return nil, err
	}
	// Le familier est un supplément, au même titre qu'une épaulière : son
	// absence se dit et n'arrête rien.
	if ch.Pet != nil {
		var err error
		if l.pet, err = resolvePet(ctx, src, ch.Pet.Display); err != nil {
			src.Log("familier ignoré : %v", err)
		}
	}
	if err := l.resolveFiles(ctx, src, ch); err != nil {
		return nil, err
	}
	// La peau vient après les fichiers : elle emprunte la même résolution des
	// ressources de texture. Son absence laisse le corps sans image et
	// n'arrête rien — ce qui s'imprime n'en dépend pas.
	if err := l.resolveSkin(ctx, src); err != nil {
		src.Log("peau du personnage ignorée : %v", err)
	}
	return l, nil
}

// sexOf rend l'indice de sexe des tables.
func sexOf(ch *blizzard.Character) int {
	if ch.Female {
		return 1
	}
	return 0
}

// resolveBody trouve le modèle du corps et les races de repli.
func (l *lookup) resolveBody(ctx context.Context, src *gamedata.Source, ch *blizzard.Character) error {
	raceOf := map[int]int{}
	err := src.Table(ctx, "ChrRaceXChrModel", []string{"ChrRacesID", "ChrModelID", "Sex"}, func(r gamedata.Row) {
		if r[0] == ch.Race && r[2] == sexOf(ch) {
			l.model = r[1]
		}
		if _, ok := raceOf[r[1]]; !ok {
			raceOf[r[1]] = r[0]
		}
	})
	if err != nil {
		return err
	}
	if l.model == 0 {
		return fmt.Errorf("la race %d n'a pas de modèle dans la version %s", ch.Race, src.Version)
	}

	type model struct{ display, fallback, helm int }
	models := map[int]model{}
	err = src.Table(ctx, "ChrModel", []string{"ID", "DisplayID", "ModelFallbackChrModelID", "HelmVisFallbackChrModelID"}, func(r gamedata.Row) {
		models[r[0]] = model{r[1], r[2], r[3]}
	})
	if err != nil {
		return err
	}
	chain := func(next func(model) int) []int {
		races := []int{ch.Race}
		for id := l.model; id != 0 && len(races) < 8; id = next(models[id]) {
			if r, ok := raceOf[id]; ok && !slices.Contains(races, r) {
				races = append(races, r)
			}
		}
		return races
	}
	l.races = chain(func(m model) int { return m.fallback })
	l.helmRaces = chain(func(m model) int { return m.helm })
	// La race déclarée ferme les deux chaînes : elle ne sert que là où le repli
	// des tables n'a rien donné, et reste devant la déclinaison passe-partout.
	l.fallbackRace = ch.FallbackRace
	if r := l.fallbackRace; r != 0 {
		if !slices.Contains(l.races, r) {
			l.races = append(l.races, r)
		}
		if !slices.Contains(l.helmRaces, r) {
			l.helmRaces = append(l.helmRaces, r)
		}
	}

	creature := 0
	err = src.Table(ctx, "CreatureDisplayInfo", []string{"ID", "ModelID"}, func(r gamedata.Row) {
		if r[0] == models[l.model].display {
			creature = r[1]
		}
	})
	if err != nil {
		return err
	}
	return l.resolveCreature(ctx, src, creature)
}

// resolveCreature termine la recherche du fichier de corps.
func (l *lookup) resolveCreature(ctx context.Context, src *gamedata.Source, creature int) error {
	err := src.Table(ctx, "CreatureModelData", []string{"ID", "FileDataID"}, func(r gamedata.Row) {
		if r[0] == creature {
			l.bodyFile = r[1]
		}
	})
	if err == nil && l.bodyFile == 0 {
		err = fmt.Errorf("modèle de corps %d sans fichier", creature)
	}
	return err
}

// resolveChoices applique les réglages de l'écran de création, qui peuvent
// aller jusqu'à remplacer le corps.
func (l *lookup) resolveChoices(ctx context.Context, src *gamedata.Source, ch *blizzard.Character) error {
	if len(ch.Choices) == 0 {
		return nil
	}
	// Un même personnage porte aussi les réglages de ses autres formes.
	options := map[int]bool{}
	err := src.Table(ctx, "ChrCustomizationOption", []string{"ID", "ChrModelID"}, func(r gamedata.Row) {
		if r[1] == l.model {
			options[r[0]] = true
		}
	})
	if err != nil {
		return err
	}
	chosen := map[int]bool{}
	labels := map[int]string{}
	for _, c := range ch.Choices {
		if options[c.Option] {
			chosen[c.Choice], labels[c.Choice] = true, c.Label
		}
	}
	// La peau relit la même table pour une autre colonne, et elle le fait à
	// part : une édition qui ne la porte pas doit coûter la couleur du corps,
	// pas la figurine.
	l.chosen = chosen

	geosets, models, bodies := map[int]bool{}, map[int]bool{}, map[int]bool{}
	modelLabels := map[int]string{}
	columns := []string{
		"ChrCustomizationChoiceID", "RelatedChrCustomizationChoiceID", "ChrCustomizationGeosetID",
		"ChrCustomizationSkinnedModelID", "ChrCustomizationCondModelID",
	}
	err = src.Table(ctx, "ChrCustomizationElement", columns, func(r gamedata.Row) {
		if !chosen[r[0]] || r[1] != 0 && !chosen[r[1]] {
			return
		}
		for i, into := range []map[int]bool{geosets, models, bodies} {
			if r[2+i] != 0 {
				into[r[2+i]] = true
			}
		}
		if r[3] != 0 {
			// Le libellé vient du choix lié quand l'élément en dépend : c'est
			// lui que l'API a nommé.
			if label := labels[r[0]]; label != "" {
				modelLabels[r[3]] = label
			} else {
				modelLabels[r[3]] = labels[r[1]]
			}
		}
	})
	if err != nil {
		return err
	}
	err = src.Table(ctx, "ChrCustomizationGeoset", []string{"ID", "GeosetType", "GeosetID"}, func(r gamedata.Row) {
		if !geosets[r[0]] {
			return
		}
		if l.geosets[r[1]] == nil {
			l.geosets[r[1]] = map[int]bool{}
		}
		l.geosets[r[1]][r[2]] = true
	})
	if err != nil {
		return err
	}
	if len(models) > 0 {
		err = src.OptionalTable(ctx, "ChrCustomizationSkinnedModel", []string{"ID", "CollectionsFileDataID", "GeosetType", "GeosetID"}, func(r gamedata.Row) {
			if models[r[0]] {
				l.skinned = append(l.skinned, skinned{
					file: r[1], group: r[2], geoset: r[2]*100 + r[3], label: modelLabels[r[0]],
				})
			}
		})
		if err != nil {
			return err
		}
	}
	creature := 0
	if len(bodies) > 0 {
		err = src.OptionalTable(ctx, "ChrCustomizationCondModel", []string{"ID", "CreatureModelDataID"}, func(r gamedata.Row) {
			if bodies[r[0]] {
				creature = r[1]
			}
		})
	}
	if err != nil || creature == 0 {
		return err
	}
	return l.resolveCreature(ctx, src, creature)
}

// appearanceRow est une ligne d'ItemModifiedAppearance.
type appearanceRow struct{ id, item, modifier, appearance int }

// pickAppearance choisit la ligne d'apparence d'un objet : celle désignée par
// l'API, sinon la variante demandée, sinon la plus basse.
func pickAppearance(rows []appearanceRow, item, modifier, id int) int {
	best := appearanceRow{modifier: -1}
	for _, r := range rows {
		switch {
		case id != 0 && r.id == id:
			return r.appearance
		case r.item != item:
		case r.modifier == modifier && id == 0:
			return r.appearance
		case best.modifier < 0 || r.modifier < best.modifier:
			best = r
		}
	}
	return best.appearance
}

// resolveItems suit la chaîne objet, apparence, affichage. Chaque table est lue
// une fois, pour tous les objets ensemble.
func (l *lookup) resolveItems(ctx context.Context, src *gamedata.Source, ch *blizzard.Character) error {
	if len(ch.Items) == 0 {
		return nil
	}
	wanted := map[int]bool{}
	for _, it := range ch.Items {
		wanted[it.ID], wanted[it.LeftID] = true, true
	}
	delete(wanted, 0)

	var rows []appearanceRow
	err := src.Table(ctx, "ItemModifiedAppearance", []string{"ID", "ItemID", "ItemAppearanceModifierID", "ItemAppearanceID"}, func(r gamedata.Row) {
		if wanted[r[1]] {
			rows = append(rows, appearanceRow{r[0], r[1], r[2], r[3]})
		}
	})
	if err != nil {
		return err
	}
	displayOf := map[int]int{}
	for _, r := range rows {
		displayOf[r.appearance] = 0
	}
	err = src.Table(ctx, "ItemAppearance", []string{"ID", "ItemDisplayInfoID"}, func(r gamedata.Row) {
		if _, ok := displayOf[r[0]]; ok {
			displayOf[r[0]] = r[1]
		}
	})
	if err != nil {
		return err
	}
	needed := map[int]bool{}
	for _, d := range displayOf {
		needed[d] = true
	}
	delete(needed, 0)
	displays := map[int]display{}
	columns := []string{
		"ID", "ModelResourcesID_0", "ModelResourcesID_1",
		"ModelMaterialResourcesID_0", "ModelMaterialResourcesID_1",
		"GeosetGroup_0", "GeosetGroup_1", "GeosetGroup_2", "GeosetGroup_3", "GeosetGroup_4", "GeosetGroup_5",
		"AttachmentGeosetGroup_0", "AttachmentGeosetGroup_1", "AttachmentGeosetGroup_2",
		"AttachmentGeosetGroup_3", "AttachmentGeosetGroup_4", "AttachmentGeosetGroup_5",
		"HelmetGeosetVis_0", "HelmetGeosetVis_1",
	}
	err = src.Table(ctx, "ItemDisplayInfo", columns, func(r gamedata.Row) {
		if !needed[r[0]] {
			return
		}
		d := display{id: r[0]}
		copy(d.models[:], r[1:3])
		copy(d.materials[:], r[3:5])
		copy(d.groups[:], r[5:11])
		copy(d.attach[:], r[11:17])
		copy(d.helmet[:], r[17:19])
		displays[r[0]] = d
	})
	if err != nil {
		return err
	}
	invTypes := map[int]int{}
	err = src.Table(ctx, "Item", []string{"ID", "InventoryType"}, func(r gamedata.Row) {
		if wanted[r[0]] {
			invTypes[r[0]] = r[1]
		}
	})
	if err != nil {
		return err
	}

	add := func(slot, id, modifier, appearance int, left bool) {
		d, ok := displays[displayOf[pickAppearance(rows, id, modifier, appearance)]]
		if !ok {
			src.Log("objet %d (emplacement %d) sans apparence dans la version %s", id, slot, src.Version)
			return
		}
		l.items = append(l.items, wornItem{slot: slot, left: left, invType: invTypes[id], display: d})
	}
	for _, it := range ch.Items {
		if !visibleSlots[it.Slot] {
			if !plainSlots[it.Slot] {
				src.Log("%s : emplacement que l'outil ne connaît pas, l'objet %d est ignoré", blizzard.SlotName(it.Slot), it.ID)
			}
			continue
		}
		add(it.Slot, it.ID, it.Modifier, it.Appearance, false)
		if it.Slot != blizzard.SlotShoulder {
			continue
		}
		if it.LeftID != 0 {
			add(it.Slot, it.LeftID, it.LeftModifier, 0, true)
		} else {
			add(it.Slot, it.ID, it.Modifier, it.Appearance, true)
		}
	}
	return nil
}

// usageSkin est le rang d'emploi d'une texture posée sur un modèle d'objet.
// Les autres rangs servent aux effets, que la figurine n'imprime pas.
const usageSkin = 0

// resolveTextures trouve le fichier de chaque ressource de texture.
//
// Une ressource en désigne plusieurs, une par emploi ; seule celle qui habille
// le modèle nous intéresse. La table est absente des éditions qui nommaient
// encore leurs textures par un chemin : l'équipement y sortira sans couleur,
// ce qui vaut mieux que de refuser la figurine entière.
func (l *lookup) resolveTextures(ctx context.Context, src *gamedata.Source, materials map[int]bool) error {
	if len(materials) == 0 {
		return nil
	}
	columns := []string{"FileDataID", "MaterialResourcesID", "UsageType"}
	return src.OptionalTable(ctx, "TextureFileData", columns, func(r gamedata.Row) {
		if materials[r[1]] && r[2] == usageSkin {
			l.textures[r[1]] = r[0]
		}
	})
}

// resolveFiles trouve les fichiers des modèles portés, puis ce que cache le
// casque.
func (l *lookup) resolveFiles(ctx context.Context, src *gamedata.Source, ch *blizzard.Character) error {
	resources := map[int]bool{}
	materials := map[int]bool{}
	vis := 0
	for _, it := range l.items {
		resources[it.display.models[0]], resources[it.display.models[1]] = true, true
		materials[it.display.materials[0]], materials[it.display.materials[1]] = true, true
		if it.slot == blizzard.SlotHead {
			vis = it.display.helmet[sexOf(ch)]
		}
	}
	delete(resources, 0)
	delete(materials, 0)
	if err := l.resolveTextures(ctx, src, materials); err != nil {
		return err
	}
	if len(resources) > 0 {
		wanted := map[int]bool{}
		err := src.Table(ctx, "ModelFileData", []string{"FileDataID", "ModelResourcesID"}, func(r gamedata.Row) {
			if resources[r[1]] {
				l.files[r[1]] = append(l.files[r[1]], r[0])
				wanted[r[0]] = true
			}
		})
		if err != nil {
			return err
		}
		err = src.Table(ctx, "ComponentModelFileData", []string{"ID", "GenderIndex", "ClassID", "RaceID", "PositionIndex"}, func(r gamedata.Row) {
			if wanted[r[0]] {
				l.components[r[0]] = component{gender: r[1], class: r[2], race: r[3], position: r[4]}
			}
		})
		if err != nil {
			return err
		}
	}
	if vis == 0 {
		return nil
	}
	byRace := map[int][]int{}
	err := src.Table(ctx, "HelmetGeosetData", []string{"HelmetGeosetVisDataID", "RaceID", "HideGeosetGroup"}, func(r gamedata.Row) {
		if r[0] == vis {
			byRace[r[1]] = append(byRace[r[1]], r[2])
		}
	})
	for _, race := range append(slices.Clone(l.helmRaces), 0) {
		if groups, ok := byRace[race]; ok {
			l.hidden = groups
			break
		}
	}
	return err
}

// racesWithModel rend, triées, les races pour lesquelles une ressource porte un
// modèle.
//
// Elle ne sert qu'au message d'échec : constater qu'aucun modèle ne convient
// laisse démuni, alors que nommer les races qui en ont un désigne la valeur à
// mettre dans race_de_repli.
func (l *lookup) racesWithModel(resource int) []int {
	var races []int
	for _, f := range l.files[resource] {
		if c, ok := l.components[f]; ok && c.race != 0 && !slices.Contains(races, c.race) {
			races = append(races, c.race)
		}
	}
	slices.Sort(races)
	return races
}

// pickFile retient, parmi les déclinaisons d'un modèle, celle qui convient le
// mieux à la race, au sexe, à la classe et au côté (-1 : indifférent).
func (l *lookup) pickFile(resource, sex, class, side int) int {
	best, bestScore := 0, 0
	for _, f := range l.files[resource] {
		c, known := l.components[f]
		score := 1
		if known {
			raceRank := slices.Index(l.races, c.race)
			switch {
			case c.race == 0:
				score += 10
			case raceRank >= 0:
				score += 100 - 10*raceRank
			default:
				continue
			}
			switch {
			case c.gender == sex:
				score += 4
			case c.gender < 2:
				continue
			}
			switch {
			case c.class == class && class != 0:
				score += 2
			case c.class != 0:
				continue
			}
			if side >= 0 && c.position >= 0 && c.position != side {
				continue
			}
		}
		if score > bestScore {
			best, bestScore = f, score
		}
	}
	return best
}
