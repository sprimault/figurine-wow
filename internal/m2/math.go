// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

package m2

import "github.com/sprimault/figurine-wow/internal/chunk"

// Vec3 est un point ou un vecteur du repère du jeu.
type Vec3 [3]float64

// Add additionne.
func (a Vec3) Add(b Vec3) Vec3 { return Vec3{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }

// Sub soustrait.
func (a Vec3) Sub(b Vec3) Vec3 { return Vec3{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

// Scale multiplie par un facteur.
func (a Vec3) Scale(f float64) Vec3 {
	return Vec3{a[0] * f, a[1] * f, a[2] * f}
}

// Dot rend le produit scalaire.
func (a Vec3) Dot(b Vec3) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

// Mat est une transformation affine : trois lignes de rotation et d'échelle,
// la translation en quatrième colonne.
type Mat [3][4]float64

// Identity ne déplace rien.
var Identity = Mat{{1, 0, 0, 0}, {0, 1, 0, 0}, {0, 0, 1, 0}}

// Mul compose : n s'applique d'abord, m ensuite.
func (m Mat) Mul(n Mat) Mat {
	var r Mat
	for i := range 3 {
		for j := range 4 {
			r[i][j] = m[i][0]*n[0][j] + m[i][1]*n[1][j] + m[i][2]*n[2][j]
		}
		r[i][3] += m[i][3]
	}
	return r
}

// Apply transforme un point.
func (m Mat) Apply(v Vec3) Vec3 {
	var r Vec3
	for i := range 3 {
		r[i] = m[i][0]*v[0] + m[i][1]*v[1] + m[i][2]*v[2] + m[i][3]
	}
	return r
}

// Rotate transforme une direction : la translation ne s'y applique pas. Les
// matrices d'une pose sont des rotations suivies de translations, sans mise à
// l'échelle ni cisaillement, donc écarter la quatrième colonne suffit — pas
// besoin de l'inverse transposée qu'exigerait une matrice quelconque.
func (m Mat) Rotate(v Vec3) Vec3 {
	var r Vec3
	for i := range 3 {
		r[i] = m[i][0]*v[0] + m[i][1]*v[1] + m[i][2]*v[2]
	}
	return r
}

// Translation déplace de v.
func Translation(v Vec3) Mat {
	return Mat{{1, 0, 0, v[0]}, {0, 1, 0, v[1]}, {0, 0, 1, v[2]}}
}

// rotation convertit un quaternion (x, y, z, w), normalisé ou non.
func rotation(q [4]float64) Mat {
	x, y, z, w := q[0], q[1], q[2], q[3]
	n := x*x + y*y + z*z + w*w
	if n == 0 {
		return Identity
	}
	s := 2 / n
	return Mat{
		{1 - s*(y*y+z*z), s * (x*y - z*w), s * (x*z + y*w), 0},
		{s * (x*y + z*w), 1 - s*(x*x+z*z), s * (y*z - x*w), 0},
		{s * (x*z - y*w), s * (y*z + x*w), 1 - s*(x*x+y*y), 0},
	}
}

// vec3 lit trois flottants d'un bloc. La fonction est ici et non dans
// internal/chunk, qui ignore la géométrie.
func vec3(r *chunk.Reader, o int) Vec3 { return Vec3{r.F32(o), r.F32(o + 4), r.F32(o + 8)} }
