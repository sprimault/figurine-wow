// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

package stl

import "math"

// Facet est un triangle du modèle et la direction de la surface à chacun de
// ses sommets.
//
// Un modèle de jeu est taillé pour être vu de loin : ses facettes font
// plusieurs millimètres une fois la figurine à l'échelle, et une figurine
// imprimée telle quelle paraît taillée au couteau. Les normales disent quelle
// surface courbe ces facettes approchent — le jeu s'en sert pour l'éclairage,
// on s'en sert ici pour la géométrie.
type Facet struct {
	Points  [3]Point
	Normals [3]Point
	// UV situe chaque sommet sur la carte de relief. Sans Relief, il n'est
	// pas lu.
	UV [3][2]float64
	// Relief creuse la facette d'après son image. Nil laisse la surface
	// lisse, ce qui est le cas de toute pièce dont la texture manque.
	Relief *Height
}

// patch est le carreau de Bézier cubique qui passe par les trois sommets d'une
// facette en y épousant les normales. C'est la construction des « curved PN
// triangles » : chaque arête devient une cubique dont les points de contrôle
// intermédiaires sont la corde projetée sur le plan tangent de son extrémité,
// et le point central relève le centre pour que le carreau ne s'affaisse pas.
//
// Elle ne demande rien d'autre que la facette elle-même. C'est ce qui la rend
// utilisable ici : deux facettes voisines partagent leurs sommets et donc leurs
// normales, si bien que leur arête commune donne la même courbe des deux côtés,
// sans qu'aucune des deux ait à connaître l'autre.
type patch struct {
	// Les dix points de contrôle, en coordonnées barycentriques (i, j, k)
	// où i + j + k = 3 : les trois sommets, les deux points de chacune des
	// trois arêtes, et le centre.
	p300, p030, p003 Point
	p210, p120       Point
	p021, p012       Point
	p102, p201       Point
	p111             Point
	// Les normales et les coordonnées de texture des trois sommets, et la
	// carte à y lire. Le carreau les porte parce que c'est lui qu'on
	// subdivise : le relief se creuse sur les points du découpage, et non
	// sur les trois sommets d'origine, bien trop écartés pour le rendre.
	normals [3]Point
	uv      [3][2]float64
	relief  *Height
}

// curve construit le carreau d'une facette.
func curve(f Facet) patch {
	a, b, c := f.Points[0], f.Points[1], f.Points[2]
	na, nb, nc := f.Normals[0], f.Normals[1], f.Normals[2]

	// arc dit dans quelle mesure une arête décrit un morceau de surface
	// courbe plutôt qu'une tranche.
	//
	// Sur la tranche d'une lame, les deux bouts de l'arête portent les
	// normales des faces opposées : l'arête traverse l'épaisseur au lieu de
	// longer la surface, et la courber gonfle l'arme en fuseau — défaut
	// constaté sur un vrai personnage. Ce qui distingue les deux cas n'est
	// pas l'écart entre les normales, qui vaut un angle droit sur une
	// surface simplement très courbée, mais l'inclinaison de la normale
	// dans l'axe de l'arête : elle y est parallèle sur une tranche, jamais
	// sur un arc. Le calcul ne tient qu'à l'arête, donc les deux facettes
	// qui la partagent concluent pareil et leur bord commun reste joint.
	arc := func(x, y, nx, ny Point) float64 {
		d := sub(y, x)
		l := math.Sqrt(dot(d, d))
		if l == 0 {
			return 0
		}
		lean := math.Max(math.Abs(dot(d, nx)), math.Abs(dot(d, ny))) / l
		return math.Min(1, math.Max(0, (edgeSlice-lean)/(edgeSlice-edgeArc)))
	}

	// tangent rend le point de contrôle du tiers de l'arête de x vers y,
	// ramené sur le plan tangent en x, d'autant plus que l'arête est un arc.
	tangent := func(x, y, n Point, w float64) Point {
		return Point{
			(2*x[0] + y[0] - w*n[0]) / 3,
			(2*x[1] + y[1] - w*n[1]) / 3,
			(2*x[2] + y[2] - w*n[2]) / 3,
		}
	}

	ab, bc, ca := arc(a, b, na, nb), arc(b, c, nb, nc), arc(c, a, nc, na)
	q := patch{
		p300: a, p030: b, p003: c,
		p210: tangent(a, b, na, ab*dot(sub(b, a), na)),
		p120: tangent(b, a, nb, ab*dot(sub(a, b), nb)),
		p021: tangent(b, c, nb, bc*dot(sub(c, b), nb)),
		p012: tangent(c, b, nc, bc*dot(sub(b, c), nc)),
		p102: tangent(c, a, nc, ca*dot(sub(a, c), nc)),
		p201: tangent(a, c, na, ca*dot(sub(c, a), na)),
	}

	// Le centre : la moyenne des six points d'arête, écartée d'une demi-fois
	// de celle des trois sommets. Sans ce relèvement, le carreau passerait
	// sous le plan de la facette en son milieu.
	var edge, corner Point
	for k := range 3 {
		edge[k] = (q.p210[k] + q.p120[k] + q.p021[k] + q.p012[k] + q.p102[k] + q.p201[k]) / 6
		corner[k] = (a[k] + b[k] + c[k]) / 3
		q.p111[k] = edge[k] + (edge[k]-corner[k])/2
	}
	q.normals, q.uv, q.relief = f.Normals, f.UV, f.Relief
	return q
}

