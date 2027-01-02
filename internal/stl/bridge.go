// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

package stl

import "math"

// piece décrit un morceau de matière par une de ses cellules, son volume et la
// rangée la plus basse qu'il occupe.
type piece struct {
	seed  int
	size  int
	floor int
}

// bridge relie au plus proche voisin chaque morceau de matière qui n'en touche
// aucun, tant que l'écart reste sous gap. Il rend le nombre de ponts posés.
//
// Un modèle du jeu n'a aucune raison d'être d'un seul tenant : la corde d'un
// arc, une lame rapportée, une boucle de ceinture sont des surfaces séparées
// que rien n'oblige à se toucher, puisqu'à l'écran il suffit qu'elles se
// recouvrent. Ce qui passe inaperçu de loin donne une pièce en l'air dans le
// trancheur — observé sur un arc, dont une partie flottait à deux millimètres
// et demi du reste.
//
// Le comblement des creux ne suffit pas pour cela. Il agit partout, et sa
// plage utile est étroite : l'élargir assez pour rejoindre deux millimètres et
// demi souderait ailleurs des pièces qui doivent rester distinctes, une
// épaulière à un casque. Le pont ne touche au contraire que ce qui est déjà
// cassé, puisqu'il ne s'adresse qu'à un morceau qui ne tient à rien.
//
// Le seuil borne ce qu'on accepte de relier. Au-delà, le morceau reste séparé
// et l'appelant le signale : une épaulière réellement flottante à vingt
// millimètres n'a pas à recevoir une barre de vingt millimètres, qui serait
// plus visible que le défaut.
//
// Comme separate, la passe n'ajoute que de la matière. C'est ce qui la rend
// sûre vis-à-vis de la fermeture : elle ne peut ni ouvrir une paroi ni défaire
// une séparation déjà décidée.
func (g *grid) bridge(gap float64) int {
	reach := int(math.Ceil(gap / g.voxel))
	if reach < 1 {
		return 0
	}
	cells := g.n[0] * g.n[1] * g.n[2]
	parts := g.pieces(cells)
	if len(parts) < 2 {
		return 0
	}
	main, ground := 0, parts[0].floor
	for i := range parts {
		if parts[i].size > parts[main].size {
			main = i
		}
		ground = min(ground, parts[i].floor)
	}
	built := 0
	for i := range parts {
		// Un morceau qui descend jusqu'au sol s'imprime tel quel : il pose
		// sur le plateau, et le relier n'ajouterait que de la matière. Ce
		// critère n'est pas une commodité, c'est ce qui distingue l'éclat
		// de la pièce qu'on a voulue séparée — le familier d'un chasseur
		// est posé à côté de son maître, à quelques millimètres, et rien
		// d'autre ne dirait qu'il n'est pas un morceau tombé de l'arme.
		//
		// Une rangée de tolérance, parce que deux pièces posées sur le même
		// sol ne tombent pas dans la même cellule à la quantification près.
		if i == main || parts[i].floor <= ground+1 {
			continue
		}
		if g.link(parts[i].seed, cells, reach) {
			built++
		}
	}
	return built
}

// pieces dénombre les morceaux de matière. Le volume sert à désigner celui qui
// reste en place — le plus gros est le personnage —, la rangée la plus basse à
// savoir qui pose au sol.
func (g *grid) pieces(cells int) []piece {
	seen := newMask(cells)
	var out []piece
	for i := range cells {
		if g.empty.get(i) || seen.get(i) {
			continue
		}
		size, floor := g.spread(seen, i)
		out = append(out, piece{seed: i, size: size, floor: floor})
	}
	return out
}

// spread marque dans seen le morceau qui contient seed, et rend son volume
// avec la rangée la plus basse qu'il occupe.
//
// La vague avance par couches plutôt que par une pile : une figurine dépasse
// les cent millions de cellules, et empiler un volume entier coûterait
// plusieurs centaines de mégaoctets là où une couche en coûte quelques-uns.
// C'est la même raison qui interdit une étiquette de morceau par cellule, d'où
// le masque repassé d'un appel à l'autre.
func (g *grid) spread(seen mask, seed int) (size, floor int) {
	seen.set(seed)
	_, _, floor = g.at(seed)
	size = 1
	wave := []int32{cell(seed)}
	for len(wave) > 0 {
		wave = g.advance(wave, func(j int) bool {
			if g.empty.get(j) || seen.get(j) {
				return false
			}
			seen.set(j)
			if _, _, z := g.at(j); z < floor {
				floor = z
			}
			size++
			return true
		})
	}
	return size, floor
}

