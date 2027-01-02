// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

package stl

import (
	"cmp"
	"math"
	"slices"
)

// Ce qui règle la forme du socle. Les valeurs sont en millimètres, sauf
// rounding, qui est un nombre de segments.
const (
	// baseRise est la hauteur au-dessous de laquelle un point de la surface
	// compte comme posé. Cinq millimètres prennent la semelle et la patte,
	// et laissent le genou dehors ; l'arc d'un chasseur, suspendu à trente
	// millimètres, ne dilate donc pas l'assise de toute sa portée.
	baseRise = 5.0
	// baseMargin est ce dont le socle déborde de l'emprise. C'est la surface
	// qui colle au plateau, et elle ne se rattrape pas ailleurs : une
	// figurine ne tient aujourd'hui que par deux semelles.
	baseMargin = 4.0
	// baseFlare est la part de la hauteur dont le pied du socle déborde de
	// son dessus. Le flanc s'incline au lieu de tomber droit, ce qui élargit
	// l'accroche sans épaissir la silhouette.
	baseFlare = 0.5
	// baseSink est la part de la hauteur dont le socle monte au-dessus du
	// plan de pose, et donc dont il noie le bas de la figurine.
	//
	// La moitié, et pas un réglage de plus : en deçà, rien n'est gagné sur
	// les supports ; au-delà, il resterait sous les semelles moins que
	// l'épaisseur minimale d'une paroi. La moitié tient les deux bouts
	// quelle que soit l'épaisseur demandée.
	baseSink = 0.5
	// rounding est le nombre de segments par coin. L'enveloppe d'une pose
	// est anguleuse ; la dilater par un disque arrondit ses sommets, et seize
	// segments suffisent à ce qu'on ne lise plus le polygone.
	rounding = 16
)

// Base rend les facettes d'un socle posé sous une soupe, haut de height.
//
// Le socle épouse l'emprise au sol plutôt qu'une forme choisie d'avance : un
// chasseur et son familier occupent trois cents millimètres de large, et le
// disque qui les circonscrirait serait deux fois trop grand. L'enveloppe
// convexe de ce qui touche le sol, dilatée d'une marge, serre au plus près
// quelle que soit la pose.
//
// Ses facettes rejoignent la soupe avant la grille, comme un volume ordinaire :
// la solidification le fusionne avec les pieds par le même chemin que tout le
// reste, sans cas particulier, et la fermeture reste acquise.
// L'habillage travaille la surface et jamais le contour : voir Design.
func Base(facets []Facet, height float64, d Design) []Facet {
	if height <= 0 {
		return nil
	}
	lo, _ := Bounds(facets)
	ground := lo[2]

	var feet [][2]float64
	for _, f := range facets {
		q := curve(f)
		q.each(boundsSteps, 0, func(tr [3]Point) {
			for _, p := range tr {
				if p[2] <= ground+baseRise {
					feet = append(feet, [2]float64{p[0], p[1]})
				}
			}
		})
	}
	top := dilate(hull(feet), baseMargin)
	if len(top) < 3 {
		return nil
	}
	// Le socle monte au-dessus du plan de pose au lieu de se glisser
	// entièrement dessous : ce qui passe sous son dessus — orteils, griffes,
	// bas d'un pan de tissu — cesse d'être en porte-à-faux, et c'est là que
	// le trancheur posait les supports les plus pénibles à retirer. La
	// figurine ne bouge pas pour autant, et la hauteur totale ne gagne que
	// ce qui reste sous elle.
	rest := ground + height*baseSink
	if d == Step {
		return stepped(top, rest, height)
	}
	return extrude(top, offset(top, height*baseFlare), rest, rest-height, d.carve())
}

// hull rend l'enveloppe convexe d'un nuage de points, dans le sens direct.
//
// C'est la marche de Andrew : les points triés, puis deux chaînes d'où l'on
// retire tout sommet que le suivant rend rentrant.
func hull(pts [][2]float64) [][2]float64 {
	if len(pts) < 3 {
		return nil
	}
	sorted := slices.Clone(pts)
	slices.SortFunc(sorted, func(a, b [2]float64) int {
		if c := cmp.Compare(a[0], b[0]); c != 0 {
			return c
		}
		return cmp.Compare(a[1], b[1])
	})
	cross := func(o, a, b [2]float64) float64 {
		return (a[0]-o[0])*(b[1]-o[1]) - (a[1]-o[1])*(b[0]-o[0])
	}
	chain := make([][2]float64, 0, 2*len(sorted))
	for pass := range 2 {
		start := len(chain)
		for i := range sorted {
			p := sorted[i]
			if pass == 1 {
				p = sorted[len(sorted)-1-i]
			}
			for len(chain) >= start+2 && cross(chain[len(chain)-2], chain[len(chain)-1], p) <= 0 {
				chain = chain[:len(chain)-1]
			}
			chain = append(chain, p)
		}
		chain = chain[:len(chain)-1]
	}
	if len(chain) < 3 {
		return nil
	}
	return chain
}

