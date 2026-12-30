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

// framing est le cadrage d'une ou plusieurs vues : le point autour duquel on
// tourne, et le rayon qui doit tenir dans l'image.
//
// Le rayon vient de la sphère englobante et non de la silhouette. Un cadrage
// serré sur ce qu'on voit tire mieux parti de l'image, mais il change à chaque
// degré de rotation : la figurine enflerait et maigrirait en tournant.
//
// Le cadrage est séparé de la projection pour qu'une même valeur serve
// plusieurs maillages. Deux vues d'un même objet — le modèle et le solide qu'on
// en tire — doivent être à la même échelle, faute de quoi la comparaison ment
// sur la seule chose qu'elle prétend montrer.
type framing struct {
	center [3]float64
	radius float64
}

// fit rend le cadrage qui tient tous les maillages donnés.
func fit(meshes ...Mesh) framing {
	lo := [3]float64{math.MaxFloat64, math.MaxFloat64, math.MaxFloat64}
	hi := [3]float64{-math.MaxFloat64, -math.MaxFloat64, -math.MaxFloat64}
	for _, m := range meshes {
		for _, p := range m.Points {
			for k := range 3 {
				lo[k], hi[k] = min(lo[k], float64(p[k])), max(hi[k], float64(p[k]))
			}
		}
	}
	var f framing
	if lo[0] > hi[0] {
		return framing{radius: 1} // aucun sommet : il n'y a rien à cadrer.
	}
	for k := range 3 {
		f.center[k] = (lo[k] + hi[k]) / 2
	}
	for _, m := range meshes {
		for _, p := range m.Points {
			var d float64
			for k := range 3 {
				e := float64(p[k]) - f.center[k]
				d += e * e
			}
			f.radius = max(f.radius, math.Sqrt(d))
		}
	}
	if f.radius == 0 {
		f.radius = 1 // un maillage réduit à un point n'a pas d'échelle propre.
	}
	return f
}

// screen place les sommets dans le repère de l'image : x vers la droite, y vers
// le bas, z vers le fond, tous trois en pixels.
//
// Les trois axes partagent l'échelle. Autrement la normale d'une face, déduite
// de ses sommets projetés, serait déformée en profondeur et l'ombrage mentirait.
func (c camera) screen(points [][3]float32, f framing, n int) [][3]float32 {
	scale := (1 - 2*margin) * float64(n) / (2 * f.radius)
	half := float64(n) / 2
	out := make([][3]float32, len(points))
	for i, p := range points {
		d := [3]float64{
			float64(p[0]) - f.center[0],
			float64(p[1]) - f.center[1],
			float64(p[2]) - f.center[2],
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
