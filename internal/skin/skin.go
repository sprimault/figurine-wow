// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

// Package skin compose la peau d'un personnage.
//
// Aucun modèle du jeu ne porte l'image de son corps : elle n'existe nulle part
// telle quelle. Le jeu la fabrique à l'affichage en empilant des calques sur
// une toile — la carnation d'abord, puis le visage, la pilosité, et une couche
// par pièce portée. Chaque calque vise soit la toile entière, soit l'une des
// régions rectangulaires qui la découpent : le torse, un bras, une jambe.
//
// Ce paquet ne connaît ni tables ni fichiers. Il reçoit des calques déjà
// décodés, dans l'ordre, et rend l'image. Ce qui décide de leur contenu est
// affaire d'habillage, et vit dans internal/figurine.
package skin

import (
	"fmt"
	"image"
	"image/draw"
	"slices"
)

// Blit est le seul mode de fusion traité : le calque est reporté tel quel, la
// transparence décidant de ce qui passe.
//
// Les autres modes existent — le jeu en emploie pour des effets de teinte sur
// des calques qu'un personnage ne pourvoit pas toujours. Les reconnaître
// demanderait de deviner leur sémantique, ce qu'aucune source ne publie ;
// Compose les refuse donc au lieu de les rendre approximativement.
const Blit = 1

// Region est le rectangle qu'un calque occupe dans la toile.
//
// Le jeu désigne ces rectangles par un numéro de section, et une disposition
// donnée en découpe la toile d'une façon qui lui est propre. La traduction
// d'un numéro en rectangle se fait avant d'arriver ici.
type Region struct {
	X, Y, W, H int
}

// Layer est un calque prêt à être posé.
//
// Image porte les pixels déjà décodés. Region vaut le rectangle visé, ou le
// zéro quand le calque couvre toute la toile — c'est le cas de la carnation,
// qui est le fond sur lequel tout le reste se pose.
type Layer struct {
	Image  *image.NRGBA
	Region Region
	Blend  int
}

// Full dit si le calque couvre toute la toile plutôt qu'une région.
func (l Layer) Full() bool { return l.Region.W == 0 || l.Region.H == 0 }

// Compose empile les calques sur une toile de w sur h, dans l'ordre reçu, et
// rend l'image obtenue ainsi que les modes de fusion qu'elle a dû laisser de
// côté.
//
// Un calque dont le mode n'est pas Blit est ignoré plutôt qu'approché : une
// teinte devinée ne se distingue pas d'une teinte juste, et le défaut se
// découvrirait sur la figurine. Mais l'ignorer n'est pas le taire — c'est
// pourquoi les modes écartés sortent d'ici, à charge pour l'appelant de les
// dire. Refuser toute la pile coûterait la carnation pour un visage manquant,
// ce qui est pire que le manque.
//
// Un calque visant une région est mis à l'échelle de ce rectangle. Les images
// du jeu y arrivent déjà à la bonne taille, mais rien ne le garantit d'une
// édition à l'autre, et un calque d'une taille inattendue déborderait sur son
// voisin au lieu de se voir.
func Compose(w, h int, layers []Layer) (*image.NRGBA, []int, error) {
	if w <= 0 || h <= 0 {
		return nil, nil, fmt.Errorf("toile de %d × %d", w, h)
	}
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	var skipped []int
	for i, l := range layers {
		if l.Blend != Blit {
			if !slices.Contains(skipped, l.Blend) {
				skipped = append(skipped, l.Blend)
			}
			continue
		}
		if l.Image == nil {
			return nil, nil, fmt.Errorf("calque %d sans image", i)
		}
		at := image.Rect(0, 0, w, h)
		if !l.Full() {
			at = image.Rect(l.Region.X, l.Region.Y, l.Region.X+l.Region.W, l.Region.Y+l.Region.H)
		}
		draw.Draw(out, at, resize(l.Image, at.Dx(), at.Dy()), image.Point{}, draw.Over)
	}
	return out, skipped, nil
}

// resize ramène une image aux dimensions voulues, au plus proche voisin.
//
// Le plus proche voisin et non une interpolation : ces images servent à lire
// un relief, pas à être regardées. Une moyenne adoucirait justement les écarts
// qu'on cherche à relever, et coûterait quatre lectures par pixel sur une toile
// de deux millions.
func resize(src *image.NRGBA, w, h int) *image.NRGBA {
	b := src.Bounds()
	if b.Dx() == w && b.Dy() == h {
		return src
	}
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		sy := b.Min.Y + y*b.Dy()/h
		for x := range w {
			sx := b.Min.X + x*b.Dx()/w
			copy(out.Pix[out.PixOffset(x, y):], src.Pix[src.PixOffset(sx, sy):][:4])
		}
	}
	return out
}
