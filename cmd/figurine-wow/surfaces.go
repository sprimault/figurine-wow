// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"context"
	"fmt"
	"image/png"
	"maps"
	"slices"

	"github.com/sprimault/figurine-wow/internal/blp"
	"github.com/sprimault/figurine-wow/internal/figurine"
	"github.com/sprimault/figurine-wow/internal/gamedata"
	"github.com/sprimault/figurine-wow/internal/m2"
	"github.com/sprimault/figurine-wow/internal/render"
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
	images [][]byte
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
	raw, err := p.src.File(p.ctx, id)
	if err != nil {
		logf("texture %d illisible : %v ; la surface reste sans couleur", id, err)
		return -1
	}
	img, err := blp.Decode(raw)
	if err != nil {
		logf("texture %d : %v ; la surface reste sans couleur", id, err)
		return -1
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		logf("texture %d : %v ; la surface reste sans couleur", id, err)
		return -1
	}
	p.rank[id] = len(p.images)
	p.images = append(p.images, buf.Bytes())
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
func surfaces(ctx context.Context, src *gamedata.Source, fig *figurine.Figure, scale float64, shift [3]float32) ([]viewer.Surface, [][]byte) {
	box := &paintbox{ctx: ctx, src: src, rank: map[int]int{}}
	out := make([]viewer.Surface, 0, len(fig.Surfaces))
	for _, s := range fig.Surfaces {
		v := viewer.Surface{Image: -1}
		// Seul l'identifiant compte ici, et non la nature : une texture
		// d'équipement ou de créature garde la sienne, et c'est l'habillage
		// qui lui a trouvé un fichier. Ce qui reste sans identifiant attend
		// une image que le jeu compose.
		if s.Texture.FileID != 0 {
			v.Image = box.at(s.Texture.FileID)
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
