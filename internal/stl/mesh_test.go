// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

package stl

import (
	"math"
	"math/rand"
	"testing"
)

// flat donne à chaque triangle les normales de son propre plan. Le carreau
// construit sur de telles normales est le triangle lui-même : c'est ce qui
// permet aux essais sur des formes anguleuses de mesurer la grille seule, sans
// que la courbure vienne s'y mêler.
func flat(triangles [][3]Point) []Facet {
	out := make([]Facet, len(triangles))
	for i, t := range triangles {
		u, v := sub(t[1], t[0]), sub(t[2], t[0])
		n := Point{u[1]*v[2] - u[2]*v[1], u[2]*v[0] - u[0]*v[2], u[0]*v[1] - u[1]*v[0]}
		if d := math.Sqrt(dot(n, n)); d > 0 {
			for k := range 3 {
				n[k] /= d
			}
		}
		out[i] = Facet{Points: t, Normals: [3]Point{n, n, n}}
	}
	return out
}

// box rend les douze triangles d'une boîte, ou dix si elle est ouverte.
func box(lo, hi Point, skipTop bool) []Facet {
	at := func(i int) Point {
		p := lo
		for k := range 3 {
			if i>>k&1 != 0 {
				p[k] = hi[k]
			}
		}
		return p
	}
	faces := [][4]int{{0, 1, 3, 2}, {0, 1, 5, 4}, {0, 2, 6, 4}, {1, 3, 7, 5}, {2, 3, 7, 6}, {4, 5, 7, 6}}
	if skipTop {
		faces = faces[:5]
	}
	var out [][3]Point
	for _, f := range faces {
		out = append(out, [3]Point{at(f[0]), at(f[1]), at(f[2])}, [3]Point{at(f[0]), at(f[2]), at(f[3])})
	}
	return flat(out)
}

// check exige un maillage fermé, orienté et sans arête partagée par plus de
// deux triangles, et rend son volume.
func check(t *testing.T, m *Mesh) float64 {
	t.Helper()
	edges := map[[2]int32]int{}
	volume := 0.0
	for _, tr := range m.Triangles {
		for i := range 3 {
			edges[[2]int32{tr[i], tr[(i+1)%3]}]++
		}
		var p [3]Point
		for i, v := range tr {
			for k := range 3 {
				p[i][k] = float64(m.Points[v][k])
			}
		}
		volume += (p[0][0]*(p[1][1]*p[2][2]-p[1][2]*p[2][1]) -
			p[0][1]*(p[1][0]*p[2][2]-p[1][2]*p[2][0]) +
			p[0][2]*(p[1][0]*p[2][1]-p[1][1]*p[2][0])) / 6
	}
	for e, n := range edges {
		if n != 1 || edges[[2]int32{e[1], e[0]}] != 1 {
			t.Fatalf("arête %v partagée %d fois dans un sens, %d dans l'autre", e, n, edges[[2]int32{e[1], e[0]}])
		}
	}
	return volume
}

// TestClosedBoxIsFilled compare le volume obtenu à celui, exact, d'un cube
// gonflé.
func TestClosedBoxIsFilled(t *testing.T) {
	m, err := Solidify(box(Point{0, 0, 0}, Point{10, 10, 10}, false), Params{Voxel: 0.25, Thickness: 1})
	if err != nil {
		t.Fatal(err)
	}
	// Cube gonflé d'une demi-épaisseur, aux arêtes arrondies.
	r := 0.5
	want := 1000 + 600*r + 30*math.Pi*r*r + 4.0/3*math.Pi*r*r*r
	if v := check(t, m); math.Abs(v-want) > 0.01*want {
		t.Errorf("volume %.1f, attendu %.1f", v, want)
	}
	if m.Parts() != 1 {
		t.Errorf("%d morceaux", m.Parts())
	}
}

// TestSheetGetsThickness ferme une feuille sans épaisseur, le cas d'une cape.
func TestSheetGetsThickness(t *testing.T) {
	sheet := [][3]Point{{{0, 0, 0}, {20, 0, 0}, {20, 0, 20}}, {{0, 0, 0}, {20, 0, 20}, {0, 0, 20}}}
	m, err := Solidify(flat(sheet), Params{Voxel: 0.3, Thickness: 0.8})
	if err != nil {
		t.Fatal(err)
	}
	check(t, m)
	if size, _ := m.Drop(); math.Abs(float64(size[1])-0.8) > 0.05 {
		t.Errorf("épaisseur %.2f", size[1])
	}
}

// TestDropReportsItsShift vérifie que le déplacement rendu par Drop est bien
// celui qu'elle a appliqué.
//
// C'est ce qui permet de garder un autre maillage dans le même repère — le
// modèle d'avant la grille, dont une vue se compare au solide. Un décalage faux
// les ferait flotter l'un par rapport à l'autre, sans que rien ne le dise.
func TestDropReportsItsShift(t *testing.T) {
	m, err := Solidify(box(Point{4, -7, 2}, Point{9, 1, 13}, false), Params{Voxel: 0.5, Thickness: 1})
	if err != nil {
		t.Fatal(err)
	}
	before := make([][3]float32, len(m.Points))
	copy(before, m.Points)

	_, shift := m.Drop()
	for i, p := range m.Points {
		for k := range 3 {
			if d := p[k] - (before[i][k] + shift[k]); math.Abs(float64(d)) > 1e-5 {
				t.Fatalf("sommet %d, axe %d : écart de %.6f avec le déplacement annoncé", i, k, d)
			}
		}
	}
}

