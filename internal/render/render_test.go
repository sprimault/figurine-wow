// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

package render

import (
	"image"
	"math"
	"strconv"
	"testing"
)

// cube fabrique un cube centré sur l'origine, faces vers l'extérieur.
func cube(side float32) Mesh {
	h := side / 2
	return Mesh{
		Points: [][3]float32{
			{-h, -h, -h}, {h, -h, -h}, {h, h, -h}, {-h, h, -h},
			{-h, -h, h}, {h, -h, h}, {h, h, h}, {-h, h, h},
		},
		Triangles: [][3]int32{
			{0, 2, 1}, {0, 3, 2}, // z bas
			{4, 5, 6}, {4, 6, 7}, // z haut
			{0, 1, 5}, {0, 5, 4}, // y bas
			{3, 6, 2}, {3, 7, 6}, // y haut
			{0, 4, 7}, {0, 7, 3}, // x bas
			{1, 2, 6}, {1, 6, 5}, // x haut
		},
	}
}

// sphere fabrique une sphère maillée. Elle sert aux mesures : à 670 anneaux,
// elle porte autant de triangles et de sommets qu'une figurine voxelisée, donc
// la même charge que le rendu rencontre pour de vrai.
func sphere(rings, sectors int) Mesh {
	m := Mesh{}
	for i := range rings + 1 {
		phi := math.Pi * float64(i) / float64(rings)
		for j := range sectors {
			theta := 2 * math.Pi * float64(j) / float64(sectors)
			m.Points = append(m.Points, [3]float32{
				float32(math.Sin(phi) * math.Cos(theta)),
				float32(math.Sin(phi) * math.Sin(theta)),
				float32(math.Cos(phi)),
			})
		}
	}
	for i := range rings {
		for j := range sectors {
			a, b := int32(i*sectors+j), int32(i*sectors+(j+1)%sectors)
			s := int32(sectors)
			m.Triangles = append(m.Triangles, [3]int32{a, b, a + s}, [3]int32{b, b + s, a + s})
		}
	}
	return m
}

// BenchmarkBands mesure le rendu selon le nombre de bandes. C'est ce qui fixe
// le découpage : au-delà d'un certain nombre, le filtrage des triangles, refait
// par chaque bande, coûte plus que le parallélisme ne rapporte.
func BenchmarkBands(b *testing.B) {
	m := sphere(670, 670)
	for _, bands := range []int{1, 2, 4, 8, 12, 24, 48, 96} {
		b.Run(strconv.Itoa(bands), func(b *testing.B) {
			for b.Loop() {
				frameBands(m, Fit(m), View{Yaw: 30, Pitch: 20}, 1200, bands)
			}
		})
	}
}

// extent mesure la silhouette : nombre de lignes et de colonnes portant autre
// chose que le fond.
func extent(img *image.Gray) (rows, cols int) {
	n := img.Stride
	col := make([]bool, n)
	for y := range n {
		hit := false
		for x := range n {
			if img.Pix[y*n+x] != background {
				hit, col[x] = true, true
			}
		}
		if hit {
			rows++
		}
	}
	for _, c := range col {
		if c {
			cols++
		}
	}
	return rows, cols
}

// TestEmptyMesh vérifie qu'un maillage sans triangle rend une image de la bonne
// taille, uniformément vide — et non une panique sur une sphère englobante
// qu'on ne peut pas calculer.
func TestEmptyMesh(t *testing.T) {
	img := Render(Mesh{}, View{}, 32)
	if got := img.Bounds().Dx(); got != 32 {
		t.Fatalf("côté %d, attendu 32", got)
	}
	for i, v := range img.Pix {
		if v != background {
			t.Fatalf("pixel %d vaut %#x, le fond est attendu", i, v)
		}
	}
}

// TestFraming confronte la silhouette d'un cube à la taille que le cadrage par
// sphère englobante lui réserve. C'est ce qui garde la marge et l'échelle : une
// figurine qui remplirait l'image serait rognée en tournant.
func TestFraming(t *testing.T) {
	const size = 200
	img := Render(cube(2), View{}, size)

	// Le cube est vu de face : sa silhouette est un carré de son côté, à
	// l'échelle que screen tire du rayon de la sphère englobante.
	scale := (1 - 2*margin) * size / (2 * math.Sqrt(3))
	want := int(math.Round(2 * scale))
	rows, cols := extent(img)
	for _, got := range []int{rows, cols} {
		if got < want-2 || got > want+2 {
			t.Errorf("silhouette de %d pixels, attendu %d", got, want)
		}
	}
}

