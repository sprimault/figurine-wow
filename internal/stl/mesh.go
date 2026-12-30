// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

package stl

import (
	"bufio"
	"encoding/binary"
	"io"
	"math"
)

// Mesh est un maillage à sommets partagés, faces orientées vers l'extérieur.
type Mesh struct {
	Points    [][3]float32
	Triangles [][3]int32
}

// Solidify ferme la surface décrite par les facettes et lui donne partout au
// moins l'épaisseur demandée. Les facettes sont courbées d'après leurs
// normales avant d'être échantillonnées : ce qui s'imprime suit la surface que
// le modèle représente, et non les plans dont il est fait.
func Solidify(facets []Facet, p Params) (*Mesh, error) {
	g, err := newGrid(facets, p)
	if err != nil {
		return nil, err
	}
	return g.extract(), nil
}

// extract applique la méthode des surface nets : un sommet par cube traversé,
// un quadrilatère par arête traversée.
func (g *grid) extract() *Mesh {
	m := &Mesh{}
	corner := cornerOffsets(g)
	layer := g.n[0] * g.n[1]
	below, current := make([]int32, layer), make([]int32, layer)
	for z := range g.n[2] - 1 {
		for y := range g.n[1] - 1 {
			for x := range g.n[0] - 1 {
				base := g.index(x, y, z)
				mask := g.mask(base, corner)
				if mask == 0 || mask == 255 {
					continue
				}
				at := y*g.n[0] + x
				// #nosec G115 -- maxCells borne les sommets bien en deçà de 2^31.
				current[at] = int32(len(m.Points))
				m.Points = append(m.Points, g.crossing(x, y, z, mask, corner))

				// Chaque arête est traitée par le dernier des quatre cubes
				// qui la partagent, une fois leurs sommets connus.
				row := g.n[0]
				solid := mask&1 != 0
				if solid != (mask&2 != 0) {
					m.quad(solid, below[at-row], below[at], current[at], current[at-row])
				}
				if solid != (mask&4 != 0) {
					m.quad(solid, below[at-1], current[at-1], current[at], below[at])
				}
				if solid != (mask&16 != 0) {
					m.quad(solid, current[at-row-1], current[at-row], current[at], current[at-1])
				}
			}
		}
		below, current = current, below
	}
	return m
}

// crossing place le sommet d'un cube à la moyenne des points où la surface coupe
// ses arêtes.
func (g *grid) crossing(x, y, z, mask int, corner [8]int) [3]float32 {
	base := g.index(x, y, z)
	var sum Point
	n := 0.0
	for a := range 8 {
		for axis := range 3 {
			b := a | 1<<axis
			if a == b || mask>>a&1 == mask>>b&1 {
				continue
			}
			va, vb := g.value(base+corner[a]), g.value(base+corner[b])
			p := Point{float64(a & 1), float64(a >> 1 & 1), float64(a >> 2)}
			p[axis] = va / (va - vb)
			for k := range 3 {
				sum[k] += p[k]
			}
			n++
		}
	}
	at := [3]int{x, y, z}
	var out [3]float32
	for k := range 3 {
		out[k] = float32(g.origin[k] + (float64(at[k])+sum[k]/n)*g.voxel)
	}
	return out
}

// quad ajoute un quadrilatère, retourné si la matière est de l'autre côté.
func (m *Mesh) quad(outward bool, a, b, c, d int32) {
	if !outward {
		b, d = d, b
	}
	m.Triangles = append(m.Triangles, [3]int32{a, b, c}, [3]int32{a, c, d})
}

// Drop pose le maillage sur le plateau et le centre. Il rend ses dimensions et
// le déplacement appliqué, que l'appelant reporte sur ce qu'il veut garder dans
// le même repère — le modèle d'avant la grille, par exemple, dont une vue se
// compare au solide.
func (m *Mesh) Drop() (size, shift [3]float32) {
	lo := [3]float32{math.MaxFloat32, math.MaxFloat32, math.MaxFloat32}
	hi := [3]float32{-math.MaxFloat32, -math.MaxFloat32, -math.MaxFloat32}
	for _, p := range m.Points {
		for k := range 3 {
			lo[k], hi[k] = min(lo[k], p[k]), max(hi[k], p[k])
		}
	}
	shift = [3]float32{-(lo[0] + hi[0]) / 2, -(lo[1] + hi[1]) / 2, -lo[2]}
	for i := range m.Points {
		for k := range 3 {
			m.Points[i][k] += shift[k]
		}
	}
	return [3]float32{hi[0] - lo[0], hi[1] - lo[1], hi[2] - lo[2]}, shift
}

