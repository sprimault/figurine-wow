// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

package stl

import (
	"fmt"
	"math"
	"strings"
)

// Design nomme l'habillage d'un socle.
//
// Un habillage travaille la surface du socle, jamais son contour : celui-ci
// suit l'emprise au sol, et une forme imposée — disque, hexagone — serait plus
// large que nécessaire dès qu'un familier étale l'assise sur trois cents
// millimètres.
type Design string

// Les habillages, dans l'ordre où l'aide les montre.
const (
	// Smooth laisse le dessus plan et le flanc évasé.
	Smooth Design = "lisse"
	// Slabs creuse un quadrillage de joints, comme un pavage.
	Slabs Design = "dalles"
	// Rock creuse un bruit doux, comme une pierre usée.
	Rock Design = "rocher"
	// Step descend le flanc en deux paliers, comme un socle de statue.
	Step Design = "gradin"
)

// Designs liste les habillages acceptés.
var Designs = []Design{Smooth, Slabs, Rock, Step}

// Ce qui règle les habillages. Les valeurs sont en millimètres.
const (
	// slabPitch est le pas du pavage, slabGroove la largeur d'un joint et
	// slabDepth sa profondeur. Un joint plus fin que la buse ne s'imprime
	// pas ; plus creux que le demi-millimètre, il mange une assise qui n'en
	// fait que trois.
	slabPitch  = 12.0
	slabGroove = 1.2
	slabDepth  = 0.6
	// rockDepth est l'amplitude du bruit et rockScale la taille de ses
	// cellules. Neuf millimètres donnent un grain qui se lit à côté d'une
	// botte sans concurrencer la gravure des textures.
	rockDepth = 0.9
	rockScale = 9.0
	// stepShare est la part du débord que reprend le palier du gradin.
	stepShare = 0.55
	// fade est la largeur sur laquelle un creux s'éteint près du bord. Sans
	// elle le dessus creusé ne rejoindrait plus le haut du flanc, qui lui
	// reste au niveau du sol.
	fade = 2.5
	// mesh est la maille du dessus travaillé. Elle vaut le tiers du plus fin
	// détail gravé, faute de quoi un joint se perdrait entre deux sommets.
	mesh = 0.4
)

// ParseDesign lit le nom d'un habillage.
//
// Un nom inconnu est une erreur et non un repli sur le dessus lisse : une
// figurine sortie sans son pavage parce qu'on l'a mal orthographié ne se
// découvre qu'à l'impression.
func ParseDesign(s string) (Design, error) {
	for _, d := range Designs {
		if string(d) == s {
			return d, nil
		}
	}
	names := make([]string, len(Designs))
	for i, d := range Designs {
		names[i] = string(d)
	}
	return "", fmt.Errorf("socle %q inconnu : %s", s, strings.Join(names, ", "))
}

// carve rend la profondeur dont le dessus se creuse en un point, habillage
// compris. Elle ne rend jamais de valeur négative : le dessus est le plan sur
// lequel les semelles reposent, donc le dessin s'y enfonce et n'en sort pas.
func (d Design) carve() func(x, y float64) float64 {
	switch d {
	case Slabs:
		return grooves
	case Rock:
		return func(x, y float64) float64 { return rockDepth * noise(x/rockScale, y/rockScale) }
	default:
		return nil
	}
}

// grooves creuse un joint là où le point approche d'une ligne du quadrillage.
//
// Les bords du joint s'adoucissent sur un tiers de sa largeur : une arête
// franche se perdrait de toute façon à la résolution de la grille, et le
// dégradé évite l'escalier qu'elle y laisserait.
func grooves(x, y float64) float64 {
	edge := func(v float64) float64 {
		off := math.Abs(v - slabPitch*math.Round(v/slabPitch))
		half := slabGroove / 2
		switch {
		case off >= half:
			return 0
		case off <= half*2/3:
			return 1
		default:
			return (half - off) / (half / 3)
		}
	}
	return slabDepth * math.Max(edge(x), edge(y))
}

// noise rend un bruit de valeur dans [0, 1], lissé entre les nœuds d'une
// grille entière.
//
// Un bruit de valeur et non de gradient : le socle n'a besoin que d'un relief
// irrégulier, et ce qui distingue les deux — l'absence de motif aux nœuds — ne
// se voit pas sous le millimètre.
func noise(x, y float64) float64 {
	xi, yi := math.Floor(x), math.Floor(y)
	fx, fy := x-xi, y-yi
	// Le lissage d'Hermite : la pente s'annule aux deux bouts, donc les
	// cellules se raccordent sans cassure visible.
	sx := fx * fx * (3 - 2*fx)
	sy := fy * fy * (3 - 2*fy)
	a := hash(int32(xi), int32(yi))
	b := hash(int32(xi)+1, int32(yi))
	c := hash(int32(xi), int32(yi)+1)
	e := hash(int32(xi)+1, int32(yi)+1)
	return (a*(1-sx)+b*sx)*(1-sy) + (c*(1-sx)+e*sx)*sy
}

