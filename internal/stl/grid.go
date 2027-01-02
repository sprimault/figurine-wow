// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

// Package stl transforme une soupe de triangles en solide fermé et l'écrit au
// format STL.
package stl

import (
	"errors"
	"math"
)

// Point est exprimé en millimètres.
type Point [3]float64

// Params règle la fermeture du maillage.
type Params struct {
	Voxel     float64 // pas d'échantillonnage, en mm
	Thickness float64 // épaisseur minimale des parois, en mm
	Seal      float64 // rayon de comblage des creux, en mm
	Relief    float64 // profondeur maximale de la gravure, en mm
	Bridge    float64 // écart jusqu'auquel un morceau isolé est relié, en mm
}

// maxCells borne la mémoire de travail à un peu plus d'un gigaoctet.
const maxCells = 900_000_000

// Codage des distances sur un octet.
const (
	outside = 255 // plus loin que la bande étudiée
	levels  = 254
)

// grid échantillonne la distance à la surface. Une cellule est extérieure si
// on l'atteint depuis le bord sans approcher la surface à moins d'une
// demi-épaisseur ; tout le reste est de la matière.
type grid struct {
	n      [3]int
	origin Point
	voxel  float64
	half   float64
	band   float64
	dist   []uint8
	empty  mask
}

// newGrid échantillonne la surface puis sépare matière et vide.
func newGrid(facets []Facet, p Params) (*grid, error) {
	if len(facets) == 0 {
		return nil, errors.New("aucune surface à imprimer")
	}
	if p.Voxel <= 0 || p.Thickness < 2*p.Voxel {
		return nil, errors.New("l'épaisseur doit valoir au moins deux fois la résolution")
	}
	lo := Point{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := Point{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	patches := make([]patch, len(facets))
	for i, f := range facets {
		for _, v := range [6]Point{f.Points[0], f.Points[1], f.Points[2], f.Normals[0], f.Normals[1], f.Normals[2]} {
			for k := range 3 {
				if math.IsNaN(v[k]) || math.IsInf(v[k], 0) {
					return nil, errors.New("coordonnée invalide dans le modèle")
				}
			}
		}
		patches[i] = curve(f)
		// La boîte se prend sur les carreaux et non sur les sommets : un
		// carreau bombé déborde de ses trois coins, et une grille trop
		// juste tronquerait le renflement au lieu de l'échantillonner.
		patches[i].bounds(&lo, &hi)
	}
	g := &grid{voxel: p.Voxel, half: p.Thickness / 2, band: p.Thickness/2 + 2*p.Voxel}
	total := 1.0
	// La marge s'élargit du rayon de comblage. Sans cela une boule de ce
	// rayon ne tiendrait plus entre la figurine et le bord : le dehors
	// n'offrirait aucun centre, tout se refermerait jusqu'à la face de la
	// grille, et l'extraction sortirait de ses tableaux au premier cube du
	// bord.
	for k := range 3 {
		g.origin[k] = lo[k] - g.half - 2*p.Voxel - p.Seal
		g.n[k] = int((hi[k]-lo[k]+p.Thickness+2*p.Seal)/p.Voxel) + 5
		total *= float64(g.n[k])
	}
	if total > maxCells {
		return nil, errors.New("figurine trop grande pour cette résolution : augmenter -resolution ou réduire -hauteur")
	}
	cells := g.n[0] * g.n[1] * g.n[2]
	g.dist = make([]uint8, cells)
	for i := range g.dist {
		g.dist[i] = outside
	}
	g.empty = newMask(cells)
	// Les sous-facettes ne sont jamais rassemblées : chaque carreau produit
	// les siennes, les reporte, et elles sont oubliées. Un modèle courbé fin
	// en compte des millions, que la mémoire de travail n'a pas à porter.
	//
	// La tolérance est le pas de quantification du champ, et non une
	// fraction de cellule : c'est lui qui borne ce qu'affiner peut encore
	// changer, puisqu'un écart plus fin tombe dans le même niveau et ressort
	// identique. Une bande plus large quantifie plus grossièrement, donc
	// relâche la tolérance d'autant — dépendance qu'une fraction de cellule
	// manquerait.
	//
	// maxSteps peut l'empêcher d'être atteinte sur une facette très bombée.
	// C'est voulu : le plafond protège d'un modèle dont les normales se
	// contredisent, et ce qu'il coûte alors en fidélité vaut mieux que les
	// milliers de sous-triangles qu'il évite.
	tol := g.band / levels
	for i := range patches {
		q := &patches[i]
		q.each(q.steps(tol), p.Relief, g.stamp)
	}
	g.flood()
	g.seal(p.Seal)
	// Le pontage vient après le comblement, qui peut avoir réuni de
	// lui-même deux morceaux proches, et avant la séparation, dont le
	// travail doit porter sur la matière définitive.
	g.bridge(p.Bridge)
	g.separate()
	return g, nil
}

// index rend la position d'une cellule dans les tableaux.
func (g *grid) index(x, y, z int) int { return (z*g.n[1]+y)*g.n[0] + x }

// isEmpty dit si une cellule est à l'extérieur.
func (g *grid) isEmpty(i int) bool { return g.empty.get(i) }

// stamp reporte la distance à un triangle sur les cellules proches.
func (g *grid) stamp(t [3]Point) {
	var lo, hi [3]int
	for k := range 3 {
		a := math.Min(t[0][k], math.Min(t[1][k], t[2][k])) - g.band
		b := math.Max(t[0][k], math.Max(t[1][k], t[2][k])) + g.band
		lo[k] = max(0, int(math.Ceil((a-g.origin[k])/g.voxel)))
		hi[k] = min(g.n[k]-1, int(math.Floor((b-g.origin[k])/g.voxel)))
	}
	limit := g.band * g.band
	for z := lo[2]; z <= hi[2]; z++ {
		for y := lo[1]; y <= hi[1]; y++ {
			for x := lo[0]; x <= hi[0]; x++ {
				p := Point{
					g.origin[0] + float64(x)*g.voxel,
					g.origin[1] + float64(y)*g.voxel,
					g.origin[2] + float64(z)*g.voxel,
				}
				d2 := distance2(p, t)
				if d2 >= limit {
					continue
				}
				q := uint8(math.Round(math.Sqrt(d2) / g.band * levels))
				if i := g.index(x, y, z); q < g.dist[i] {
					g.dist[i] = q
				}
			}
		}
	}
}

// flood marque l'extérieur, segment par segment le long de x.
func (g *grid) flood() {
	wall := uint8(math.Ceil(g.half / g.band * levels))
	free := func(i int) bool { return g.dist[i] > wall && !g.isEmpty(i) }
	stack := []int{0}
	for len(stack) > 0 {
		i := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if !free(i) {
			continue
		}
		x := i % g.n[0]
		row := i - x
		first, last := x, x
		for first > 0 && free(row+first-1) {
			first--
		}
		for last < g.n[0]-1 && free(row+last+1) {
			last++
		}
		for j := first; j <= last; j++ {
			g.empty.set(row + j)
		}
		y, z := row/g.n[0]%g.n[1], row/g.n[0]/g.n[1]
		for _, d := range [][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
			ny, nz := y+d[0], z+d[1]
			if ny < 0 || nz < 0 || ny >= g.n[1] || nz >= g.n[2] {
				continue
			}
			next := g.index(0, ny, nz)
			open := false
			for j := first; j <= last; j++ {
				ok := free(next + j)
				if ok && !open {
					stack = append(stack, next+j)
				}
				open = ok
			}
		}
	}
}

// separate comble les cellules où deux parties ne se toucheraient que par une
// arête ou un coin, cas que la surface extraite ne saurait pas représenter
// proprement.
func (g *grid) separate() {
	corner := cornerOffsets(g)
	fill := func(i int) { g.empty.clear(i) }
	for changed := true; changed; {
		changed = false
		for z := range g.n[2] - 1 {
			for y := range g.n[1] - 1 {
				for x := range g.n[0] - 1 {
					base := g.index(x, y, z)
					mask := g.mask(base, corner)
					if mask == 0 || mask == 255 {
						continue
					}
					if c := ambiguous[mask]; c >= 0 {
						fill(base + corner[c])
						changed = true
					}
				}
			}
		}
	}
}

// cornerOffsets rend les décalages des huit coins d'un cube : le bit k du
// numéro de coin avance d'une cellule sur l'axe k.
func cornerOffsets(g *grid) (c [8]int) {
	for i := range c {
		c[i] = g.index(i&1, i>>1&1, i>>2)
	}
	return c
}

// mask rend un bit par coin, à 1 dans la matière.
func (g *grid) mask(base int, corner [8]int) int {
	m := 0
	for i, o := range corner {
		if !g.isEmpty(base + o) {
			m |= 1 << i
		}
	}
	return m
}

// ambiguous donne, pour chaque configuration de coins qui n'est pas séparable
// par une seule nappe, un coin vide à combler, et -1 pour les autres.
var ambiguous = func() (table [256]int8) {
	parts := func(mask int) int {
		n := 0
		for mask != 0 {
			n++
			seen := mask & -mask
			for {
				grown := seen
				for i := range 8 {
					if seen>>i&1 != 0 {
						grown |= (1<<(i^1) | 1<<(i^2) | 1<<(i^4)) & mask
					}
				}
				if grown == seen {
					break
				}
				seen = grown
			}
			mask &^= seen
		}
		return n
	}
	simple := func(mask int) bool { return parts(mask) <= 1 && parts(255&^mask) <= 1 && !crossed(mask) }
	for mask := range table {
		table[mask] = -1
		if simple(mask) {
			continue
		}
		for i := range 8 {
			if mask>>i&1 == 0 {
				table[mask] = int8(i)
				if simple(mask | 1<<i) {
					break
				}
			}
		}
	}
	return table
}()

// crossed repère une face dont seuls deux coins opposés sont pleins.
func crossed(mask int) bool {
	for axis := range 3 {
		u, v := 1<<((axis+1)%3), 1<<((axis+2)%3)
		for side := range 2 {
			o := side << axis
			a, b := mask>>o&1, mask>>(o|u)&1
			c, d := mask>>(o|v)&1, mask>>(o|u|v)&1
			if a == d && b == c && a != b {
				return true
			}
		}
	}
	return false
}

// value rend la distance signée à la paroi, négative dans la matière.
func (g *grid) value(i int) float64 {
	d := float64(g.dist[i])*g.band/levels - g.half
	if g.isEmpty(i) {
		return math.Max(d, g.voxel*0.01)
	}
	// Au-delà du pas de quantification, c'est l'intérieur d'un volume fermé.
	if d > 2*g.band/levels {
		return -g.voxel * 0.5
	}
	return math.Min(d, -g.voxel*0.01)
}

// distance2 rend le carré de la distance d'un point à un triangle, par région de
// Voronoï.
func distance2(p Point, t [3]Point) float64 {
	a, b, c := t[0], t[1], t[2]
	ab, ac, ap := sub(b, a), sub(c, a), sub(p, a)
	d1, d2 := dot(ab, ap), dot(ac, ap)
	if d1 <= 0 && d2 <= 0 {
		return dot(ap, ap)
	}
	bp := sub(p, b)
	d3, d4 := dot(ab, bp), dot(ac, bp)
	if d3 >= 0 && d4 <= d3 {
		return dot(bp, bp)
	}
	vc := d1*d4 - d3*d2
	if vc <= 0 && d1 >= 0 && d3 <= 0 && d1 > d3 {
		return away(ap, ab, d1/(d1-d3), ac, 0)
	}
	cp := sub(p, c)
	d5, d6 := dot(ab, cp), dot(ac, cp)
	if d6 >= 0 && d5 <= d6 {
		return dot(cp, cp)
	}
	vb := d5*d2 - d1*d6
	if vb <= 0 && d2 >= 0 && d6 <= 0 && d2 > d6 {
		return away(ap, ab, 0, ac, d2/(d2-d6))
	}
	va := d3*d6 - d5*d4
	if va <= 0 && d4 >= d3 && d5 >= d6 && d4-d3+d5-d6 > 0 {
		w := (d4 - d3) / (d4 - d3 + d5 - d6)
		return away(ap, ab, 1-w, ac, w)
	}
	sum := va + vb + vc
	if sum <= 0 {
		// Triangle réduit à un point ou à un segment.
		return math.Min(dot(ap, ap), math.Min(dot(bp, bp), dot(cp, cp)))
	}
	return away(ap, ab, vb/sum, ac, vc/sum)
}

// away rend le carré de la distance au point de coordonnées (v, w) du triangle.
func away(ap, ab Point, v float64, ac Point, w float64) float64 {
	d := Point{ap[0] - v*ab[0] - w*ac[0], ap[1] - v*ab[1] - w*ac[1], ap[2] - v*ab[2] - w*ac[2]}
	return dot(d, d)
}

// sub soustrait.
func sub(a, b Point) Point { return Point{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

// dot rend le produit scalaire.
func dot(a, b Point) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