// components rend, pour chaque point, le représentant de son morceau.
func (m *Mesh) components() []int32 {
	parent := make([]int32, len(m.Points))
	for i := range parent {
		parent[i] = int32(i)
	}
	find := func(i int32) int32 {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	for _, t := range m.Triangles {
		for _, o := range t[1:] {
			if a, b := find(t[0]), find(o); a != b {
				parent[a] = b
			}
		}
	}
	for i := range parent {
		parent[i] = find(int32(i))
	}
	return parent
}

// Parts compte les morceaux sans contact entre eux. Un point qu'aucun triangle
// n'emploie n'en est pas un.
func (m *Mesh) Parts() int {
	root := m.components()
	seen := make(map[int32]bool)
	for _, t := range m.Triangles {
		seen[root[t[0]]] = true
	}
	return len(seen)
}

// Prune écarte les morceaux dont une dimension n'atteint pas limit, et rend
// leur nombre.
//
// La voxelisation détache de la poussière là où le modèle est plus fin qu'une
// paroi : une pointe de cheveu, le bout d'un sabot. Ces éclats n'impriment rien
// — ils sont sous la buse — mais ils se comptent comme des morceaux et font
// croire à une figurine en miettes. Les retirer est sans danger pour la
// fermeture : chaque morceau sort fermé de la grille, donc en ôter un entier
// laisse les autres intacts.
//
// Le critère porte sur la plus petite dimension, et non sur la plus grande,
// parce que la solidification donne à toute pièce légitime au moins l'épaisseur
// demandée dans les trois directions. Un morceau plus mince que cela ne peut
// être qu'un fragment sectionné par la grille, dont les faces de coupe n'ont pas
// été gonflées : une lamelle de 8 × 2 × 0,2 mm devant un visage, une aiguille au
// bout d'une oreille. Ne regarder que la plus grande dimension les laissait
// passer, et la figurine s'annonçait en morceaux à soutenir pour des débris que
// rien n'imprimera.
//
// Si tout passait sous le seuil, rien n'est retiré : mieux vaut un fichier
// douteux qu'un fichier vide.
func (m *Mesh) Prune(limit float32) int {
	if len(m.Triangles) == 0 {
		return 0
	}
	root := m.components()
	type extent struct{ lo, hi [3]float32 }
	box := map[int32]*extent{}
	for _, t := range m.Triangles {
		e := box[root[t[0]]]
		if e == nil {
			e = &extent{
				lo: [3]float32{math.MaxFloat32, math.MaxFloat32, math.MaxFloat32},
				hi: [3]float32{-math.MaxFloat32, -math.MaxFloat32, -math.MaxFloat32},
			}
			box[root[t[0]]] = e
		}
		for _, p := range t {
			for k, v := range m.Points[p] {
				e.lo[k], e.hi[k] = min(e.lo[k], v), max(e.hi[k], v)
			}
		}
	}

	drop := make(map[int32]bool)
	for r, e := range box {
		if min(e.hi[0]-e.lo[0], e.hi[1]-e.lo[1], e.hi[2]-e.lo[2]) < limit {
			drop[r] = true
		}
	}
	if len(drop) == 0 || len(drop) == len(box) {
		return 0
	}

	kept := m.Triangles[:0]
	for _, t := range m.Triangles {
		if !drop[root[t[0]]] {
			kept = append(kept, t)
		}
	}
	m.Triangles = kept
	m.compact()
	return len(drop)
}

// compact renumérote les points et abandonne ceux qu'aucun triangle n'emploie.
func (m *Mesh) compact() {
	seen := make([]int32, len(m.Points))
	for i := range seen {
		seen[i] = -1
	}
	points := make([][3]float32, 0, len(m.Points))
	for i, t := range m.Triangles {
		for k, p := range t {
			if seen[p] < 0 {
				// #nosec G115 -- le nombre de points ne croît pas ici.
				seen[p] = int32(len(points))
				points = append(points, m.Points[p])
			}
			m.Triangles[i][k] = seen[p]
		}
	}
	m.Points = points
}

// WriteTo écrit le maillage en STL binaire.
func (m *Mesh) WriteTo(w io.Writer) (int64, error) {
	b := bufio.NewWriterSize(w, 1<<20)
	written := int64(0)
	put := func(p []byte) error {
		n, err := b.Write(p)
		written += int64(n)
		return err
	}
	var head [84]byte
	copy(head[:], "figurine-wow")
	// #nosec G115 -- borné par maxCells, comme les sommets.
	binary.LittleEndian.PutUint32(head[80:], uint32(len(m.Triangles)))
	if err := put(head[:]); err != nil {
		return written, err
	}
	var rec [50]byte
	for _, t := range m.Triangles {
		p, q, r := m.Points[t[0]], m.Points[t[1]], m.Points[t[2]]
		for i, v := range [][3]float32{normal(p, q, r), p, q, r} {
			for k := range 3 {
				binary.LittleEndian.PutUint32(rec[12*i+4*k:], math.Float32bits(v[k]))
			}
		}
		if err := put(rec[:]); err != nil {
			return written, err
		}
	}
	return written, b.Flush()
}

// normal rend la normale unitaire d'un triangle, nulle s'il est dégénéré.
func normal(p, q, r [3]float32) [3]float32 {
	u := [3]float32{q[0] - p[0], q[1] - p[1], q[2] - p[2]}
	v := [3]float32{r[0] - p[0], r[1] - p[1], r[2] - p[2]}
	n := [3]float32{u[1]*v[2] - u[2]*v[1], u[2]*v[0] - u[0]*v[2], u[0]*v[1] - u[1]*v[0]}
	l := float32(math.Sqrt(float64(n[0]*n[0] + n[1]*n[1] + n[2]*n[2])))
	if l == 0 {
		return n
	}
	return [3]float32{n[0] / l, n[1] / l, n[2] / l}
}