// hash rend une valeur stable dans [0, 1] pour un nœud de la grille.
//
// Le mélange se fait en entiers signés : les nœuds peuvent être négatifs, et
// les passer en non signés demanderait une conversion que rien ne garantit,
// pour un gain nul — le débordement des multiplications est recherché, et il
// est défini dans les deux cas. Les vingt-quatre bits de poids faible suffisent
// à la fraction qu'on en tire.
func hash(x, y int32) float64 {
	h := int64(x)*0x9e3779b1 + int64(y)*0x85ebca6b
	h ^= h >> 15
	h *= 0x2545f491
	h ^= h >> 13
	return float64(h&0xffffff) / float64(0xffffff)
}

// stepped bâtit le socle en gradin : un flanc droit, un replat, un second
// flanc droit.
//
// C'est le seul habillage qui travaille le profil et non la surface, donc le
// seul à ne pas passer par un dessus creusé.
func stepped(top [][2]float64, ground, height float64) []Facet {
	ledge := offset(top, height*baseFlare*stepShare)
	foot := offset(top, height*baseFlare)
	mid := ground - height/2

	out := lid(top, ground, true)
	out = append(out, band(top, top, ground, mid)...)
	out = append(out, band(top, ledge, mid, mid)...)
	out = append(out, band(ledge, foot, mid, ground-height)...)
	out = append(out, lid(foot, ground-height, false)...)
	return out
}

// band ferme la surface réglée entre deux polygones de mêmes sommets, chacun à
// son altitude. Verticale quand les deux polygones sont égaux, horizontale
// quand les deux altitudes le sont.
func band(upper, lower [][2]float64, high, low float64) []Facet {
	out := make([]Facet, 0, 2*len(upper))
	for i := range upper {
		j := (i + 1) % len(upper)
		a, b := at3(upper[i], high), at3(upper[j], high)
		c, d := at3(lower[j], low), at3(lower[i], low)
		out = append(out, facet(a, b, c), facet(a, c, d))
	}
	return out
}

// carvedLid triangule le dessus d'un socle en y creusant son dessin.
//
// La maille ne peut pas être un éventail comme celle d'un dessus plan : un
// triangle qui va du centre au bord ne porte aucun relief entre ses trois
// sommets. Chaque triangle se coupe donc en deux par le milieu de son plus
// long côté, jusqu'à ce qu'il tienne dans la maille — une bissection et non un
// quadrillage, parce qu'elle régularise des triangles que l'éventail rend très
// allongés.
func carvedLid(poly [][2]float64, z float64, deep func(x, y float64) float64) []Facet {
	drop := withFade(poly, deep)
	at := func(p [2]float64) Point { return at3(p, z-drop(p[0], p[1])) }

	c := center(poly)
	var out []Facet
	for i := range poly {
		split(c, poly[i], poly[(i+1)%len(poly)], func(a, b, d [2]float64) {
			out = append(out, facet(at(a), at(b), at(d)))
		})
	}
	return out
}

// split coupe un triangle par le milieu de son plus long côté, jusqu'à ce
// qu'aucun côté ne dépasse la maille, et rend les morceaux.
func split(a, b, c [2]float64, emit func(a, b, c [2]float64)) {
	ab := math.Hypot(b[0]-a[0], b[1]-a[1])
	bc := math.Hypot(c[0]-b[0], c[1]-b[1])
	ca := math.Hypot(a[0]-c[0], a[1]-c[1])
	switch {
	case ab >= bc && ab >= ca && ab > mesh:
		m := mid(a, b)
		split(a, m, c, emit)
		split(m, b, c, emit)
	case bc >= ca && bc > mesh:
		m := mid(b, c)
		split(a, b, m, emit)
		split(a, m, c, emit)
	case ca > mesh:
		m := mid(c, a)
		split(a, b, m, emit)
		split(m, b, c, emit)
	default:
		emit(a, b, c)
	}
}

// mid rend le milieu d'un segment.
func mid(a, b [2]float64) [2]float64 {
	return [2]float64{(a[0] + b[0]) / 2, (a[1] + b[1]) / 2}
}

// withFade éteint un creux près du bord du polygone.
//
// Le haut du flanc reste au niveau du sol ; un dessus creusé jusqu'au contour
// ne le rejoindrait plus, et le socle s'ouvrirait sur tout son pourtour.
func withFade(poly [][2]float64, deep func(x, y float64) float64) func(x, y float64) float64 {
	return func(x, y float64) float64 {
		d := math.Inf(1)
		for i := range poly {
			j := (i + 1) % len(poly)
			d = math.Min(d, toEdge([2]float64{x, y}, poly[i], poly[j]))
		}
		return deep(x, y) * math.Min(1, d/fade)
	}
}

// toEdge rend la distance d'un point à un segment.
func toEdge(p, a, b [2]float64) float64 {
	dx, dy := b[0]-a[0], b[1]-a[1]
	if n := dx*dx + dy*dy; n > 0 {
		t := math.Min(1, math.Max(0, ((p[0]-a[0])*dx+(p[1]-a[1])*dy)/n))
		return math.Hypot(p[0]-a[0]-t*dx, p[1]-a[1]-t*dy)
	}
	return math.Hypot(p[0]-a[0], p[1]-a[1])
}