// TestFramingStable vérifie que la hauteur d'un objet ne dépend pas de l'angle
// sous lequel on le regarde. C'est la propriété que le cadrage par sphère
// englobante achète, et la raison de ne pas serrer sur la silhouette : sans
// elle, les deux vues d'une comparaison cessent de se superposer dès qu'on
// tourne.
func TestFramingStable(t *testing.T) {
	const size = 160
	rows, _ := extent(Render(cube(2), View{}, size))
	for _, yaw := range []float64{17, 45, 90, 213} {
		got, _ := extent(Render(cube(2), View{Yaw: yaw}, size))
		if got < rows-1 || got > rows+1 {
			t.Errorf("à %.0f°, hauteur de %d pixels, attendu %d", yaw, got, rows)
		}
	}
}

// TestDepth vérifie que le pixel garde la face la plus proche de l'œil, quel
// que soit l'ordre dans lequel les triangles arrivent.
func TestDepth(t *testing.T) {
	// Deux triangles qui se recouvrent, d'inclinaisons différentes donc de gris
	// différents : le plus proche est celui dont la profondeur est la plus
	// faible, et c'est son gris qui doit rester.
	near := [3][3]float32{{10, 10, 1}, {50, 10, 1}, {10, 50, 1}}
	far := [3][3]float32{{10, 10, 9}, {50, 10, 9}, {10, 50, 20}}

	alone := blank(64)
	raster(alone.img, alone.depth, near[0], near[1], near[2], 0, 64)
	want := alone.img.Pix[20*64+20]

	for _, order := range [][2][3][3]float32{{near, far}, {far, near}} {
		b := blank(64)
		for _, tri := range order {
			raster(b.img, b.depth, tri[0], tri[1], tri[2], 0, 64)
		}
		if got := b.img.Pix[20*64+20]; got != want {
			t.Errorf("gris %#x, attendu celui de la face proche %#x", got, want)
		}
	}
}

// buffer tient une image de travail et son tampon de profondeur.
type buffer struct {
	img   *image.Gray
	depth []float32
}

// blank monte une image vide de n pixels de côté, profondeur au plus loin.
func blank(n int) buffer {
	img := image.NewGray(image.Rect(0, 0, n, n))
	for i := range img.Pix {
		img.Pix[i] = background
	}
	depth := make([]float32, n*n)
	for i := range depth {
		depth[i] = math.MaxFloat32
	}
	return buffer{img, depth}
}

// TestShadeExtremes vérifie les deux bouts de l'ombrage : une face qui fait
// front à la lumière est au plus clair, une face qui la contient dans son plan
// est au plus sombre.
func TestShadeExtremes(t *testing.T) {
	// Deux vecteurs orthogonaux à la lumière, dont le produit vectoriel lui est
	// donc parallèle : la face qu'ils engendrent lui fait front.
	p := unit(cross(light, [3]float32{1, 0, 0}))
	q := unit(cross(light, p))
	if got := shade([3]float32{}, p, q); got != bright {
		t.Errorf("face face à la lumière : %#x, attendu %#x", got, bright)
	}

	// La lumière dans le plan de la face : sa normale lui est perpendiculaire.
	if got := shade([3]float32{}, light, p); got != ambient {
		t.Errorf("face dans l'axe de la lumière : %#x, attendu %#x", got, ambient)
	}
}

// TestShadeDegenerate vérifie qu'un triangle d'aire nulle ne donne ni panique ni
// gris aberrant. La voxelisation en produit, et rien n'en préserve le
// rastériseur.
func TestShadeDegenerate(t *testing.T) {
	a := [3]float32{1, 2, 3}
	if got := shade(a, a, a); got != ambient {
		t.Errorf("triangle dégénéré : %#x, attendu %#x", got, ambient)
	}
}

