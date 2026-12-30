// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

package render

import "math"

// camera est la base orthonormée du regard : où va la droite de l'image, où va
// son haut, et dans quel sens la profondeur croît.
type camera struct{ right, up, into [3]float64 }

// basis construit cette base à partir des deux angles de la vue.
//
// Le repère du maillage a Z pour verticale et le plateau en Z = 0 : c'est celui
// que laisse stl.Mesh.Drop. À lacet nul, le regard suit donc +Y et l'image
// montre +X à droite ; le tangage élève la caméra, qui plonge vers -Z.
func basis(v View) camera {
	yaw, pitch := v.Yaw*math.Pi/180, v.Pitch*math.Pi/180
	sy, cy := math.Sin(yaw), math.Cos(yaw)
	sp, cp := math.Sin(pitch), math.Cos(pitch)
	return camera{
		right: [3]float64{cy, sy, 0},
		up:    [3]float64{-sy * sp, cy * sp, cp},
		into:  [3]float64{-sy * cp, cy * cp, -sp},
	}
}

// screen place les sommets dans le repère de l'image : x vers la droite, y vers
// le bas, z vers le fond, tous trois en pixels.
//
// Les trois axes partagent l'échelle. Autrement la normale d'une face, déduite
// de ses sommets projetés, serait déformée en profondeur et l'ombrage mentirait.
//
// Cette échelle vient de la sphère englobante et non de la silhouette. Un
// cadrage serré sur ce qu'on voit tire mieux parti de l'image, mais il change à
// chaque degré de rotation : la figurine enflerait et maigrirait en tournant, et
// deux vues qu'on compare cesseraient de se superposer.
func (c camera) screen(points [][3]float32, n int) [][3]float32 {
	lo, hi := points[0], points[0]
	for _, p := range points {
		for k := range 3 {
			lo[k], hi[k] = min(lo[k], p[k]), max(hi[k], p[k])
		}
	}
	var center [3]float64
	for k := range 3 {
		center[k] = (float64(lo[k]) + float64(hi[k])) / 2
	}
	radius := 0.0
	for _, p := range points {
		var d float64
		for k := range 3 {
			e := float64(p[k]) - center[k]
			d += e * e
		}
		radius = max(radius, math.Sqrt(d))
	}
	if radius == 0 {
		radius = 1 // un maillage réduit à un point n'a pas d'échelle propre.
	}

	scale := (1 - 2*margin) * float64(n) / (2 * radius)
	half := float64(n) / 2
	out := make([][3]float32, len(points))
	for i, p := range points {
		d := [3]float64{
			float64(p[0]) - center[0],
			float64(p[1]) - center[1],
			float64(p[2]) - center[2],
		}
		out[i] = [3]float32{
			float32(half + dot(d, c.right)*scale),
			float32(half - dot(d, c.up)*scale),
			float32(dot(d, c.into) * scale),
		}
	}
	return out
}

// dot rend le produit scalaire de deux vecteurs.
func dot(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