// link pose un pont entre le morceau qui contient seed et le plus proche des
// autres, s'il en trouve un à moins de reach cellules. Il rend vrai quand le
// pont est posé.
func (g *grid) link(seed, cells, reach int) bool {
	part := newMask(cells)
	g.spread(part, seed)
	// Seules les cellules au contact du vide peuvent porter un pont : le
	// cœur d'un morceau est plus loin de tout que sa peau, et l'y chercher
	// coûterait son volume pour un résultat que la peau donne déjà.
	edge := g.rim(part.get, func(j int) bool { return g.empty.get(j) })

	best, from, to := reach*reach+1, -1, -1
	for _, i := range edge {
		x, y, z := g.at(int(i))
		// Le rayon suit la meilleure distance trouvée : chaque pont
		// rapproché rétrécit le cube fouillé pour toutes les cellules
		// suivantes, et la recherche s'effondre après les premières.
		r := int(math.Sqrt(float64(best - 1)))
		for dz := -r; dz <= r; dz++ {
			nz := z + dz
			if nz < 0 || nz >= g.n[2] {
				continue
			}
			for dy := -r; dy <= r; dy++ {
				ny := y + dy
				if ny < 0 || ny >= g.n[1] {
					continue
				}
				for dx := -r; dx <= r; dx++ {
					nx := x + dx
					if nx < 0 || nx >= g.n[0] {
						continue
					}
					d := dx*dx + dy*dy + dz*dz
					if d >= best {
						continue
					}
					j := g.index(nx, ny, nz)
					if g.empty.get(j) || part.get(j) {
						continue
					}
					best, from, to = d, int(i), j
				}
			}
		}
	}
	if from < 0 {
		return false
	}
	g.weld(from, to)
	return true
}

// weld remplit de matière la capsule qui joint les centres de deux cellules.
//
// Son rayon est la demi-épaisseur, donc le pont sort exactement à l'épaisseur
// minimale des parois : c'est le moins de matière qui s'imprime, et le moins
// qui se voie.
func (g *grid) weld(from, to int) {
	ax, ay, az := g.at(from)
	bx, by, bz := g.at(to)
	a := [3]float64{float64(ax), float64(ay), float64(az)}
	b := [3]float64{float64(bx), float64(by), float64(bz)}
	rad := g.half / g.voxel

	var lo, hi [3]int
	for k := range 3 {
		lo[k] = max(0, int(math.Floor(math.Min(a[k], b[k])-rad)))
		hi[k] = min(g.n[k]-1, int(math.Ceil(math.Max(a[k], b[k])+rad)))
	}
	var d [3]float64
	length := 0.0
	for k := range 3 {
		d[k] = b[k] - a[k]
		length += d[k] * d[k]
	}
	for z := lo[2]; z <= hi[2]; z++ {
		for y := lo[1]; y <= hi[1]; y++ {
			for x := lo[0]; x <= hi[0]; x++ {
				p := [3]float64{float64(x), float64(y), float64(z)}
				t := 0.0
				if length > 0 {
					for k := range 3 {
						t += (p[k] - a[k]) * d[k]
					}
					t = math.Min(1, math.Max(0, t/length))
				}
				gap := 0.0
				for k := range 3 {
					e := p[k] - (a[k] + t*d[k])
					gap += e * e
				}
				if gap <= rad*rad {
					g.empty.clear(g.index(x, y, z))
				}
			}
		}
	}
}

// at rend les trois coordonnées d'une cellule depuis son indice.
func (g *grid) at(i int) (x, y, z int) {
	return i % g.n[0], i / g.n[0] % g.n[1], i / g.n[0] / g.n[1]
}