// dilate écarte un polygone convexe de r, en arrondissant ses sommets.
//
// La somme de Minkowski d'un convexe et d'un disque se retrouve en entourant
// chaque sommet d'un cercle et en reprenant l'enveloppe : les arcs en sortent
// sans qu'aucune arête n'ait à être décalée ni recoupée.
func dilate(poly [][2]float64, r float64) [][2]float64 {
	if len(poly) < 3 {
		return nil
	}
	grown := make([][2]float64, 0, len(poly)*rounding)
	for _, p := range poly {
		for k := range rounding {
			a := 2 * math.Pi * float64(k) / rounding
			grown = append(grown, [2]float64{p[0] + r*math.Cos(a), p[1] + r*math.Sin(a)})
		}
	}
	return hull(grown)
}

// offset écarte un polygone convexe de r en gardant ses sommets un à un.
//
// dilate en rendrait un autre, dont le nombre de sommets dépend de l'enveloppe
// qu'il recalcule ; les deux bords d'un flanc doivent se correspondre, donc
// chaque sommet suit ici la bissectrice de ses deux arêtes.
func offset(poly [][2]float64, r float64) [][2]float64 {
	out := make([][2]float64, len(poly))
	for i, p := range poly {
		a := poly[(i-1+len(poly))%len(poly)]
		b := poly[(i+1)%len(poly)]
		// La normale extérieure d'une arête, le polygone tournant dans le
		// sens direct, est sa tangente pivotée d'un quart de tour.
		n1 := rightOf(p, a)
		n2 := rightOf(b, p)
		bis := [2]float64{n1[0] + n2[0], n1[1] + n2[1]}
		d := math.Hypot(bis[0], bis[1])
		if d == 0 {
			out[i] = p
			continue
		}
		bis[0] /= d
		bis[1] /= d
		// Le sommet avance plus que r : il est au coin, donc plus loin de
		// chaque arête que la bissectrice ne l'est d'elle-même.
		step := r / (bis[0]*n1[0] + bis[1]*n1[1])
		out[i] = [2]float64{p[0] + step*bis[0], p[1] + step*bis[1]}
	}
	return out
}

// rightOf rend la normale unitaire extérieure de l'arête qui va de b vers a,
// pour un polygone parcouru dans le sens direct.
func rightOf(a, b [2]float64) [2]float64 {
	t := [2]float64{a[0] - b[0], a[1] - b[1]}
	d := math.Hypot(t[0], t[1])
	if d == 0 {
		return [2]float64{}
	}
	return [2]float64{t[1] / d, -t[0] / d}
}

// extrude ferme le volume entre deux polygones convexes de mêmes sommets,
// l'un à l'altitude high, l'autre à low. Un deep non nul creuse le dessus.
func extrude(top, bottom [][2]float64, high, low float64, deep func(x, y float64) float64) []Facet {
	out := make([]Facet, 0, 4*len(top))
	if deep == nil {
		out = append(out, lid(top, high, true)...)
	} else {
		out = append(out, carvedLid(top, high, deep)...)
	}
	out = append(out, lid(bottom, low, false)...)
	return append(out, band(top, bottom, high, low)...)
}

// lid triangule un polygone convexe en éventail depuis son centre, à plat.
func lid(poly [][2]float64, z float64, up bool) []Facet {
	c := at3(center(poly), z)
	out := make([]Facet, 0, len(poly))
	for i := range poly {
		a, b := at3(poly[i], z), at3(poly[(i+1)%len(poly)], z)
		if up {
			out = append(out, facet(c, a, b))
		} else {
			out = append(out, facet(c, b, a))
		}
	}
	return out
}

// facet bâtit une facette plate : ses trois normales sont celle de son plan,
// sans quoi le carreau de Bézier bomberait une face qui doit rester droite.
func facet(a, b, c Point) Facet {
	u := Point{b[0] - a[0], b[1] - a[1], b[2] - a[2]}
	v := Point{c[0] - a[0], c[1] - a[1], c[2] - a[2]}
	n := Point{u[1]*v[2] - u[2]*v[1], u[2]*v[0] - u[0]*v[2], u[0]*v[1] - u[1]*v[0]}
	if d := math.Sqrt(n[0]*n[0] + n[1]*n[1] + n[2]*n[2]); d > 0 {
		for k := range 3 {
			n[k] /= d
		}
	}
	return Facet{Points: [3]Point{a, b, c}, Normals: [3]Point{n, n, n}}
}

// at3 relève un point du plan à une altitude.
func at3(p [2]float64, z float64) Point {
	return Point{p[0], p[1], z}
}

// center rend le centre de gravité des sommets d'un polygone.
func center(poly [][2]float64) [2]float64 {
	var c [2]float64
	for _, p := range poly {
		c[0] += p[0]
		c[1] += p[1]
	}
	c[0] /= float64(len(poly))
	c[1] /= float64(len(poly))
	return c
}
