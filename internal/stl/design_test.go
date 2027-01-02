// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

package stl

import (
	"math"
	"strings"
	"testing"
)

// TestDesignsKeepTheContour garde ce qui fonde le choix de ces habillages :
// ils travaillent la surface du socle et laissent son contour tranquille.
//
// Sans quoi un dessin coûterait de la largeur, et l'assise d'un chasseur avec
// familier en occupe déjà trois cents millimètres.
func TestDesignsKeepTheContour(t *testing.T) {
	want := func(d Design) (float64, float64) {
		lo, hi := Bounds(Base(legs(), 3, d))
		return hi[0] - lo[0], hi[1] - lo[1]
	}
	w0, d0 := want(Smooth)
	for _, d := range Designs[1:] {
		w, h := want(d)
		if math.Abs(w-w0) > 1e-6 || math.Abs(h-d0) > 1e-6 {
			t.Errorf("%s : %.3f × %.3f mm, le lisse fait %.3f × %.3f", d, w, h, w0, d0)
		}
	}
}

// TestCarvedDesignsOnlyDigDown garde que le dessin s'enfonce au lieu de
// dépasser.
//
// Le dessus du socle est le plan sur lequel les semelles reposent : une bosse
// y noierait une cheville et déplacerait le contact, là où un creux ne touche
// à rien.
func TestCarvedDesignsOnlyDigDown(t *testing.T) {
	_, flat := Bounds(Base(legs(), 3, Smooth))
	rest := flat[2]
	for _, d := range Designs {
		lo, hi := Bounds(Base(legs(), 3, d))
		if hi[2] > rest+1e-9 {
			t.Errorf("%s monte à %.3f, le plan de pose étant à %.3f", d, hi[2], rest)
		}
		if lo[2] < rest-3-1e-9 {
			t.Errorf("%s descend à %.3f, sous les trois millimètres demandés", d, lo[2])
		}
	}
}

// TestCarvedDesignsActuallyCarve garde que dalles et rocher creusent pour de
// bon : un dessin qui rendrait partout zéro passerait les deux relevés
// précédents sans rien dessiner.
func TestCarvedDesignsActuallyCarve(t *testing.T) {
	for _, d := range []Design{Slabs, Rock} {
		deep := d.carve()
		if deep == nil {
			t.Fatalf("%s ne creuse rien", d)
		}
		var most float64
		for x := 0.0; x < 3*slabPitch; x += 0.37 {
			for y := 0.0; y < 3*slabPitch; y += 0.41 {
				v := deep(x, y)
				if v < 0 {
					t.Fatalf("%s : %.3f mm en %.1f,%.1f, un creux ne remonte pas", d, v, x, y)
				}
				most = math.Max(most, v)
			}
		}
		if most < 0.3 {
			t.Errorf("%s ne creuse que %.3f mm : l'imprimante ne le rendrait pas", d, most)
		}
	}
}

// TestCarvedDesignsSurviveTheGrid garde que le dessin se lit encore sur le
// solide, et pas seulement dans les facettes qu'on lui a données.
//
// Le relevé manquait et le défaut s'est vu sur une vraie figurine : un dessus
// creusé dans la soupe peut ressortir lisse, la grille et le comblement des
// creux passant après.
func TestCarvedDesignsSurviveTheGrid(t *testing.T) {
	for _, d := range []Design{Slabs, Rock} {
		base := Base(legs(), 3, d)
		if spread := topSpread(base); spread < 0.3 {
			t.Errorf("%s : %.3f mm de creux dans les facettes mêmes", d, spread)
			continue
		}
		// Avec le comblement des creux, et à la mesure qu'une figurine
		// reçoit : un dessin qui ne lui survit pas n'existe pas.
		p := Params{Voxel: 0.3, Thickness: 1.5, Seal: 1}
		m, err := Solidify(append(legs(), base...), p)
		if err != nil {
			t.Fatal(err)
		}
		var lo, hi float32 = 1e9, -1e9
		for _, p := range m.Points {
			// Le dessus du socle, à l'écart des jambes qui le couvrent.
			if p[1] > 5 && p[2] > -1 && p[2] < 0.6 {
				lo, hi = min(lo, p[2]), max(hi, p[2])
			}
		}
		if got := hi - lo; got < 0.3 {
			t.Errorf("%s : %.3f mm de creux sur le solide, le dessin s'est effacé", d, got)
		}
	}
}

// topSpread rend l'écart de hauteur du dessus d'un socle, celui dont les
// facettes regardent vers le haut.
func topSpread(base []Facet) float64 {
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, f := range base {
		if f.Normals[0][2] <= 0.5 {
			continue
		}
		for _, p := range f.Points {
			lo, hi = math.Min(lo, p[2]), math.Max(hi, p[2])
		}
	}
	if math.IsInf(lo, 1) {
		return 0
	}
	return hi - lo
}

// TestSteppedBaseStaysClosed garde qu'un socle en gradin se solidifie en un
// morceau fermé, son profil à paliers donnant deux arêtes de plus que les
// autres.
func TestSteppedBaseStaysClosed(t *testing.T) {
	soup := append(legs(), Base(legs(), 3, Step)...)
	m, err := Solidify(soup, baseParams())
	if err != nil {
		t.Fatal(err)
	}
	check(t, m)
	if n := m.Parts(); n != 1 {
		t.Errorf("%d morceaux, attendu 1", n)
	}
}

// TestUnknownDesignIsRefused garde qu'un nom mal orthographié s'arrête ici.
//
// Un repli sur le dessus lisse ne se découvrirait qu'à l'impression, six
// heures plus tard.
func TestUnknownDesignIsRefused(t *testing.T) {
	_, err := ParseDesign("granit")
	if err == nil {
		t.Fatal("un habillage inconnu a été accepté")
	}
	for _, d := range Designs {
		if !strings.Contains(err.Error(), string(d)) {
			t.Errorf("l'erreur ne nomme pas %q : %v", d, err)
		}
	}
}

// TestKnownDesignsAreRead garde que chaque habillage se relit sous son nom.
func TestKnownDesignsAreRead(t *testing.T) {
	for _, d := range Designs {
		got, err := ParseDesign(string(d))
		if err != nil || got != d {
			t.Errorf("%q : %v, %v", d, got, err)
		}
	}
}
