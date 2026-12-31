// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

package figurine

import (
	"context"
	"slices"

	"github.com/sprimault/figurine-wow/internal/blizzard"
	"github.com/sprimault/figurine-wow/internal/gamedata"
	"github.com/sprimault/figurine-wow/internal/m2"
	"github.com/sprimault/figurine-wow/internal/skin"
)

// SkinLayer est un calque de la peau composée : le fichier à poser, où, et
// comment.
//
// C'est une recette, pas une image. Ce paquet ne décode rien : il dit ce que
// le personnage réclame, et qui l'emploie fabrique la texture. Le découpage
// tient à ce que décoder des .blp n'a rien à faire dans des règles
// d'habillage.
type SkinLayer struct {
	File   int
	Region skin.Region
	Blend  int
}

// canvasOf rend la taille de la toile d'une disposition.
func canvasOf(ctx context.Context, src *gamedata.Source, layout int) (w, h int, err error) {
	err = src.Table(ctx, "CharComponentTextureLayouts", []string{"ID", "Width", "Height"},
		func(r gamedata.Row) {
			if r[0] == layout {
				w, h = r[1], r[2]
			}
		})
	return w, h, err
}

// sectionsOf rend le rectangle de chaque type de section d'une disposition.
//
// Une disposition découpe sa toile à sa façon : le torse, la tête, un bras y
// occupent des rectangles qui ne se déduisent d'aucune règle, et changent d'une
// race à l'autre.
func sectionsOf(ctx context.Context, src *gamedata.Source, layout int) (map[int]skin.Region, error) {
	out := map[int]skin.Region{}
	columns := []string{"CharComponentTextureLayoutID", "SectionType", "X", "Y", "Width", "Height"}
	err := src.Table(ctx, "CharComponentTextureSections", columns, func(r gamedata.Row) {
		if r[0] == layout {
			out[r[1]] = skin.Region{X: r[2], Y: r[3], W: r[4], H: r[5]}
		}
	})
	return out, err
}

// resolveSkin bâtit les calques de chaque nature de texture que le personnage
// réclame.
//
// La chaîne est longue et chaque maillon vient d'une table : le modèle donne sa
// disposition, la disposition donne la toile et ses régions, les réglages
// donnent des matières, une matière donne une cible et une ressource, et la
// ressource donne enfin un fichier. Les calques, eux, disent dans quel ordre
// poser tout cela, et sur quelle région.
//
// Rien de tout cela n'arrête la figurine : une édition sans ces tables, ou un
// maillon qui manque, laisse la peau sans image, et c'est le journal qui le
// dit. Ce qui s'imprime n'en dépend pas.
func (l *lookup) resolveSkin(ctx context.Context, src *gamedata.Source) error {
	if len(l.chosen) == 0 {
		return nil
	}
	columns := []string{"ChrCustomizationChoiceID", "RelatedChrCustomizationChoiceID",
		"ChrCustomizationMaterialID"}
	err := src.Table(ctx, "ChrCustomizationElement", columns, func(r gamedata.Row) {
		if l.chosen[r[0]] && (r[1] == 0 || l.chosen[r[1]]) && r[2] != 0 {
			l.materials[r[2]] = true
		}
	})
	if err != nil || len(l.materials) == 0 {
		return err
	}
	layout := 0
	err = src.OptionalTable(ctx, "ChrModel", []string{"ID", "CharComponentTextureLayoutID"},
		func(r gamedata.Row) {
			if r[0] == l.model {
				layout = r[1]
			}
		})
	if err != nil || layout == 0 {
		return err
	}
	w, h, err := canvasOf(ctx, src, layout)
	if err != nil || w <= 0 || h <= 0 {
		return err
	}
	sections, err := sectionsOf(ctx, src, layout)
	if err != nil {
		return err
	}

	// La cible d'une matière, et la ressource qui portera son image.
	target, resource := map[int]int{}, map[int]int{}
	matCols := []string{"ID", "ChrModelTextureTargetID", "MaterialResourcesID"}
	err = src.OptionalTable(ctx, "ChrCustomizationMaterial", matCols, func(r gamedata.Row) {
		if l.materials[r[0]] {
			target[r[1]], resource[r[1]] = r[0], r[2]
		}
	})
	if err != nil {
		return err
	}
	wanted := map[int]bool{}
	for _, res := range resource {
		wanted[res] = true
	}
	delete(wanted, 0)
	if err := l.resolveTextures(ctx, src, wanted); err != nil {
		return err
	}

	type row struct {
		kind, order, blend, target, mask int
	}
	var rows []row
	cols := []string{"CharComponentTextureLayoutsID", "TextureType", "Layer", "BlendMode",
		"ChrModelTextureTargetID_0", "TextureSectionTypeBitMask"}
	err = src.OptionalTable(ctx, "ChrModelTextureLayer", cols, func(r gamedata.Row) {
		if r[0] == layout {
			rows = append(rows, row{r[1], r[2], r[3], r[4], r[5]})
		}
	})
	if err != nil {
		return err
	}
	// L'ordre des calques est une donnée, pas celui des lignes de la table.
	slices.SortStableFunc(rows, func(a, b row) int { return a.order - b.order })

	l.canvas = [2]int{w, h}
	worn, err := l.wornLayers(ctx, src, sections)
	if err != nil {
		return err
	}
	for _, r := range rows {
		file := l.textures[resource[r.target]]
		if target[r.target] == 0 || file == 0 {
			continue
		}
		layer := SkinLayer{File: file, Blend: r.blend}
		// Le masque désigne les sections par leur rang de bit. Un calque qui
		// n'en vise aucune couvre la toile : c'est le cas de la carnation, le
		// fond sur lequel tout le reste se pose.
		if r.mask > 0 {
			for bit := range 32 {
				if r.mask&(1<<bit) != 0 {
					if region, ok := sections[bit]; ok {
						layer.Region = region
					}
				}
			}
		}
		l.skin[r.kind] = append(l.skin[r.kind], layer)
	}
	// L'armure peinte se pose par-dessus la peau, dans l'ordre des emplacements.
	l.skin[m2.TextureSkin] = append(l.skin[m2.TextureSkin], worn...)
	return nil
}