// sink creuse un point du découpage d'après le relief lu à ses coordonnées de
// texture, le long de la normale interpolée.
//
// Le déplacement est toujours négatif : au plus l'amplitude, au moins rien. Une
// gravure enlève de la matière là où l'image est sombre, et la surface d'un
// motif clair reste exactement où le modèle la met.
func (q *patch) sink(p Point, u, v, w, amp float64) Point {
	var uv [2]float64
	for k := range 2 {
		uv[k] = u*q.uv[0][k] + v*q.uv[1][k] + w*q.uv[2][k]
	}
	d := amp * (1 - q.relief.at(uv[0], uv[1]))
	if d <= 0 {
		return p
	}
	var n Point
	for k := range 3 {
		n[k] = u*q.normals[0][k] + v*q.normals[1][k] + w*q.normals[2][k]
	}
	l := math.Sqrt(dot(n, n))
	if l == 0 {
		return p
	}
	for k := range 3 {
		p[k] -= d * n[k] / l
	}
	return p
}

// at évalue le carreau en coordonnées barycentriques. Les trois sommets
// correspondent à (1,0,0), (0,1,0) et (0,0,1).
func (q *patch) at(u, v, w float64) Point {
	u2, v2, w2 := u*u, v*v, w*w
	c := [10]float64{
		u2 * u, v2 * v, w2 * w,
		3 * u2 * v, 3 * u * v2,
		3 * v2 * w, 3 * v * w2,
		3 * w2 * u, 3 * u2 * w,
		6 * u * v * w,
	}
	b := [10]Point{q.p300, q.p030, q.p003, q.p210, q.p120, q.p021, q.p012, q.p102, q.p201, q.p111}
	var out Point
	for i, f := range c {
		for k := range 3 {
			out[k] += f * b[i][k]
		}
	}
	return out
}

// bounds étend lo et hi pour contenir le carreau. L'enveloppe convexe des dix
// points de contrôle contient la surface, donc les encadrer suffit — et c'est
// nécessaire : un carreau bombé sort de la boîte de ses trois sommets.
func (q *patch) bounds(lo, hi *Point) {
	for _, b := range [10]Point{q.p300, q.p030, q.p003, q.p210, q.p120, q.p021, q.p012, q.p102, q.p201, q.p111} {
		for k := range 3 {
			lo[k] = math.Min(lo[k], b[k])
			hi[k] = math.Max(hi[k], b[k])
		}
	}
}

// boundsSteps divise chaque arête pour mesurer la surface d'un carreau. L'écart
// d'une cubique à son découpage décroît comme le carré du nombre de segments :
// seize en laissent moins d'un demi-millième du renflement, soit des microns
// sur une figurine, et coûtent deux cent cinquante-six points par facette.
const boundsSteps = 16

