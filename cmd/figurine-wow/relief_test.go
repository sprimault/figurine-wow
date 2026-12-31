// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"math"
	"testing"

	"github.com/sprimault/figurine-wow/internal/figurine"
	"github.com/sprimault/figurine-wow/internal/m2"
)

// TestLuminanceFollowsTheEye vérifie la pondération des trois canaux. Une
// moyenne simple creuserait un aplat bleu autant qu'un noir.
func TestLuminanceFollowsTheEye(t *testing.T) {
	if got := luminance(0, 0, 0); got != 0 {
		t.Errorf("noir = %v, attendu 0", got)
	}
	if got := luminance(255, 255, 255); math.Abs(float64(got)-1) > 1e-6 {
		t.Errorf("blanc = %v, attendu 1", got)
	}
	if luminance(0, 255, 0) <= luminance(0, 0, 255) {
		t.Error("le bleu pèse autant que le vert")
	}
}

// TestShrinkAverages vérifie que la réduction moyenne les blocs, et qu'un
// facteur inférieur à deux laisse la carte telle quelle.
func TestShrinkAverages(t *testing.T) {
	z := []float32{0, 1, 0, 1}
	got, w, h := shrink(z, 2, 2, 2)
	if w != 1 || h != 1 || len(got) != 1 {
		t.Fatalf("carte %d × %d, attendu 1 × 1", w, h)
	}
	if got[0] != 0.5 {
		t.Errorf("moyenne %v, attendu 0,5", got[0])
	}
	if out, w, h := shrink(z, 2, 2, 1); w != 2 || h != 2 || &out[0] != &z[0] {
		t.Error("un facteur de 1 recopie la carte au lieu de la rendre")
	}
}

// TestShrinkKeepsTheLastBlock vérifie qu'une carte dont le côté n'est pas un
// multiple du facteur garde sa dernière colonne. Un bloc tronqué moyenne ce
// qu'il a, il ne lit pas au-delà.
func TestShrinkKeepsTheLastBlock(t *testing.T) {
	z := []float32{0, 0, 1}
	got, w, h := shrink(z, 3, 1, 2)
	if w != 2 || h != 1 {
		t.Fatalf("carte %d × %d, attendu 2 × 1", w, h)
	}
	if got[1] != 1 {
		t.Errorf("dernier bloc %v, attendu 1", got[1])
	}
}

// TestLocalContrastIgnoresFlatShades vérifie qu'un aplat ne se creuse pas,
// quelle que soit sa clarté, et qu'une ligne plus sombre que son voisinage se
// creuse. C'est toute la différence avec la gravure de la luminance brute :
// un cuir noir uni sortait entièrement creusé.
func TestLocalContrastIgnoresFlatShades(t *testing.T) {
	for _, shade := range []float32{0, 0.3, 1} {
		z := make([]float32, 9)
		for i := range z {
			z[i] = shade
		}
		ones := []float32{1, 1, 1, 1, 1, 1, 1, 1, 1}
		for i, v := range localContrast(z, ones, 3, 3) {
			if v != 1 {
				t.Errorf("aplat à %v : le point %d est creusé à %v", shade, i, v)
			}
		}
	}
	z := []float32{1, 1, 1, 1, 0, 1, 1, 1, 1}
	ones := []float32{1, 1, 1, 1, 1, 1, 1, 1, 1}
	got := localContrast(z, ones, 3, 3)
	if got[4] >= 1 {
		t.Errorf("la ligne sombre n'est pas creusée : %v", got[4])
	}
	if got[0] != 1 {
		t.Errorf("le voisinage clair est creusé à %v", got[0])
	}
}

// TestTexelsPerMMFollowsTheScale vérifie que l'estimation suit la taille de la
// pièce : une figurine deux fois plus grande voit ses pixels deux fois plus
// petits, donc filtre deux fois moins.
func TestTexelsPerMMFollowsTheScale(t *testing.T) {
	s := figurine.Surface{Triangles: []figurine.Triangle{{
		Points: [3]m2.Vec3{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}},
		UV:     [3][2]float64{{0, 0}, {1, 0}, {0, 1}},
	}}}
	one := texelsPerMM(s, 100, 100, 1)
	if math.Abs(one-100) > 1e-6 {
		t.Errorf("%v pixels par mm, attendu 100", one)
	}
	if two := texelsPerMM(s, 100, 100, 2); math.Abs(two*2-one) > 1e-6 {
		t.Errorf("à l'échelle double : %v, attendu %v", two, one/2)
	}
}

// TestTexelsPerMMRefusesDegenerate vérifie qu'une surface sans aire ne rend
// aucune échelle. Un triangle plat dans l'image, ou dans l'espace, ne dit rien
// de la taille d'un pixel, et son rapport serait infini.
func TestTexelsPerMMRefusesDegenerate(t *testing.T) {
	flat := figurine.Surface{Triangles: []figurine.Triangle{{
		Points: [3]m2.Vec3{{0, 0, 0}, {1, 0, 0}, {2, 0, 0}},
		UV:     [3][2]float64{{0, 0}, {1, 0}, {0, 1}},
	}}}
	if got := texelsPerMM(flat, 100, 100, 1); got != 0 {
		t.Errorf("triangle sans aire : %v, attendu 0", got)
	}
	noUV := figurine.Surface{Triangles: []figurine.Triangle{{
		Points: [3]m2.Vec3{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}},
	}}}
	if got := texelsPerMM(noUV, 100, 100, 1); got != 0 {
		t.Errorf("sans coordonnées : %v, attendu 0", got)
	}
}

