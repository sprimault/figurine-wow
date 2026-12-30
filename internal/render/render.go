// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

// Package render dessine un maillage en niveaux de gris, sans rien savoir du
// jeu ni du format de sortie.
//
// Le calcul est fait ici, en Go, et non dans une page : il reste ainsi du code
// que go test atteint. Une vue WebGL écrite à la main serait quelques centaines
// de lignes de JavaScript que rien n'éprouverait, pour le même résultat.
package render

import (
	"image"
	"image/draw"
	"math"
	"runtime"
	"sync"
)

// Mesh est un maillage à sommets partagés. Les champs sont ceux de stl.Mesh,
// qui s'y verse donc sans copie ; une soupe de triangles s'y convertit en
// numérotant ses sommets.
type Mesh struct {
	Points    [][3]float32
	Triangles [][3]int32
}

// View est l'angle de prise de vue, en degrés : Yaw tourne autour de la
// verticale, Pitch élève le regard au-dessus de l'horizon.
type View struct{ Yaw, Pitch float64 }

const (
	// Les trois gris : le vide, une face qui fuit la lumière, une face qui lui
	// fait front. Le fond est sombre et la matière claire parce qu'on juge
	// d'abord une silhouette, et qu'un bord clair se perd sur du blanc.
	background = 0x18
	ambient    = 0x30
	bright     = 0xF0

	// sample est le côté du suréchantillonnage. Deux suffit à effacer l'escalier
	// d'une silhouette ; quatre coûte quatre fois plus pour une différence qui
	// ne se voit plus.
	sample = 2

	// margin est la part du côté laissée libre autour de la sphère englobante.
	margin = 0.04
)

// light éclaire depuis l'épaule gauche de l'observateur, dans le repère de
// l'image. Une lumière strictement frontale écrase le relief : tout ce qui fait
// face au regard prend alors la même valeur.
var light = unit([3]float32{-0.4, -0.5, -0.8})

// Render dessine le maillage sous un angle, dans une image carrée de size
// pixels de côté.
func Render(m Mesh, v View, size int) *image.Gray {
	return shrink(frame(m, Fit(m), v, size*sample))
}

// Compare assemble une planche de deux colonnes : left à gauche, right à
// droite, sur quatre lignes prises tous les quarts de tour depuis from.
//
// Quatre angles plutôt qu'un, parce qu'un seul ne dit pas ce qu'on cherche :
// une arme couchée à plat ne se distingue pas d'une arme tenue tant qu'on
// regarde le personnage de face.
//
// Les deux colonnes partagent un cadrage unique, calculé sur les deux
// maillages : chacune au sien, elles différeraient d'échelle de ce que la
// solidification ajoute, et la planche mentirait sur ce qu'elle compare.
//
// L'angle de départ est à l'appelant : savoir de quel côté regarde le sujet
// demande de connaître d'où vient le maillage, et ce paquet l'ignore.
func Compare(left, right Mesh, from View, size int) *image.Gray {
	out := image.NewGray(image.Rect(0, 0, size*2, size*4))
	shared := Fit(left, right)
	for row, quarter := range [4]float64{0, 90, 180, 270} {
		v := View{Yaw: from.Yaw + quarter, Pitch: from.Pitch}
		for col, m := range [2]Mesh{left, right} {
			view := shrink(frame(m, shared, v, size*sample))
			at := image.Pt(col*size, row*size)
			draw.Draw(out, view.Bounds().Add(at), view, image.Point{}, draw.Src)
		}
	}
	return out
}

// frame dessine une vue à la résolution de travail, avant réduction.
func frame(m Mesh, f Framing, v View, n int) *image.Gray {
	return frameBands(m, f, v, n, runtime.NumCPU())
}

// frameBands dessine la vue en se partageant l'image en bandes de lignes, une
// par goroutine.
//
// Chaque bande n'écrit que dans les lignes qui lui reviennent : ni verrou, ni
// tampon à fusionner. Toutes relisent en revanche la liste entière des
// triangles, et c'est le bon compromis — un maillage de figurine en compte
// bien plus que l'image n'a de pixels, si bien qu'un triangle couvre une ligne
// ou deux. Le refuser coûte deux comparaisons ; le dessiner coûte une racine
// carrée et un parcours.
//
// Le nombre de bandes est un paramètre pour que les tests puissent confronter
// le découpage au rendu d'un seul tenant.
func frameBands(m Mesh, f Framing, v View, n, bands int) *image.Gray {
	img := image.NewGray(image.Rect(0, 0, n, n))
	for i := range img.Pix {
		img.Pix[i] = background
	}
	if len(m.Triangles) == 0 || len(m.Points) == 0 {
		return img
	}

	pts := basis(v).screen(m.Points, f, n)
	depth := make([]float32, n*n)
	for i := range depth {
		depth[i] = math.MaxFloat32
	}

	bands = min(max(bands, 1), n)
	var wg sync.WaitGroup
	for b := range bands {
		top, bottom := b*n/bands, (b+1)*n/bands
		wg.Add(1)
		go func() {
			defer wg.Done()
			for _, t := range m.Triangles {
				raster(img, depth, pts[t[0]], pts[t[1]], pts[t[2]], top, bottom)
			}
		}()
	}
	wg.Wait()
	return img
}

