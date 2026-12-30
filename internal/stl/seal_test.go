// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

package stl

import "testing"

// shell rend une boîte ouverte sur le dessus, de côté side et de hauteur 20.
// C'est la forme d'une patte de créature : une coque dont le jeu ne montre
// jamais le dedans, et que rien ne ferme par le haut.
func shell(side float64) []Facet {
	return box(Point{0, 0, 0}, Point{side, side, 20}, true)
}

// TestSealFillsNarrowShell garde le cas qui motive le comblage : une coque
// dont l'ouverture est plus étroite que le rayon se remplit, au lieu de rester
// creuse et de recevoir des supports qu'on ne peut plus atteindre.
func TestSealFillsNarrowShell(t *testing.T) {
	p := Params{Voxel: 0.25, Thickness: 0.5}
	open, err := Solidify(shell(4), p)
	if err != nil {
		t.Fatal(err)
	}
	hollow := check(t, open)

	p.Seal = 3
	closed, err := Solidify(shell(4), p)
	if err != nil {
		t.Fatal(err)
	}
	solid := check(t, closed)

	if solid <= hollow*1.5 {
		t.Errorf("volume %.0f comblé contre %.0f creux, attendu bien plus", solid, hollow)
	}
	// Une coque de 4 de côté et 20 de haut, pleine, fait environ 320 ;
	// l'épaississement d'un quart de part et d'autre la porte un peu au-delà.
	if solid < 300 || solid > 420 {
		t.Errorf("volume %.0f, attendu la coque pleine, soit entre 300 et 420", solid)
	}
}

// TestSealKeepsWideShellOpen garde l'autre versant : une coque largement
// ouverte reste creuse. Sans cette borne, le comblage remplirait aussi ce que
// le modèle veut ouvert.
//
// Le volume monte tout de même d'environ un dixième, et c'est attendu : une
// boule qui roule le long d'une paroi n'atteint pas le fond des angles
// rentrants, qui reçoivent un congé de son rayon. Ce qui se vérifie ici est
// que la coque reste une coque — pleine, elle ferait huit mille.
func TestSealKeepsWideShellOpen(t *testing.T) {
	p := Params{Voxel: 0.25, Thickness: 0.5, Seal: 1}
	closed, err := Solidify(shell(20), p)
	if err != nil {
		t.Fatal(err)
	}
	got := check(t, closed)

	p.Seal = 0
	open, err := Solidify(shell(20), p)
	if err != nil {
		t.Fatal(err)
	}
	want := check(t, open)

	if got > want*1.25 {
		t.Errorf("volume %.0f avec comblage contre %.0f sans, au-delà du congé des angles", got, want)
	}
	if got > 2000 {
		t.Errorf("volume %.0f, la coque large s'est remplie", got)
	}
}

// TestSealKeepsPiecesApart vérifie qu'un espace plus large que le rayon n'est
// pas soudé. C'est ce qui sépare deux bottes, deux doigts, une épaulière d'un
// casque : les combler déformerait la figurine.
func TestSealKeepsPiecesApart(t *testing.T) {
	soup := append(box(Point{0, 0, 0}, Point{5, 5, 5}, false),
		box(Point{15, 0, 0}, Point{20, 5, 5}, false)...)
	m, err := Solidify(soup, Params{Voxel: 0.25, Thickness: 0.5, Seal: 2})
	if err != nil {
		t.Fatal(err)
	}
	check(t, m)
	if n := m.Parts(); n != 2 {
		t.Errorf("%d morceaux, attendu 2 : les deux blocs ont été reliés", n)
	}
}

// TestSealOnlyAddsMatter garde l'invariant qui rend le comblage sûr : il ne
// retire jamais de matière, donc il ne peut pas ouvrir un maillage que la
// grille avait fermé. C'est la même garantie que pour separate.
func TestSealOnlyAddsMatter(t *testing.T) {
	p := Params{Voxel: 0.25, Thickness: 0.5, Seal: 2}
	g, err := newGrid(shell(4), p)
	if err != nil {
		t.Fatal(err)
	}
	before := g.empty.count()
	if n := g.seal(p.Seal); n != 0 {
		t.Errorf("%d cellules comblées au second passage, attendu aucune", n)
	}
	if after := g.empty.count(); after != before {
		t.Errorf("%d cellules vides après un second comblage, attendu %d", after, before)
	}
}

// TestSealIgnoresTinyRadius garde le cas limite : un rayon qui ne couvre pas
// une cellule ne comble rien, et ne doit pas non plus coûter un parcours de
// grille.
func TestSealIgnoresTinyRadius(t *testing.T) {
	g, err := newGrid(shell(4), Params{Voxel: 0.25, Thickness: 0.5})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range []float64{0, 0.1} {
		if n := g.seal(r); n != 0 {
			t.Errorf("rayon %.2f : %d cellules comblées, attendu aucune", r, n)
		}
	}
}

// TestSealWidensTheMargin garde la marge que le comblage réclame. Sans elle
// aucune boule ne tient entre la figurine et le bord, le dehors n'offre plus
// de centre, tout se referme jusqu'à la face de la grille — et l'extraction
// sort de ses tableaux au premier cube du bord.
func TestSealWidensTheMargin(t *testing.T) {
	p := Params{Voxel: 0.25, Thickness: 0.5}
	narrow, err := newGrid(shell(4), p)
	if err != nil {
		t.Fatal(err)
	}
	p.Seal = 3
	wide, err := newGrid(shell(4), p)
	if err != nil {
		t.Fatal(err)
	}
	for k := range 3 {
		if gap := wide.origin[k] - narrow.origin[k]; gap > -p.Seal+1e-9 {
			t.Errorf("axe %d : origine reculée de %.3f, attendu au moins %.3f", k, -gap, p.Seal)
		}
		if wide.n[k] <= narrow.n[k] {
			t.Errorf("axe %d : %d cellules avec comblage contre %d sans", k, wide.n[k], narrow.n[k])
		}
	}
}