// TestReductionKeepsTwoPixelsPerCell vérifie le sens de la division : une
// texture qui pose huit pixels sur une cellule se réduit de quatre, pas de
// seize.
func TestReductionKeepsTwoPixelsPerCell(t *testing.T) {
	// Un triangle d'un millimètre carré qui lit un quart de la toile : sur
	// une image de 64 de côté, cela fait trente-deux pixels par millimètre.
	s := figurine.Surface{Triangles: []figurine.Triangle{{
		Points: [3]m2.Vec3{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}},
		UV:     [3][2]float64{{0, 0}, {0.5, 0}, {0, 0.5}},
	}}}
	if got := texelsPerMM(s, 64, 64, 1); got != 32 {
		t.Fatalf("densité %v, attendu 32", got)
	}
	// Trente-deux pixels par millimètre sur une cellule de 0,25 mm font
	// huit pixels par cellule, donc une réduction de quatre.
	if got := reduction(s, 64, 64, 1, 0.25); got != 4 {
		t.Errorf("réduction %d, attendu 4", got)
	}
	// Moins de deux pixels par cellule : plus rien à jeter.
	if got := reduction(s, 64, 64, 1, 0.05); got != 1 {
		t.Errorf("réduction %d sur une texture déjà grossière, attendu 1", got)
	}
}

// TestWeightedBlurIgnoresWhatNoFacetReads vérifie qu'un point hors de la pièce
// ne pèse pas dans le voisinage. Sans cela le vide d'une toile, qui est noir,
// passe pour une ombre et empêche tout le reste de paraître sombre.
func TestWeightedBlurIgnoresWhatNoFacetReads(t *testing.T) {
	z := []float32{0, 0, 0, 0, 1, 1, 0, 1, 1}
	used := []float32{0, 0, 0, 0, 1, 1, 0, 1, 1}
	got := weightedBlur(z, used, 3, 3, 1)
	if got[4] != 1 {
		t.Errorf("le voisinage du point 4 vaut %v, attendu 1 : le vide a compté", got[4])
	}
	all := []float32{1, 1, 1, 1, 1, 1, 1, 1, 1}
	if plein := weightedBlur(z, all, 3, 3, 1); plein[4] >= 1 {
		t.Errorf("sans masque le voisinage vaut encore %v : le vide ne compte nulle part", plein[4])
	}
}

// TestStretchRaisesTheMeanWithoutSaturating vérifie que l'égalisation remonte
// les creux sans les écraser contre les bornes : c'est ce qui sépare un relief
// modelé d'une suite de marches.
func TestStretchRaisesTheMeanWithoutSaturating(t *testing.T) {
	z := make([]float32, 256)
	for i := range z {
		z[i] = 1 - float32(i)/2560 // creux de 0 à 0,1 seulement
	}
	avant := mean(z)
	got := stretch(append([]float32(nil), z...))
	apres := mean(got)
	if apres >= avant {
		t.Errorf("creux moyen %v après, %v avant : rien n'a été remonté", 1-apres, 1-avant)
	}
	var fond int
	for _, v := range got {
		if v == 0 {
			fond++
		}
	}
	if fond > len(got)/8 {
		t.Errorf("%d points sur %d sont au fond : la carte sature", fond, len(got))
	}
}

// TestStretchLeavesAnEvenPieceAlone vérifie qu'une carte sans creux le reste.
// L'égalisation porterait sinon un aplat entier au fond de la plage, et la
// pièce maigrirait de toute l'amplitude sans gagner un seul motif.
func TestStretchLeavesAnEvenPieceAlone(t *testing.T) {
	z := make([]float32, 16)
	for i := range z {
		z[i] = 1
	}
	for i, v := range stretch(z) {
		if v != 1 {
			t.Errorf("le point %d d'un aplat est creusé à %v", i, v)
		}
	}
}

// mean rend la moyenne d'une carte.
func mean(z []float32) float32 {
	var sum float32
	for _, v := range z {
		sum += v
	}
	return sum / float32(len(z))
}

// TestLocalContrastReachesTheGrid vérifie que la chaîne égalise, et pas
// seulement que l'égalisation sait le faire : une texture terne doit tout de
// même creuser assez pour qu'une cellule de la grille le voie. L'écart brut y
// vaut quelques centièmes, et sans la remontée toute la pièce sort lisse.
func TestLocalContrastReachesTheGrid(t *testing.T) {
	const n = 16
	z := make([]float32, n*n)
	used := make([]float32, n*n)
	for i := range z {
		z[i], used[i] = 0.5, 1
	}
	for i := range n {
		z[i*n+n/2] = 0.45 // une rayure à peine plus sombre
	}
	got := localContrast(z, used, n, n)
	var deep float32
	for _, v := range got {
		deep = max(deep, 1-v)
	}
	if deep < 0.5 {
		t.Errorf("creux le plus profond %v : une texture terne ne grave rien", deep)
	}
}
