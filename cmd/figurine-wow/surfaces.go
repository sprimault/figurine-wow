// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"maps"
	"slices"

	"github.com/sprimault/figurine-wow/internal/blp"
	"github.com/sprimault/figurine-wow/internal/figurine"
	"github.com/sprimault/figurine-wow/internal/gamedata"
	"github.com/sprimault/figurine-wow/internal/m2"
	"github.com/sprimault/figurine-wow/internal/render"
	"github.com/sprimault/figurine-wow/internal/skin"
	"github.com/sprimault/figurine-wow/internal/viewer"
)

// paintbox charge les textures une fois chacune et les rend en PNG.
//
// Une image sert d'ordinaire à plusieurs surfaces — un corps en a autant de
// sections que de parties visibles, toutes peintes par la même. La charger par
// surface la décoderait autant de fois et l'enverrait autant de fois au
// navigateur.
type paintbox struct {
	ctx    context.Context
	src    *gamedata.Source
	rank   map[int]int
	skins  map[int]int // nature de texture → rang de sa peau composée
	images [][]byte
	// Les images décodées, gardées parce que l'aperçu et le relief
	// réclament les mêmes : l'un les veut en PNG, l'autre en hauteurs, et
	// composer deux fois la peau d'un personnage coûte plus que la garder.
	pix     map[int]*image.NRGBA
	skinPix map[int]*image.NRGBA
}

// newPaintbox ouvre une boîte vide.
func newPaintbox(ctx context.Context, src *gamedata.Source) *paintbox {
	return &paintbox{
		ctx: ctx, src: src,
		rank: map[int]int{}, skins: map[int]int{},
		pix: map[int]*image.NRGBA{}, skinPix: map[int]*image.NRGBA{},
	}
}

// imageOf rend l'image qui revient à une surface, ou nil quand aucune ne lui
// revient — la section n'en désigne pas, ou celle qu'elle désigne manque.
//
// Seul l'identifiant compte, et non la nature : une texture d'équipement ou de
// créature garde la sienne, et c'est l'habillage qui lui a trouvé un fichier.
// Ce qui reste sans identifiant attend une image que le jeu compose.
func (p *paintbox) imageOf(fig *figurine.Figure, s figurine.Surface) *image.NRGBA {
	switch {
	case s.Texture.FileID != 0:
		return p.decode(s.Texture.FileID)
	case len(fig.Skin[s.Texture.Kind]) > 0:
		return p.composeSkin(fig, s.Texture.Kind)
	}
	return nil
}

// decode lit un .blp du jeu, ou rend nil en disant pourquoi.
func (p *paintbox) decode(id int) *image.NRGBA {
	if img, ok := p.pix[id]; ok {
		return img
	}
	p.pix[id] = nil
	raw, err := p.src.File(p.ctx, id)
	if err != nil {
		logf("texture %d illisible : %v ; la surface reste sans couleur", id, err)
		return nil
	}
	img, err := blp.Decode(raw)
	if err != nil {
		logf("texture %d : %v ; la surface reste sans couleur", id, err)
		return nil
	}
	p.pix[id] = img
	return img
}

// add encode une image et rend son rang, ou -1 si l'encodage échoue.
func (p *paintbox) add(img *image.NRGBA) int {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		logf("image : %v ; la surface reste sans couleur", err)
		return -1
	}
	p.images = append(p.images, buf.Bytes())
	return len(p.images) - 1
}

// skinOf fabrique l'image d'une nature que le modèle ne porte pas, en empilant
// les calques que l'habillage a trouvés, et rend son rang.
//
// Le résultat est mémorisé par nature : une dizaine de surfaces réclament la
// même peau, et la composer à chaque fois coûterait autant de décodages d'une
// toile de deux millions de pixels.
func (p *paintbox) skinOf(fig *figurine.Figure, kind int) int {
	if r, ok := p.skins[kind]; ok {
		return r
	}
	p.skins[kind] = -1
	if img := p.composeSkin(fig, kind); img != nil {
		p.skins[kind] = p.add(img)
	}
	return p.skins[kind]
}

// composeSkin empile les calques d'une nature de texture, ou rend nil en
// disant pourquoi.
func (p *paintbox) composeSkin(fig *figurine.Figure, kind int) *image.NRGBA {
	if img, ok := p.skinPix[kind]; ok {
		return img
	}
	p.skinPix[kind] = nil
	layers := make([]skin.Layer, 0, len(fig.Skin[kind]))
	for _, l := range fig.Skin[kind] {
		img := p.decode(l.File)
		if img == nil {
			return nil
		}
		layers = append(layers, skin.Layer{Image: img, Region: l.Region, Blend: l.Blend})
	}
	img, skipped, err := skin.Compose(fig.Canvas[0], fig.Canvas[1], layers)
	if err != nil {
		logf("%s : %v ; la surface reste sans couleur", kindName(kind), err)
		return nil
	}
	if n := skippedCount(fig.Skin[kind]); n > 0 {
		logf("%s : %d des %d calques écartés, le mode de fusion %v n'étant pas traité",
			kindName(kind), n, len(layers), skipped)
	}
	p.skinPix[kind] = img
	return img
}

// skippedCount compte les calques dont le mode de fusion n'est pas traité.
func skippedCount(layers []figurine.SkinLayer) int {
	n := 0
	for _, l := range layers {
		if l.Blend != skin.Blit {
			n++
		}
	}
	return n
}

