// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

package stl

import "testing"

// TestHeightWraps vérifie que la lecture boucle sur la carte. Les modèles du
// jeu posent couramment des coordonnées hors de [0, 1[, et un rabattement sur
// le bord étirerait la dernière colonne sur toute la pièce.
func TestHeightWraps(t *testing.T) {
	h := &Height{W: 2, H: 1, Z: []float32{0, 1}}
	for _, c := range []struct {
		u    float64
		want float64
	}{{0.1, 0}, {0.6, 1}, {1.1, 0}, {1.6, 1}, {-0.4, 1}} {
		if got := h.at(c.u, 0); got != c.want {
			t.Errorf("at(%.1f) = %v, attendu %v", c.u, got, c.want)
		}
	}
}

// TestHeightWithoutMapIsFlat vérifie qu'une carte absente laisse la surface
// où elle est. Une pièce dont la texture manque sort lisse, pas creusée.
func TestHeightWithoutMapIsFlat(t *testing.T) {
	var h *Height
	if got := h.at(0.5, 0.5); got != 1 {
		t.Errorf("sans carte, at rend %v, attendu 1", got)
	}
	if got := (&Height{}).at(0.5, 0.5); got != 1 {
		t.Errorf("carte vide, at rend %v, attendu 1", got)
	}
}

// TestSinkOnlyRemoves vérifie que la gravure ne fait qu'enlever de la matière,
// et jamais en ajouter : une bosse créerait un surplomb, donc un support.
func TestSinkOnlyRemoves(t *testing.T) {
	f := Facet{
		Points:  [3]Point{{0, 0, 0}, {10, 0, 0}, {0, 10, 0}},
		Normals: [3]Point{{0, 0, 1}, {0, 0, 1}, {0, 0, 1}},
		// Le second sommet vise le pixel clair, à droite de la carte : à
		// 1 pile, le bouclage le ramènerait sur le creux.
		UV:     [3][2]float64{{0, 0}, {0.75, 0}, {0, 1}},
		Relief: &Height{W: 2, H: 1, Z: []float32{0, 1}},
	}
	q := curve(f)
	for _, c := range []struct {
		u, v, w float64
		sunk    bool
	}{{1, 0, 0, true}, {0, 1, 0, false}} {
		p := q.sink(q.at(c.u, c.v, c.w), c.u, c.v, c.w, 2)
		d := p[2] - q.at(c.u, c.v, c.w)[2]
		if c.sunk && d >= 0 {
			t.Errorf("le creux n'enfonce pas : %v", d)
		}
		if !c.sunk && d != 0 {
			t.Errorf("la crête bouge de %v, attendu 0", d)
		}
	}
}

// TestSinkStaysWithinAmplitude vérifie que la gravure ne descend jamais plus
// bas que l'amplitude demandée. C'est ce qui permet de la borner par
// l'épaisseur des parois sans avoir à vérifier le résultat.
func TestSinkStaysWithinAmplitude(t *testing.T) {
	f := Facet{
		Points:  [3]Point{{0, 0, 0}, {10, 0, 0}, {0, 10, 0}},
		Normals: [3]Point{{0, 0, 1}, {0, 0, 1}, {0, 0, 1}},
		UV:      [3][2]float64{{0, 0}, {1, 0}, {0, 1}},
		Relief:  &Height{W: 1, H: 1, Z: []float32{0}},
	}
	q := curve(f)
	p := q.sink(q.at(1, 0, 0), 1, 0, 0, 3)
	if d := q.at(1, 0, 0)[2] - p[2]; d != 3 {
		t.Errorf("creusé de %v, attendu 3", d)
	}
}

// TestEachCarvesOnlyWithRelief vérifie qu'une facette sans carte traverse le
// découpage sans bouger, quelle que soit l'amplitude.
func TestEachCarvesOnlyWithRelief(t *testing.T) {
	f := Facet{
		Points:  [3]Point{{0, 0, 0}, {10, 0, 0}, {0, 10, 0}},
		Normals: [3]Point{{0, 0, 1}, {0, 0, 1}, {0, 0, 1}},
	}
	q := curve(f)
	q.each(4, 5, func(tr [3]Point) {
		for _, p := range tr {
			if p[2] != 0 {
				t.Fatalf("sans carte, un point sort du plan : %v", p)
			}
		}
	})
}
