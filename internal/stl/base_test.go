// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

package stl

import (
	"math"
	"testing"
)

// baseParams rend des réglages fins, pour que les relevés du socle tiennent en
// une fraction de seconde.
func baseParams() Params {
	return Params{Voxel: 0.25, Thickness: 0.5}
}

// legs fabrique deux pavés posés au sol et écartés, comme deux jambes : c'est
// la figure sur laquelle un socle se juge, puisque rien ne les relie.
func legs() []Facet {
	return append(brick(Point{0, 0, 0}, Point{4, 4, 30}),
		brick(Point{16, 0, 0}, Point{20, 4, 30})...)
}

// TestBaseJoinsWhatOnlyTheFloorShared garde l'effet attendu du socle : deux
// pièces qui ne se touchaient que par le plateau sortent d'un seul tenant.
func TestBaseJoinsWhatOnlyTheFloorShared(t *testing.T) {
	loose, err := Solidify(legs(), baseParams())
	if err != nil {
		t.Fatal(err)
	}
	if n := loose.Parts(); n != 2 {
		t.Fatalf("%d morceaux sans socle, attendu 2 : la figure de départ ne vaut rien", n)
	}
	soup := append(legs(), Base(legs(), 3, Smooth)...)
	joined, err := Solidify(soup, baseParams())
	if err != nil {
		t.Fatal(err)
	}
	check(t, joined)
	if n := joined.Parts(); n != 1 {
		t.Errorf("%d morceaux avec socle, attendu 1", n)
	}
}

// TestBaseHugsTheFootprint garde que le socle suit l'emprise au sol au lieu de
// la circonscrire.
//
// Deux jambes écartées de seize millimètres tiennent dans une bande étroite :
// le disque qui les entourerait serait large de vingt dans les deux sens, là
// où le socle ne déborde que de sa marge.
func TestBaseHugsTheFootprint(t *testing.T) {
	base := Base(legs(), 3, Smooth)
	if base == nil {
		t.Fatal("aucun socle")
	}
	lo, hi := Bounds(base)
	wide, deep := hi[0]-lo[0], hi[1]-lo[1]
	t.Logf("socle de %.1f × %.1f mm", wide, deep)
	if deep > wide/2 {
		t.Errorf("socle de %.1f × %.1f mm : il circonscrit au lieu de suivre", wide, deep)
	}
}

// TestBaseStaysUnderTheFigure garde que le socle se pose sous la figure et ne
// monte pas dedans : sa hauteur est celle qu'on demande, prise vers le bas.
func TestBaseStaysUnderTheFigure(t *testing.T) {
	const height = 3.0
	figure := legs()
	floor, _ := Bounds(figure)
	lo, hi := Bounds(Base(figure, height, Smooth))
	if math.Abs(hi[2]-floor[2]) > 1e-9 {
		t.Errorf("dessus du socle à %.3f, sol de la figure à %.3f", hi[2], floor[2])
	}
	if got := hi[2] - lo[2]; math.Abs(got-height) > 1e-9 {
		t.Errorf("socle haut de %.3f mm, attendu %.1f", got, height)
	}
}

// TestBaseIgnoresWhatHangsInTheAir garde que l'assise suit ce qui pose et non
// ce qui surplombe : une arme déployée ne doit pas l'étaler sur toute sa
// portée.
func TestBaseIgnoresWhatHangsInTheAir(t *testing.T) {
	// Une barre horizontale à vingt millimètres du sol, large de cent.
	figure := append(legs(), brick(Point{-40, 1, 20}, Point{60, 3, 22})...)
	lo, hi := Bounds(Base(figure, 3, Smooth))
	if wide := hi[0] - lo[0]; wide > 40 {
		t.Errorf("socle large de %.1f mm : la barre suspendue l'a étalé", wide)
	}
}

// TestBaseOffGivesNothing garde qu'une épaisseur nulle ne pose rien du tout.
func TestBaseOffGivesNothing(t *testing.T) {
	if got := Base(legs(), 0, Smooth); got != nil {
		t.Errorf("%d facettes posées pour un socle nul", len(got))
	}
}