// at rend le rang de l'image d'un fichier, ou -1 quand elle manque.
//
// Une texture illisible n'arrête rien : la surface sort sans couleur, et le
// manque se dit. Le rang négatif est mémorisé comme les autres, pour qu'un
// fichier absent ne soit pas redemandé à chaque section.
func (p *paintbox) at(id int) int {
	if r, ok := p.rank[id]; ok {
		return r
	}
	p.rank[id] = -1
	img := p.decode(id)
	if img == nil {
		return -1
	}
	p.rank[id] = p.add(img)
	return p.rank[id]
}

// surfaces convertit la figurine assemblée pour l'affichage : à l'échelle du
// solide et déplacée comme lui, pour que les deux côtés restent dans le même
// repère, avec les images que les modèles désignent eux-mêmes.
//
// Les sommets ne sont pas regroupés : les pièces du jeu se comptent en
// milliers de triangles là où le solide s'en compte en millions, et partager
// les sommets d'un maillage qui ne sera que dessiné coûterait plus que le
// parcours qu'il économise. Ils ne le seraient d'ailleurs pas tous, deux
// triangles voisins pouvant tomber sur des coins opposés de l'image.
func surfaces(box *paintbox, fig *figurine.Figure, scale float64, shift [3]float32) ([]viewer.Surface, [][]byte) {
	out := make([]viewer.Surface, 0, len(fig.Surfaces))
	for _, s := range fig.Surfaces {
		v := viewer.Surface{Image: -1, Opaque: s.Opaque}
		// Seul l'identifiant compte ici, et non la nature : une texture
		// d'équipement ou de créature garde la sienne, et c'est l'habillage
		// qui lui a trouvé un fichier. Ce qui reste sans identifiant attend
		// une image que le jeu compose.
		switch {
		case s.Texture.FileID != 0:
			v.Image = box.at(s.Texture.FileID)
		case len(fig.Skin[s.Texture.Kind]) > 0:
			v.Image = box.skinOf(fig, s.Texture.Kind)
		}
		v.Mesh.Points = make([][3]float32, 0, 3*len(s.Triangles))
		v.UV = make([][2]float32, 0, 3*len(s.Triangles))
		v.Mesh.Triangles = make([][3]int32, 0, len(s.Triangles))
		for _, t := range s.Triangles {
			var tri [3]int32
			for k, p := range t.Points {
				// #nosec G115 -- une surface tient très au large sous 2^31 sommets.
				tri[k] = int32(len(v.Mesh.Points))
				q := p.Scale(scale)
				v.Mesh.Points = append(v.Mesh.Points, [3]float32{
					float32(q[0]) + shift[0],
					float32(q[1]) + shift[1],
					float32(q[2]) + shift[2],
				})
				v.UV = append(v.UV, [2]float32{float32(t.UV[k][0]), float32(t.UV[k][1])})
			}
			v.Mesh.Triangles = append(v.Mesh.Triangles, tri)
		}
		out = append(out, v)
	}
	return out, box.images
}

// merge recolle les surfaces en un maillage unique, pour la planche en niveaux
// de gris, qui ignore les images.
func merge(surfaces []viewer.Surface) render.Mesh {
	var m render.Mesh
	for _, s := range surfaces {
		// #nosec G115 -- le total reste sous 2^31 sommets.
		base := int32(len(m.Points))
		m.Points = append(m.Points, s.Mesh.Points...)
		for _, t := range s.Mesh.Triangles {
			m.Triangles = append(m.Triangles, [3]int32{t[0] + base, t[1] + base, t[2] + base})
		}
	}
	return m
}

// kindName nomme la nature d'une texture que le modèle ne porte pas lui-même.
func kindName(kind int) string {
	switch kind {
	case m2.TextureSkin:
		return "peau du personnage"
	case m2.TextureObjectSkin:
		return "texture d'équipement"
	case m2.TextureHair:
		return "chevelure"
	case m2.TextureFacialHair:
		return "pilosité"
	case m2.TextureSkinExtra:
		return "peau supplémentaire"
	case m2.TextureEyes:
		return "yeux"
	case m2.TextureAccessory:
		return "bijou"
	default:
		return fmt.Sprintf("nature %d", kind)
	}
}

// reportTextures dit ce qui a été peint et ce qui ne l'a pas été.
//
// Une surface sans image n'est pas un échec de lecture : la plupart attendent
// une texture que le jeu compose, et le dire par nature évite de chercher un
// défaut là où il n'y en a pas.
func reportTextures(fig *figurine.Figure, model []viewer.Surface, images [][]byte) {
	n := 0
	missing := map[string]int{}
	for i, s := range model {
		if s.Image >= 0 {
			n++
			continue
		}
		switch t := fig.Surfaces[i].Texture; {
		case t.FileID != 0:
			missing["texture illisible"]++
		case t.Kind == m2.TextureNone:
			missing["la section ne désigne aucune image"]++
		case t.Kind != m2.TextureFile:
			missing["image composée par le jeu : "+kindName(t.Kind)]++
		default:
			missing["le modèle désigne un fichier absent"]++
		}
	}
	logf("%d surfaces, dont %d peintes par %d textures", len(model), n, len(images))
	for _, kind := range slices.Sorted(maps.Keys(missing)) {
		logf("  %d surfaces sans image : %s", missing[kind], kind)
	}
}