// Bounds rend la boîte qui contient la surface courbée de ces facettes.
//
// Elle ne se confond pas avec celle de leurs sommets. La fermeture courbe
// chaque facette d'après les normales de ses trois coins, et le carreau qui en
// sort déborde d'eux d'autant plus que la courbure est forte : sous les pattes
// d'une créature le débordement passe le millimètre, sous une semelle presque
// plate il est négligeable. C'est donc cette boîte, et non les sommets, qui dit
// où la matière se trouvera — ce que demande qui veut poser deux pièces sur un
// même sol.
//
// Elle échantillonne la surface au lieu d'encadrer les points de contrôle,
// contrairement à ce dont la grille se contente. Les deux réponses diffèrent :
// l'enveloppe de contrôle majore le renflement, d'autant plus que la courbure
// est forte. Dimensionner une grille avec un majorant ne coûte que quelques
// cellules vides, mais poser deux pièces dessus les décale — mesuré à un
// millimètre et demi entre un familier et son maître, dans le mauvais sens.
//
// Sur une tranche vide, lo et hi sortent à l'infini, dans le sens qui laisse
// correcte toute union ultérieure.
func Bounds(facets []Facet) (lo, hi Point) {
	lo = Point{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi = Point{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, f := range facets {
		q := curve(f)
		q.each(boundsSteps, 0, func(tr [3]Point) {
			for _, p := range tr {
				for k := range 3 {
					lo[k] = math.Min(lo[k], p[k])
					hi[k] = math.Max(hi[k], p[k])
				}
			}
		})
	}
	return lo, hi
}

// steps dit en combien de segments diviser chaque arête pour que les facettes
// plates qui en sortent ne s'écartent plus du carreau de plus de tol.
//
// L'écart d'une cubique à sa corde décroît comme le carré du nombre de
// segments, d'où la racine. On le mesure au milieu de chaque arête et au
// centre : ce ne sont pas les extrêmes exacts, mais le carreau est plat aux
// sommets par construction et son renflement est au milieu.
func (q *patch) steps(tol float64) int {
	gap := 0.0
	for _, s := range [4][3]float64{
		{0.5, 0.5, 0},
		{0, 0.5, 0.5},
		{0.5, 0, 0.5},
		{1.0 / 3, 1.0 / 3, 1.0 / 3},
	} {
		curved := q.at(s[0], s[1], s[2])
		var flat Point
		for k := range 3 {
			flat[k] = s[0]*q.p300[k] + s[1]*q.p030[k] + s[2]*q.p003[k]
		}
		d := sub(curved, flat)
		gap = math.Max(gap, dot(d, d))
	}
	n := int(math.Ceil(math.Sqrt(math.Sqrt(gap) / tol)))
	return min(max(n, 1), maxSteps)
}

// Les deux inclinaisons qui séparent un arc d'une tranche, en cosinus de
// l'angle entre la normale et l'arête. Jusqu'à edgeArc, la courbure est pleine :
// un quart de tour entre deux sommets voisins, ce que fait un octaèdre qui
// prétend être une boule, donne 0,707. Au-delà d'edgeSlice, elle est nulle : la
// normale est alors presque dans l'axe de l'arête, ce qui ne décrit aucune
// surface que l'arête longerait.
const (
	edgeArc   = 0.75
	edgeSlice = 0.95
)

// maxSteps borne la division d'une arête. Une facette dont les normales se
// contredisent — un modèle abîmé, un sommet partagé entre deux surfaces qui se
// coupent — demanderait sans cela des milliers de sous-triangles pour rien.
const maxSteps = 16

// each parcourt les facettes plates qui approchent le carreau, divisé en n
// segments par arête. Elles ne sont pas cousues à celles des carreaux voisins,
// et n'ont pas à l'être : ce qui est échantillonné ici est une distance, et le
// maillage fermé sort de la grille, pas de ces facettes.
func (q *patch) each(n int, amp float64, visit func([3]Point)) {
	f := 1 / float64(n)
	carve := amp > 0 && q.relief != nil
	// grid rend le point de la rangée i, colonne j, dans le découpage
	// régulier du triangle barycentrique.
	grid := func(i, j int) Point {
		v := float64(j) * f
		w := float64(i-j) * f
		p := q.at(1-v-w, v, w)
		if carve {
			p = q.sink(p, 1-v-w, v, w, amp)
		}
		return p
	}
	for i := range n {
		for j := 0; j <= i; j++ {
			visit([3]Point{grid(i, j), grid(i+1, j), grid(i+1, j+1)})
			if j < i {
				visit([3]Point{grid(i, j), grid(i+1, j+1), grid(i, j+1)})
			}
		}
	}
}
