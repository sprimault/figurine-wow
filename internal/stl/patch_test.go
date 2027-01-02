// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

package stl

import (
	"math"
	"testing"
)

// unit rend le point à distance 1 de l'origine dans la direction de p.
func unit(p Point) Point {
	d := math.Sqrt(dot(p, p))
	return Point{p[0] / d, p[1] / d, p[2] / d}
}

// ball rend les huit faces d'un octaèdre de rayon r, chaque sommet portant la
// normale de la sphère qui le traverse. C'est le cas d'école de ce que fait la
// courbure : une forme à huit facettes qui prétend être une boule.
func ball(r float64) []Facet {
	axes := [6]Point{{r, 0, 0}, {-r, 0, 0}, {0, r, 0}, {0, -r, 0}, {0, 0, r}, {0, 0, -r}}
	var out []Facet
	for _, i := range [8][3]int{
		{0, 2, 4}, {2, 1, 4}, {1, 3, 4}, {3, 0, 4},
		{2, 0, 5}, {1, 2, 5}, {3, 1, 5}, {0, 3, 5},
	} {
		f := Facet{Points: [3]Point{axes[i[0]], axes[i[1]], axes[i[2]]}}
		for k, p := range f.Points {
			f.Normals[k] = unit(p)
		}
		out = append(out, f)
	}
	return out
}

// TestPatchPassesThroughCorners garde l'interpolation : un carreau qui ne
// passerait pas par ses trois sommets décollerait des facettes voisines, et la
// figurine se fendrait là où deux morceaux se rejoignent.
func TestPatchPassesThroughCorners(t *testing.T) {
	f := Facet{
		Points:  [3]Point{{0, 0, 0}, {4, 0, 0}, {0, 3, 1}},
		Normals: [3]Point{{0, 0, 1}, unit(Point{1, 0, 2}), unit(Point{0, 1, 1})},
	}
	q := curve(f)
	for i, b := range [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}} {
		got := q.at(b[0], b[1], b[2])
		if d := sub(got, f.Points[i]); math.Sqrt(dot(d, d)) > 1e-12 {
			t.Errorf("coin %d en %v, attendu %v", i, got, f.Points[i])
		}
	}
}

// TestFlatFacetStaysFlat garde le cas dégénéré : des normales toutes
// perpendiculaires au plan décrivent une surface plate, et le carreau doit
// rendre le triangle lui-même. Sans cela, chaque arête d'une boîte se
// mettrait à bomber.
func TestFlatFacetStaysFlat(t *testing.T) {
	n := Point{0, 0, 1}
	q := curve(Facet{
		Points:  [3]Point{{0, 0, 5}, {10, 0, 5}, {0, 8, 5}},
		Normals: [3]Point{n, n, n},
	})
	for _, s := range [4][3]float64{{0.5, 0.5, 0}, {0, 0.5, 0.5}, {0.5, 0, 0.5}, {1.0 / 3, 1.0 / 3, 1.0 / 3}} {
		if p := q.at(s[0], s[1], s[2]); math.Abs(p[2]-5) > 1e-12 {
			t.Errorf("en %v le carreau est à z = %.12f, attendu 5", s, p[2])
		}
	}
	if n := q.steps(0.01); n != 1 {
		t.Errorf("%d divisions pour une facette plate, attendu 1", n)
	}
}

// TestCurveBulgesOutward vérifie le sens du renflement : un carreau bâti sur
// des normales divergentes passe du côté où elles pointent. Bomber à l'envers
// creuserait la figurine là où elle devrait être ronde.
func TestCurveBulgesOutward(t *testing.T) {
	f := ball(10)[0]
	q := curve(f)
	mid := q.at(1.0/3, 1.0/3, 1.0/3)
	// Le centre de la facette plate est à r/√3 du centre, la sphère à r.
	flat := math.Sqrt(dot(f.Points[0], f.Points[0])) / math.Sqrt(3)
	got := math.Sqrt(dot(mid, mid))
	if got <= flat+1e-9 {
		t.Errorf("centre du carreau à %.3f du centre, attendu plus que les %.3f de la facette", got, flat)
	}
	if got > 10 {
		t.Errorf("centre du carreau à %.3f, au-delà des 10 de la sphère", got)
	}
}

// TestPatchCenterIsLifted garde le relèvement du point central. Sans lui, le
// carreau s'affaisse au milieu : sur la facette ci-dessous le centre tombe à
// 7,484 du centre de la sphère au lieu de 7,698, et toute une figurine se
// creuse d'autant entre ses arêtes. L'écart est trop ténu pour qu'une mesure de
// volume le voie, d'où ce relevé direct.
func TestPatchCenterIsLifted(t *testing.T) {
	q := curve(ball(10)[0])
	mid := q.at(1.0/3, 1.0/3, 1.0/3)
	if got := math.Sqrt(dot(mid, mid)); math.Abs(got-7.698) > 0.005 {
		t.Errorf("centre à %.4f du centre de la sphère, attendu 7.698", got)
	}
}