// cross rend le produit vectoriel, pour fabriquer des faces d'orientation
// choisie.
func cross(a, b [3]float32) [3]float32 {
	return [3]float32{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

// TestRasterOffscreen vérifie qu'un triangle qui déborde largement de l'image
// n'écrit que dedans. Le cadrage ne le produit pas, mais rien n'empêche un
// appelant de le demander.
func TestRasterOffscreen(t *testing.T) {
	b := blank(16)
	raster(b.img, b.depth, [3]float32{-500, -500, 0}, [3]float32{500, -500, 0}, [3]float32{0, 500, 0}, 0, 16)
	if b.img.Pix[0] == background {
		t.Error("le coin devrait être couvert")
	}
}

// TestBands confronte le rendu en bandes au rendu d'un seul tenant : découper
// l'image entre plusieurs goroutines ne doit pas changer un pixel.
//
// C'est la propriété que la parallélisation met en jeu. Une bande qui déborde
// sur sa voisine, ou un triangle rejeté par les deux bandes qu'il chevauche,
// laisse une couture que seule cette comparaison attrape — l'image reste
// plausible.
func TestBands(t *testing.T) {
	const n = 97 // premier, pour que les bandes tombent mal.
	m := cube(2)
	m.Points = append(m.Points, [3]float32{3, 1, -1}, [3]float32{-3, 1, 1})
	m.Triangles = append(m.Triangles, [3]int32{1, 8, 9}, [3]int32{4, 9, 8})

	v := View{Yaw: 23, Pitch: 14}
	f := Fit(m)
	want := frameBands(m, f, v, n, 1)
	for _, bands := range []int{2, 3, 7, 16, n, 2 * n} {
		got := frameBands(m, f, v, n, bands)
		if string(got.Pix) != string(want.Pix) {
			t.Errorf("%d bandes : l'image diffère du rendu d'un seul tenant", bands)
		}
	}
}

// cell découpe une case de la planche, à la colonne et à la ligne données.
func cell(p *image.Gray, size, col, row int) string {
	out := make([]byte, 0, size*size)
	for y := range size {
		at := (row*size+y)*p.Stride + col*size
		out = append(out, p.Pix[at:at+size]...)
	}
	return string(out)
}

// TestCompare vérifie la planche : deux colonnes sur quatre lignes, un angle
// par ligne, et l'angle de départ qui commande la première.
func TestCompare(t *testing.T) {
	const size = 60
	// Un cube flanqué d'un éperon sur +X : les quatre quarts de tour ne peuvent
	// pas se ressembler.
	left := cube(2)
	left.Points = append(left.Points, [3]float32{3, 0, 0})
	left.Triangles = append(left.Triangles, [3]int32{1, 2, 8})
	right := cube(1.6)

	p := Compare(left, right, View{}, size)
	if w, h := p.Bounds().Dx(), p.Bounds().Dy(); w != 2*size || h != 4*size {
		t.Fatalf("planche de %d × %d, attendu %d × %d", w, h, 2*size, 4*size)
	}

	for row := 1; row < 4; row++ {
		if cell(p, size, 0, row) == cell(p, size, 0, 0) {
			t.Errorf("ligne %d : le modèle y est identique à la première", row)
		}
	}
	if cell(p, size, 1, 0) == cell(p, size, 0, 0) {
		t.Error("les deux colonnes montrent la même chose")
	}

	// L'angle de départ commande la première ligne : c'est par lui que
	// l'appelant ouvre la planche sur la face du personnage, non sur un profil.
	turned := Compare(left, right, View{Yaw: 90}, size)
	if cell(turned, size, 0, 0) != cell(p, size, 0, 1) {
		t.Error("partir d'un quart de tour devrait ouvrir sur la deuxième ligne de la planche droite")
	}
}

// TestCompareSharesFraming vérifie que les deux colonnes sont à la même
// échelle.
//
// C'est ce que la planche prétend montrer : ce que la solidification ajoute au
// modèle. Chaque colonne cadrée sur son propre maillage, le plus petit serait
// agrandi pour remplir sa case, et deux objets de tailles différentes
// paraîtraient identiques — la planche serait plausible et fausse.
func TestCompareSharesFraming(t *testing.T) {
	const size = 80
	big, small := cube(2), cube(1)

	p := Compare(big, small, View{}, size)
	extentOf := func(col int) int {
		rows := 0
		for y := range size {
			at := y*p.Stride + col*size
			for _, v := range p.Pix[at : at+size] {
				if v != background {
					rows++
					break
				}
			}
		}
		return rows
	}
	left, right := extentOf(0), extentOf(1)
	if ratio := float64(left) / float64(right); ratio < 1.8 || ratio > 2.2 {
		t.Errorf("rapport des hauteurs %.2f (%d et %d pixels), attendu 2", ratio, left, right)
	}
}

// TestBasisOrientation fixe la convention de la caméra : à angles nuls, +X va à
// droite de l'image, +Z en haut, et le regard suit +Y. Tout le reste en dépend,
// à commencer par l'ordre des vues de la planche.
func TestBasisOrientation(t *testing.T) {
	m := Mesh{
		Points:    [][3]float32{{1, 0, 0}, {0, 0, 1}, {0, 1, 0}, {-1, -1, -1}},
		Triangles: [][3]int32{{0, 1, 2}},
	}
	pts := basis(View{}).screen(m.Points, Fit(m), 100)
	if pts[0][0] <= 50 {
		t.Errorf("+X devrait être à droite du centre, x = %.1f", pts[0][0])
	}
	if pts[1][1] >= 50 {
		t.Errorf("+Z devrait être au-dessus du centre, y = %.1f", pts[1][1])
	}
	if pts[2][2] <= 0 {
		t.Errorf("+Y devrait s'éloigner de l'œil, z = %.1f", pts[2][2])
	}
}