// raster remplit la part d'un triangle qui tombe entre les lignes top et
// bottom, en ne gardant d'un pixel que le plus proche de l'œil.
func raster(img *image.Gray, depth []float32, a, b, c [3]float32, top, bottom int) {
	// Le rejet d'une bande vient en premier : c'est le cas courant, et tout ce
	// qui suit coûte plus cher que deux comparaisons.
	y0, y1 := span(min(a[1], b[1], c[1]), max(a[1], b[1], c[1]), top, bottom)
	if y0 >= y1 {
		return
	}
	area := (b[0]-a[0])*(c[1]-a[1]) - (b[1]-a[1])*(c[0]-a[0])
	if area == 0 {
		return
	}
	g := shade(a, b, c)
	n := img.Stride
	x0, x1 := span(min(a[0], b[0], c[0]), max(a[0], b[0], c[0]), 0, n)

	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			px, py := float32(x)+0.5, float32(y)+0.5
			// Coordonnées barycentriques : u pèse c, v pèse b, le reste pèse a.
			u := ((b[0]-a[0])*(py-a[1]) - (b[1]-a[1])*(px-a[0])) / area
			v := ((px-a[0])*(c[1]-a[1]) - (py-a[1])*(c[0]-a[0])) / area
			if u < 0 || v < 0 || u+v > 1 {
				continue
			}
			z := a[2] + v*(b[2]-a[2]) + u*(c[2]-a[2])
			if at := y*n + x; z < depth[at] {
				depth[at] = z
				img.Pix[at] = g
			}
		}
	}
}

// span rend les bornes entières d'un intervalle de pixels, ramenées entre from
// et to.
func span(lo, hi float32, from, to int) (int, int) {
	return max(int(math.Floor(float64(lo))), from), min(int(math.Ceil(float64(hi)))+1, to)
}

// shade donne le gris d'une face, de l'ambiance à la pleine lumière.
//
// La valeur absolue du produit scalaire, et non sa part positive : le même
// rastériseur montre aussi les surfaces du jeu, qui sont ouvertes et dont on
// voit donc l'envers sans que cela veuille dire qu'il est dans l'ombre. Écarter
// les faces tournées de l'autre côté percerait une cape de part en part.
func shade(a, b, c [3]float32) uint8 {
	u := [3]float32{b[0] - a[0], b[1] - a[1], b[2] - a[2]}
	w := [3]float32{c[0] - a[0], c[1] - a[1], c[2] - a[2]}
	normal := [3]float32{
		u[1]*w[2] - u[2]*w[1],
		u[2]*w[0] - u[0]*w[2],
		u[0]*w[1] - u[1]*w[0],
	}
	l := length(normal)
	if l == 0 {
		return ambient
	}
	d := (normal[0]*light[0] + normal[1]*light[1] + normal[2]*light[2]) / l
	if d < 0 {
		d = -d
	}
	// Arrondi et non troncature : sans le demi, une face pleinement éclairée
	// rend 0xef au lieu de 0xf0, le produit flottant n'atteignant jamais 1.
	return ambient + uint8(min(d, 1)*(bright-ambient)+0.5)
}

// shrink réduit l'image du facteur de suréchantillonnage, en moyennant.
func shrink(big *image.Gray) *image.Gray {
	n := big.Stride / sample
	out := image.NewGray(image.Rect(0, 0, n, n))
	for y := range n {
		for x := range n {
			sum := 0
			for dy := range sample {
				row := (y*sample+dy)*big.Stride + x*sample
				for dx := range sample {
					sum += int(big.Pix[row+dx])
				}
			}
			out.Pix[y*n+x] = uint8(sum / (sample * sample))
		}
	}
	return out
}

// unit rend le vecteur réduit à la longueur un.
func unit(v [3]float32) [3]float32 {
	l := length(v)
	return [3]float32{v[0] / l, v[1] / l, v[2] / l}
}

// length rend la longueur d'un vecteur.
func length(v [3]float32) float32 {
	return float32(math.Sqrt(float64(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])))
}