// TestSharpEdgeStaysStraight garde la correction du fuseau : sur la tranche
// d'une lame, les deux bouts d'une arête portent les normales des faces
// opposées. Les prendre pour de la courbure gonfle l'arme, défaut constaté sur
// un vrai personnage avant que l'atténuation existe.
func TestSharpEdgeStaysStraight(t *testing.T) {
	// Une tranche de 0,4 mm entre deux faces qui regardent en sens opposés.
	q := curve(Facet{
		Points:  [3]Point{{0, 0, 0}, {0, 0.4, 0}, {20, 0, 0}},
		Normals: [3]Point{{0, -1, 0}, {0, 1, 0}, {0, -1, 0}},
	})
	mid := q.at(0.5, 0.5, 0)
	if math.Abs(mid[1]-0.2) > 1e-9 {
		t.Errorf("milieu de la tranche en y = %.6f, attendu 0.2 : l'arête s'est bombée", mid[1])
	}
	if n := q.steps(0.05); n != 1 {
		t.Errorf("%d divisions pour une arête vive, attendu 1", n)
	}
}

// TestStepsFollowCurvature garde le dosage : une facette plus courbée se
// divise plus. Un nombre fixe gaspillerait sur les surfaces plates et
// laisserait les reliefs anguleux.
func TestStepsFollowCurvature(t *testing.T) {
	gentle := curve(Facet{
		Points:  [3]Point{{0, 0, 0}, {10, 0, 0}, {0, 10, 0}},
		Normals: [3]Point{{0, 0, 1}, unit(Point{0.1, 0, 1}), unit(Point{0, 0.1, 1})},
	})
	sharp := curve(Facet{
		Points:  [3]Point{{0, 0, 0}, {10, 0, 0}, {0, 10, 0}},
		Normals: [3]Point{{0, 0, 1}, unit(Point{0.8, 0, 1}), unit(Point{0, 0.8, 1})},
	})
	a, b := gentle.steps(0.075), sharp.steps(0.075)
	if a >= b {
		t.Errorf("%d divisions pour la facette douce et %d pour la courbée, attendu moins pour la douce", a, b)
	}
	if a < 1 {
		t.Errorf("%d divisions, jamais moins de 1", a)
	}
}

// TestStepsStayBounded garde le plafond : des normales qui se contredisent ne
// doivent pas faire exploser le découpage. Sans borne, une facette abîmée
// occuperait la machine pour rien.
func TestStepsStayBounded(t *testing.T) {
	q := curve(Facet{
		Points:  [3]Point{{0, 0, 0}, {100, 0, 0}, {0, 100, 0}},
		Normals: [3]Point{unit(Point{1, 1, 0.01}), unit(Point{-1, 1, 0.01}), unit(Point{0, -1, 0.01})},
	})
	if n := q.steps(1e-6); n != maxSteps {
		t.Errorf("%d divisions, attendu le plafond de %d", n, maxSteps)
	}
}

// TestEachTilesTheTriangle vérifie le pavage : n divisions donnent n² facettes
// qui recouvrent le triangle sans trou ni recouvrement. L'aire le dit, parce
// qu'un pavage qui se chevauche en rend plus.
func TestEachTilesTheTriangle(t *testing.T) {
	n := Point{0, 0, 1}
	q := curve(Facet{
		Points:  [3]Point{{0, 0, 0}, {6, 0, 0}, {0, 9, 0}},
		Normals: [3]Point{n, n, n},
	})
	for _, steps := range []int{1, 2, 5} {
		count, area := 0, 0.0
		q.each(steps, 0, func(tr [3]Point) {
			count++
			u, v := sub(tr[1], tr[0]), sub(tr[2], tr[0])
			c := Point{u[1]*v[2] - u[2]*v[1], u[2]*v[0] - u[0]*v[2], u[0]*v[1] - u[1]*v[0]}
			area += math.Sqrt(dot(c, c)) / 2
		})
		if count != steps*steps {
			t.Errorf("%d divisions : %d facettes, attendu %d", steps, count, steps*steps)
		}
		if math.Abs(area-27) > 1e-9 {
			t.Errorf("%d divisions : aire %.9f, attendu 27", steps, area)
		}
	}
}