// TestOpenBoxStaysClosed vérifie qu'un creux ouvert n'est pas rempli.
func TestOpenBoxStaysClosed(t *testing.T) {
	m, err := Solidify(box(Point{0, 0, 0}, Point{10, 10, 10}, true), Params{Voxel: 0.25, Thickness: 1})
	if err != nil {
		t.Fatal(err)
	}
	if v := check(t, m); v > 700 {
		t.Errorf("la boîte ouverte a été remplie (%.0f)", v)
	}
}

// TestRandomTriangles cherche les configurations ambiguës dans des amas de
// triangles qui se traversent.
func TestRandomTriangles(t *testing.T) {
	for seed := range int64(40) {
		r := rand.New(rand.NewSource(seed))
		var soup [][3]Point
		for range 60 {
			var tr [3]Point
			c := Point{r.Float64() * 8, r.Float64() * 8, r.Float64() * 8}
			for i := range tr {
				for k := range 3 {
					tr[i][k] = c[k] + r.Float64()*3
				}
			}
			soup = append(soup, tr)
		}
		m, err := Solidify(flat(soup), Params{Voxel: 0.2, Thickness: 0.4})
		if err != nil {
			t.Fatal(err)
		}
		if check(t, m) <= 0 {
			t.Fatal("maillage retourné")
		}
	}
}

// TestPruneDropsSpecks écarte un éclat loin du corps principal et vérifie que
// ce qui reste est toujours fermé : c'est la seule chose qui rende le retrait
// acceptable.
func TestPruneDropsSpecks(t *testing.T) {
	soup := append(box(Point{0, 0, 0}, Point{10, 10, 10}, false),
		box(Point{50, 0, 0}, Point{50.5, 0.5, 0.5}, false)...)
	m, err := Solidify(soup, Params{Voxel: 0.25, Thickness: 0.5})
	if err != nil {
		t.Fatal(err)
	}
	if m.Parts() != 2 {
		t.Fatalf("%d morceaux avant le retrait, attendu 2", m.Parts())
	}
	before := check(t, m)
	points := len(m.Points)

	if n := m.Prune(2); n != 1 {
		t.Fatalf("%d éclats retirés, attendu 1", n)
	}
	if m.Parts() != 1 {
		t.Errorf("%d morceaux après le retrait", m.Parts())
	}
	if after := check(t, m); after >= before {
		t.Errorf("volume %.2f après retrait, %.2f avant", after, before)
	}
	if len(m.Points) >= points {
		t.Errorf("%d points après retrait, %d avant : les sommets de l'éclat n'ont pas été abandonnés", len(m.Points), points)
	}
	for _, tr := range m.Triangles {
		for _, p := range tr {
			if int(p) >= len(m.Points) {
				t.Fatalf("le point %d sort de la table après compactage (%d points)", p, len(m.Points))
			}
			if m.Points[p][0] > 40 {
				t.Errorf("un sommet de l'éclat subsiste en x=%.1f", m.Points[p][0])
			}
		}
	}
}

// TestPruneKeepsAllWhenEverythingIsSmall interdit de rendre un fichier vide :
// sous un seuil que rien n'atteint, mieux vaut tout garder.
func TestPruneKeepsAllWhenEverythingIsSmall(t *testing.T) {
	m, err := Solidify(box(Point{0, 0, 0}, Point{2, 2, 2}, false), Params{Voxel: 0.25, Thickness: 0.5})
	if err != nil {
		t.Fatal(err)
	}
	triangles := len(m.Triangles)
	if n := m.Prune(1000); n != 0 {
		t.Errorf("%d morceaux retirés alors que tout passait sous le seuil", n)
	}
	if len(m.Triangles) != triangles {
		t.Errorf("%d triangles après coup, %d avant", len(m.Triangles), triangles)
	}
}

// TestPruneDropsSlivers garde le cas qu'un critère portant sur la plus grande
// dimension laissait passer : un morceau mince dans une seule direction, mais
// long dans les autres.
//
// Les deux formes sont écartées, l'aiguille comme la plaque. C'est ce que dit
// la solidification : une pièce légitime a reçu l'épaisseur demandée dans les
// trois directions, donc ce qui est plus mince est un fragment sectionné.
func TestPruneDropsSlivers(t *testing.T) {
	for _, c := range []struct {
		name string
		hi   Point
	}{
		{"aiguille longue et fine", Point{54, 1.5, 1.5}},
		{"plaque mince mais large", Point{54, 54, 1.5}},
	} {
		t.Run(c.name, func(t *testing.T) {
			soup := append(box(Point{0, 0, 0}, Point{10, 10, 10}, false),
				box(Point{50, 0, 0}, c.hi, false)...)
			m, err := Solidify(soup, Params{Voxel: 0.25, Thickness: 0.5})
			if err != nil {
				t.Fatal(err)
			}
			if m.Parts() != 2 {
				t.Fatalf("%d morceaux avant le retrait, attendu 2", m.Parts())
			}
			// Le seuil dépasse l'épaisseur des deux formes sans atteindre leur
			// longueur : seule la dimension regardée les départage.
			if n := m.Prune(3); n != 1 {
				t.Fatalf("%d morceaux retirés, attendu 1", n)
			}
			if m.Parts() != 1 {
				t.Errorf("%d morceaux après le retrait", m.Parts())
			}
			check(t, m)
		})
	}
}