// wornOrder donne l'ordre de superposition des pièces peintes sur le corps.
//
// Il ne se déduit d'aucune table : c'est une règle du jeu, qu'on retrouve en
// regardant ce qui doit passer par-dessus quoi. Une chemise passe sous un
// plastron, un plastron sous des bracelets, et une cape couvre le dos après
// tout le reste. Une pièce absente de cette liste ne peint rien sur le corps.
var wornOrder = []int{
	blizzard.SlotShirt,
	blizzard.SlotLegs,
	blizzard.SlotFeet,
	blizzard.SlotChest,
	blizzard.SlotTabard,
	blizzard.SlotWrist,
	blizzard.SlotHands,
	blizzard.SlotWaist,
	blizzard.SlotBack,
}

// wornLayers rend les calques que les pièces portées peignent sur le corps.
//
// Beaucoup de pièces n'ont aucun modèle : un plastron, un pantalon, une botte
// empruntent la forme du corps et n'existent que par ce qu'ils y peignent. Sans
// ces calques, le personnage sort en sous-vêtements, ce qui se lit comme un
// défaut là où le corps blanc se lisait comme une absence.
func (l *lookup) wornLayers(ctx context.Context, src *gamedata.Source, sections map[int]skin.Region) ([]SkinLayer, error) {
	byDisplay := map[int][]wornItem{}
	for _, it := range l.items {
		if slices.Contains(wornOrder, it.slot) {
			byDisplay[it.display.id] = append(byDisplay[it.display.id], it)
		}
	}
	if len(byDisplay) == 0 {
		return nil, nil
	}
	type piece struct {
		slot, section, resource int
	}
	var pieces []piece
	columns := []string{"ItemDisplayInfoID", "MaterialResourcesID", "ComponentSection"}
	err := src.OptionalTable(ctx, "ItemDisplayInfoMaterialRes", columns, func(r gamedata.Row) {
		for _, it := range byDisplay[r[0]] {
			pieces = append(pieces, piece{it.slot, r[2], r[1]})
		}
	})
	if err != nil {
		return nil, err
	}
	wanted := map[int]bool{}
	for _, p := range pieces {
		wanted[p.resource] = true
	}
	delete(wanted, 0)
	if err := l.resolveTextures(ctx, src, wanted); err != nil {
		return nil, err
	}
	slices.SortStableFunc(pieces, func(a, b piece) int {
		return slices.Index(wornOrder, a.slot) - slices.Index(wornOrder, b.slot)
	})

	out := make([]SkinLayer, 0, len(pieces))
	for _, p := range pieces {
		file := l.textures[p.resource]
		region, ok := sections[p.section]
		if file == 0 || !ok {
			continue
		}
		out = append(out, SkinLayer{File: file, Region: region, Blend: skin.Blit})
	}
	return out, nil
}
