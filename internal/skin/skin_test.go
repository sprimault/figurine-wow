// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

package skin

import (
	"image"
	"image/color"
	"testing"
)

// plain rend une image unie de w sur h.
func plain(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

// at rend la couleur d'un pixel, pour abréger les comparaisons.
func at(img *image.NRGBA, x, y int) color.NRGBA {
	return img.NRGBAAt(x, y)
}

var (
	red   = color.NRGBA{255, 0, 0, 255}
	green = color.NRGBA{0, 255, 0, 255}
	blue  = color.NRGBA{0, 0, 255, 255}
	clear = color.NRGBA{}
)

// TestComposeStacksInOrder garde l'ordre : un calque posé après recouvre celui
// d'avant. C'est ce qui distingue une carnation d'un tatouage.
func TestComposeStacksInOrder(t *testing.T) {
	got, _, err := Compose(4, 4, []Layer{
		{Image: plain(4, 4, red), Blend: Blit},
		{Image: plain(4, 4, green), Blend: Blit},
	})
	if err != nil {
		t.Fatal(err)
	}
	if c := at(got, 2, 2); c != green {
		t.Errorf("pixel %v, attendu le second calque %v", c, green)
	}
}

// TestComposeKeepsRegion vérifie qu'un calque de région ne déborde pas : le
// reste de la toile garde ce qui était dessous. Un débordement peindrait un
// gant sur une cuisse.
func TestComposeKeepsRegion(t *testing.T) {
	got, _, err := Compose(8, 8, []Layer{
		{Image: plain(8, 8, red), Blend: Blit},
		{Image: plain(4, 4, green), Region: Region{X: 4, Y: 0, W: 4, H: 4}, Blend: Blit},
	})
	if err != nil {
		t.Fatal(err)
	}
	if c := at(got, 5, 1); c != green {
		t.Errorf("dans la région : %v, attendu %v", c, green)
	}
	if c := at(got, 1, 1); c != red {
		t.Errorf("hors de la région : %v, attendu le fond %v", c, red)
	}
	if c := at(got, 5, 5); c != red {
		t.Errorf("sous la région : %v, attendu le fond %v", c, red)
	}
}

// TestComposeLetsTransparencyThrough garde le report : un calque transparent
// laisse voir ce qui est dessous, sinon la carnation disparaîtrait sous le
// premier tatouage venu.
func TestComposeLetsTransparencyThrough(t *testing.T) {
	got, _, err := Compose(4, 4, []Layer{
		{Image: plain(4, 4, blue), Blend: Blit},
		{Image: plain(4, 4, clear), Blend: Blit},
	})
	if err != nil {
		t.Fatal(err)
	}
	if c := at(got, 2, 2); c != blue {
		t.Errorf("pixel %v, attendu le fond %v à travers un calque transparent", c, blue)
	}
}

// TestComposeScalesToRegion vérifie qu'un calque d'une autre taille est ramené
// à son rectangle. Rien ne garantit d'une édition à l'autre que les images
// arrivent à la taille attendue.
func TestComposeScalesToRegion(t *testing.T) {
	// Quatre couleurs distinctes, pour qu'agrandir se distingue de recopier
	// toujours le même pixel source.
	small := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	small.SetNRGBA(0, 0, red)
	small.SetNRGBA(1, 0, green)
	small.SetNRGBA(0, 1, blue)
	small.SetNRGBA(1, 1, color.NRGBA{255, 255, 0, 255})

	got, _, err := Compose(8, 8, []Layer{
		{Image: plain(8, 8, clear), Blend: Blit},
		{Image: small, Region: Region{X: 0, Y: 0, W: 4, H: 4}, Blend: Blit},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		x, y int
		want color.NRGBA
	}{
		{1, 1, red}, {3, 1, green}, {1, 3, blue}, {3, 3, color.NRGBA{255, 255, 0, 255}},
	} {
		if g := at(got, c.x, c.y); g != c.want {
			t.Errorf("(%d,%d) : %v, attendu %v", c.x, c.y, g, c.want)
		}
	}
	if g := at(got, 5, 5); g != clear {
		t.Errorf("hors de la région : %v, attendu rien", g)
	}
}

// TestComposeSkipsUnknownBlend garde les deux moitiés de la règle : un mode non
// traité ne se devine pas, et ne se tait pas non plus. Le calque qu'on sait
// poser doit l'être — refuser toute la pile coûterait la carnation pour un
// visage manquant.
func TestComposeSkipsUnknownBlend(t *testing.T) {
	got, skipped, err := Compose(4, 4, []Layer{
		{Image: plain(4, 4, red), Blend: Blit},
		{Image: plain(4, 4, green), Blend: 15},
	})
	if err != nil {
		t.Fatal(err)
	}
	if c := at(got, 2, 2); c != red {
		t.Errorf("pixel %v, attendu le calque posé %v sans celui de mode 15", c, red)
	}
	if len(skipped) != 1 || skipped[0] != 15 {
		t.Errorf("modes écartés %v, attendu [15]", skipped)
	}
}

// TestComposeNamesEachBlendOnce garde la forme du relevé : un mode revu ne se
// répète pas, faute de quoi le journal dirait dix fois la même chose sur une
// pile de dix calques.
func TestComposeNamesEachBlendOnce(t *testing.T) {
	_, skipped, err := Compose(4, 4, []Layer{
		{Image: plain(4, 4, red), Blend: 15},
		{Image: plain(4, 4, green), Blend: 15},
		{Image: plain(4, 4, blue), Blend: 9},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(skipped) != 2 {
		t.Errorf("modes écartés %v, attendu deux valeurs distinctes", skipped)
	}
}

// TestComposeRefusesEmptyLayer garde l'autre refus : un calque sans image est
// une donnée manquante, pas un calque transparent.
func TestComposeRefusesEmptyLayer(t *testing.T) {
	_, _, err := Compose(4, 4, []Layer{{Blend: Blit}})
	if err == nil {
		t.Fatal("calque sans image accepté, attendu un refus")
	}
}

// TestComposeRefusesEmptyCanvas garde la toile : composer sur rien rendrait une
// image vide qu'on prendrait pour une peau noire.
func TestComposeRefusesEmptyCanvas(t *testing.T) {
	for _, d := range [][2]int{{0, 4}, {4, 0}, {-1, 4}} {
		if _, _, err := Compose(d[0], d[1], nil); err == nil {
			t.Errorf("toile de %d × %d acceptée, attendu un refus", d[0], d[1])
		}
	}
}

// TestFullTellsRegionApart garde la distinction entre un calque de fond et un
// calque de région : c'est elle qui décide si l'image couvre la toile.
func TestFullTellsRegionApart(t *testing.T) {
	if !(Layer{}).Full() {
		t.Error("un calque sans région devrait couvrir la toile")
	}
	if (Layer{Region: Region{W: 4, H: 4}}).Full() {
		t.Error("un calque avec région ne devrait pas couvrir la toile")
	}
}