// TestPruneLeavesWholePartsAlone garde un maillage que le seuil n'atteint pas.
func TestPruneLeavesWholePartsAlone(t *testing.T) {
	m, err := Solidify(box(Point{0, 0, 0}, Point{10, 10, 10}, false), Params{Voxel: 0.25, Thickness: 1})
	if err != nil {
		t.Fatal(err)
	}
	points := len(m.Points)
	if n := m.Prune(2); n != 0 {
		t.Errorf("%d morceaux retirés sur un maillage d'un seul tenant", n)
	}
	if len(m.Points) != points {
		t.Errorf("%d points après coup, %d avant : le maillage a été recopié sans raison", len(m.Points), points)
	}
}

// refine raffine chaque facette en quatre et repose les sommets nés de la
// division sur la sphère de rayon r, avec leur normale exacte. Elle fabrique
// ainsi une surface dont la réponse est connue : l'octaèdre de ball est trop
// grossier pour mesurer autre chose que ses propres arêtes.
func refine(facets []Facet, r float64, times int) []Facet {
	for range times {
		next := make([]Facet, 0, len(facets)*4)
		on := func(a, b Point) Point {
			m := unit(Point{(a[0] + b[0]) / 2, (a[1] + b[1]) / 2, (a[2] + b[2]) / 2})
			return Point{m[0] * r, m[1] * r, m[2] * r}
		}
		make3 := func(p [3]Point) Facet {
			f := Facet{Points: p}
			for k, v := range p {
				f.Normals[k] = unit(v)
			}
			return f
		}
		for _, f := range facets {
			a, b, c := f.Points[0], f.Points[1], f.Points[2]
			ab, bc, ca := on(a, b), on(b, c), on(c, a)
			next = append(next,
				make3([3]Point{a, ab, ca}),
				make3([3]Point{ab, b, bc}),
				make3([3]Point{ca, bc, c}),
				make3([3]Point{ab, bc, ca}),
			)
		}
		facets = next
	}
	return facets
}

// TestCurvedSphereStaysOnItsSurface garde la fidélité du solide à la surface
// que les normales décrivent. C'est la seule propriété que rien d'autre ne
// garde ici : TestRandomTriangles garde la fermeture, TestCurvedBallFillsOut
// garde que la courbure gonfle, aucun ne dit de combien le résultat s'écarte
// de la forme visée.
//
// Une sphère de normales exactes a une réponse connue — le solide doit
// l'entourer à une demi-épaisseur partout. L'écart mesuré ici vaut quelques
// centièmes de cellule ; il en valait plus du sixième quand la tolérance de
// découpage était prise au quart d'une cellule au lieu du pas de
// quantification, et c'est ce relâchement-là que le test attrape.
func TestCurvedSphereStaysOnItsSurface(t *testing.T) {
	const (
		r     = 10
		voxel = 0.25
		thick = 0.5
	)
	m, err := Solidify(refine(ball(r), r, 2), Params{Voxel: voxel, Thickness: thick})
	if err != nil {
		t.Fatal(err)
	}
	check(t, m)

	want := r + thick/2
	var worst, sum float64
	for _, p := range m.Points {
		d := math.Sqrt(float64(p[0])*float64(p[0]) +
			float64(p[1])*float64(p[1]) + float64(p[2])*float64(p[2]))
		e := math.Abs(d - want)
		sum += e
		worst = math.Max(worst, e)
	}
	mean := sum / float64(len(m.Points))
	t.Logf("écart à la sphère : moyen %.4f mm (%.1f %% de cellule), pire %.4f mm (%.1f %%)",
		mean, 100*mean/voxel, worst, 100*worst/voxel)

	// Le seuil porte sur la moyenne : un sommet isolé peut tomber sur une
	// arête de la grille, la forme d'ensemble non. Il est posé entre les deux
	// valeurs mesurées — 8 % de cellule avec la tolérance dérivée, 20 % avec
	// le quart de cellule d'avant — assez loin de la première pour qu'un
	// arrondi ne le déclenche pas, assez loin de la seconde pour qu'un retour
	// en arrière ne passe pas.
	if limit := 0.13 * voxel; mean > limit {
		t.Errorf("écart moyen %.4f mm à la sphère, au-delà des %.4f admis : la tolérance de découpage a été relâchée", mean, limit)
	}
}