// TestBoundsHoldTheCurve garde l'encadrement : la boîte tirée des points de
// contrôle doit contenir la surface. Si elle ne la contenait pas, la grille
// serait trop courte et tronquerait le renflement.
func TestBoundsHoldTheCurve(t *testing.T) {
	// Trois sommets dans le plan z = 0, mais une normale inclinée : le
	// carreau descend sous le plan, donc hors de la boîte des coins.
	q := curve(Facet{
		Points:  [3]Point{{0, 0, 0}, {10, 0, 0}, {0, 10, 0}},
		Normals: [3]Point{unit(Point{1, 0, 1}), {0, 0, 1}, {0, 0, 1}},
	})
	lo := Point{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := Point{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	q.bounds(&lo, &hi)
	q.each(8, 0, func(tr [3]Point) {
		for _, p := range tr {
			for k := range 3 {
				if p[k] < lo[k]-1e-12 || p[k] > hi[k]+1e-12 {
					t.Fatalf("point %v hors de la boîte %v..%v", p, lo, hi)
				}
			}
		}
	})
	// Et la boîte déborde des trois sommets : c'est ce qui la rend utile,
	// puisqu'une grille taillée sur les coins tronquerait le renflement.
	if lo[2] >= 0 {
		t.Errorf("boîte arrêtée à %.6f en z, attendu sous le plan des trois sommets", lo[2])
	}
}

// TestCurvedBallFillsOut est l'essai d'ensemble : un octaèdre dont les sommets
// portent les normales d'une sphère doit sortir nettement plus plein qu'un
// octaèdre, sans dépasser la sphère. C'est le gain que la courbure apporte à
// une figurine, mesuré plutôt que regardé.
func TestCurvedBallFillsOut(t *testing.T) {
	const r = 10
	curved, err := Solidify(ball(r), Params{Voxel: 0.25, Thickness: 0.5})
	if err != nil {
		t.Fatal(err)
	}
	got := check(t, curved)

	// Les mêmes faces, normales à plat : l'octaèdre reste un octaèdre.
	plain := make([][3]Point, 0, 8)
	for _, f := range ball(r) {
		plain = append(plain, f.Points)
	}
	flatMesh, err := Solidify(flat(plain), Params{Voxel: 0.25, Thickness: 0.5})
	if err != nil {
		t.Fatal(err)
	}
	before := check(t, flatMesh)

	sphere := 4.0 / 3 * math.Pi * r * r * r
	if got <= before*1.5 {
		t.Errorf("volume %.0f contre %.0f sans courbure, attendu bien plus", got, before)
	}
	if got > sphere {
		t.Errorf("volume %.0f, au-delà des %.0f de la sphère", got, sphere)
	}
}

// TestBoundsMeasuresTheSurfaceNotItsHull sépare les deux encadrements du
// carreau, que rien ne distinguait tant qu'un seul appelant existait.
//
// bounds prend l'enveloppe des dix points de contrôle : elle contient la
// surface, ce dont la grille se contente puisqu'une marge ne lui coûte que des
// cellules vides. Bounds mesure la surface elle-même, parce que poser deux
// pièces sur un majorant les décale d'autant plus que leur courbure diffère —
// un millimètre et demi entre un familier et son maître, constaté en prenant
// l'enveloppe pour la réponse.
func TestBoundsMeasuresTheSurfaceNotItsHull(t *testing.T) {
	// Trois sommets dans un même plan, normales divergentes et tournées vers
	// le bas : le coussinet d'une patte, dont la surface passe sous ses coins.
	f := Facet{
		Points: [3]Point{{0, 0, 0}, {4, 0, 0}, {0, 4, 0}},
		Normals: [3]Point{unit(Point{-1, -1, -1}), unit(Point{1, -1, -1}),
			unit(Point{-1, 1, -1})},
	}
	lo, _ := Bounds([]Facet{f})
	q := curve(f)
	dense := math.Inf(1)
	q.each(128, 0, func(tr [3]Point) {
		for _, p := range tr {
			dense = math.Min(dense, p[2])
		}
	})
	if math.Abs(lo[2]-dense) > 1e-4 {
		t.Errorf("Bounds rend %.6f, la surface descend à %.6f : l'échantillonnage manque le bas", lo[2], dense)
	}
	hull := Point{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := Point{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	q.bounds(&hull, &hi)
	if hull[2] >= dense-1e-6 {
		t.Fatalf("enveloppe à %.6f, surface à %.6f : les deux coïncident, le relevé ne garde rien", hull[2], dense)
	}
	if lo[2] <= hull[2]+1e-6 {
		t.Errorf("Bounds rend %.6f, aussi bas que l'enveloppe %.6f : c'est elle qui répond", lo[2], hull[2])
	}
}

// TestBoundsOfNothingUnitesCleanly garde ce que la godoc promet du lot vide.
// Le neutre importe plus que l'élégance : rendre deux points nuls ferait
// passer l'origine pour une altitude mesurée, et un appelant qui unit plusieurs
// lots poserait sa figurine dessus.
func TestBoundsOfNothingUnitesCleanly(t *testing.T) {
	lo, hi := Bounds(nil)
	for k := range 3 {
		if !math.IsInf(lo[k], 1) || !math.IsInf(hi[k], -1) {
			t.Errorf("axe %d : %v..%v, attendu +Inf..-Inf", k, lo[k], hi[k])
		}
	}
}
