// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

package stl

import "testing"

// brick rend les douze facettes d'un pavé, normales de face. Deux pavés
// écartés l'un de l'autre sont le cas que le pontage a à trancher, et le pavé
// est la forme la plus sobre qui le pose : ses faces sont planes, donc rien du
// bombement des carreaux ne vient brouiller l'écart mesuré.
func brick(lo, hi Point) []Facet {
	corner := func(x, y, z int) Point {
		p := lo
		for k, v := range [3]int{x, y, z} {
			if v == 1 {
				p[k] = hi[k]
			}
		}
		return p
	}
	var out []Facet
	quad := func(n Point, a, b, c, d [3]int) {
		for _, t := range [2][3][3]int{{a, b, c}, {a, c, d}} {
			f := Facet{}
			for k := range 3 {
				f.Points[k] = corner(t[k][0], t[k][1], t[k][2])
				f.Normals[k] = n
			}
			out = append(out, f)
		}
	}
	quad(Point{0, 0, -1}, [3]int{0, 0, 0}, [3]int{0, 1, 0}, [3]int{1, 1, 0}, [3]int{1, 0, 0})
	quad(Point{0, 0, 1}, [3]int{0, 0, 1}, [3]int{1, 0, 1}, [3]int{1, 1, 1}, [3]int{0, 1, 1})
	quad(Point{0, -1, 0}, [3]int{0, 0, 0}, [3]int{1, 0, 0}, [3]int{1, 0, 1}, [3]int{0, 0, 1})
	quad(Point{0, 1, 0}, [3]int{0, 1, 0}, [3]int{0, 1, 1}, [3]int{1, 1, 1}, [3]int{1, 1, 0})
	quad(Point{-1, 0, 0}, [3]int{0, 0, 0}, [3]int{0, 0, 1}, [3]int{0, 1, 1}, [3]int{0, 1, 0})
	quad(Point{1, 0, 0}, [3]int{1, 0, 0}, [3]int{1, 1, 0}, [3]int{1, 1, 1}, [3]int{1, 0, 1})
	return out
}

// bridgeParams rend les réglages des relevés de pontage : une grille fine
// devant les pavés, et un seuil de deux millimètres pour que les écarts
// éprouvés tiennent de part et d'autre sans être à la limite.
func bridgeParams(gap float64) Params {
	return Params{Voxel: 0.25, Thickness: 0.5, Bridge: gap}
}

// TestBridgeJoinsAFloatingPiece garde la réparation. Un morceau en l'air et
// proche est ce qu'un modèle du jeu produit sans le vouloir : la corde d'un
// arc, une lame rapportée, des surfaces que rien n'oblige à se toucher
// puisqu'à l'écran il suffit qu'elles se recouvrent.
func TestBridgeJoinsAFloatingPiece(t *testing.T) {
	facets := append(brick(Point{0, 0, 0}, Point{6, 6, 6}),
		brick(Point{7, 2, 2}, Point{9, 4, 4})...)
	m, err := Solidify(facets, bridgeParams(2))
	if err != nil {
		t.Fatal(err)
	}
	check(t, m)
	if n := m.Parts(); n != 1 {
		t.Errorf("%d morceaux, attendu 1 : le morceau en l'air n'a pas été relié", n)
	}
}

// TestBridgeLeavesAStandingPieceAlone garde la limite qui sépare l'éclat de la
// pièce voulue. Les deux pavés descendent au même sol, donc les deux posent
// sur le plateau et s'impriment tels quels — c'est la situation d'un familier
// à côté de son maître, que rien d'autre ne distinguerait d'un morceau tombé.
func TestBridgeLeavesAStandingPieceAlone(t *testing.T) {
	facets := append(brick(Point{0, 0, 0}, Point{6, 6, 6}),
		brick(Point{7, 2, 0}, Point{9, 4, 4})...)
	m, err := Solidify(facets, bridgeParams(2))
	if err != nil {
		t.Fatal(err)
	}
	check(t, m)
	if n := m.Parts(); n != 2 {
		t.Errorf("%d morceaux, attendu 2 : une pièce posée au sol a été soudée sans raison", n)
	}
}

// TestBridgeGivesUpBeyondItsReach garde le seuil. Un morceau loin de tout vaut
// mieux signalé que rattrapé : une barre plus longue que large se verrait
// davantage que le défaut qu'elle répare.
func TestBridgeGivesUpBeyondItsReach(t *testing.T) {
	facets := append(brick(Point{0, 0, 0}, Point{6, 6, 6}),
		brick(Point{12, 2, 2}, Point{14, 4, 4})...)
	m, err := Solidify(facets, bridgeParams(2))
	if err != nil {
		t.Fatal(err)
	}
	check(t, m)
	if n := m.Parts(); n != 2 {
		t.Errorf("%d morceaux, attendu 2 : un morceau hors de portée a été relié", n)
	}
}

// TestBridgeOffDoesNothing garde que la passe se débranche. Un seuil nul est
// ce que demande qui veut voir la figurine telle que le modèle la donne, sans
// la matière que le pontage ajoute.
func TestBridgeOffDoesNothing(t *testing.T) {
	facets := append(brick(Point{0, 0, 0}, Point{6, 6, 6}),
		brick(Point{7, 2, 2}, Point{9, 4, 4})...)
	m, err := Solidify(facets, bridgeParams(0))
	if err != nil {
		t.Fatal(err)
	}
	check(t, m)
	if n := m.Parts(); n != 2 {
		t.Errorf("%d morceaux, attendu 2 : le pontage a agi alors qu'il est à zéro", n)
	}
}
