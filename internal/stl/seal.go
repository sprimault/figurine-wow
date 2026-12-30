// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

package stl

import "math"

// seal comble les creux dont l'ouverture est plus étroite que le rayon donné,
// et rend le nombre de cellules passées du vide à la matière.
//
// Les modèles du jeu sont des coques dont l'intérieur ne s'affiche jamais, et
// beaucoup s'ouvrent quelque part : une patte par l'arrière, un torse par le
// cou. L'inondation entre par là et laisse la pièce creuse, alors que la
// voisine, fermée, sort pleine. Le trancheur garnit alors ces cavités de
// supports qu'on ne peut plus atteindre une fois la pièce imprimée.
//
// La méthode est la fermeture morphologique, appliquée au vide plutôt qu'à la
// matière : une cellule ne reste vide que si une boule du rayon donné la
// couvre sans mordre sur la matière, et si cette boule peut rouler depuis le
// bord de la grille. Un creux dont l'entrée est plus étroite que le rayon
// n'admet aucune boule venue du dehors, et se remplit.
//
// Ce qui en sort contient toujours la matière d'avant, jamais moins : la
// fermeture du maillage reste acquise, exactement comme pour separate.
//
// La contrepartie est que les angles rentrants reçoivent un congé du rayon :
// une boule qui roule le long d'une paroi n'atteint pas le fond d'un creux
// anguleux. C'est inhérent à la méthode, et c'est ce qui borne le rayon par le
// bas autant que les espaces à garder le bornent par le haut.
func (g *grid) seal(radius float64) int {
	r := int(math.Round(radius / g.voxel))
	if r < 1 {
		return 0
	}
	cells := g.n[0] * g.n[1] * g.n[2]

	// Les centres possibles : le vide à plus de r cellules de la matière.
	// On les obtient en retirant r couches depuis le contact.
	core := newMask(cells)
	copy(core, g.empty)
	wave := g.rim(func(i int) bool { return g.empty.get(i) }, func(j int) bool { return !g.empty.get(j) })
	for _, i := range wave {
		core.clear(int(i))
	}
	for step := 1; step < r && len(wave) > 0; step++ {
		wave = g.advance(wave, func(j int) bool {
			if !core.get(j) {
				return false
			}
			core.clear(j)
			return true
		})
	}

	// Les centres que le dehors atteint. Une boule enfermée dans une bulle
	// n'ouvre rien : l'intérieur reste plein, c'est la règle.
	reach := newMask(cells)
	wave = wave[:0]
	g.eachBorder(func(i int) {
		if core.get(i) && !reach.get(i) {
			reach.set(i)
			wave = append(wave, cell(i))
		}
	})
	for len(wave) > 0 {
		wave = g.advance(wave, func(j int) bool {
			if !core.get(j) || reach.get(j) {
				return false
			}
			reach.set(j)
			return true
		})
	}

	// Ce que ces boules balaient : r couches rendues au vide, sans jamais
	// entamer ce qui était déjà de la matière. La vague ne part que du bord
	// de reach — la verser tout entière coûterait plusieurs gigaoctets sur
	// une grande figurine, et l'intérieur d'une région ne propage rien.
	wave = g.rim(reach.get, func(j int) bool { return g.empty.get(j) && !reach.get(j) })
	for step := 0; step < r && len(wave) > 0; step++ {
		wave = g.advance(wave, func(j int) bool {
			if !g.empty.get(j) || reach.get(j) {
				return false
			}
			reach.set(j)
			return true
		})
	}

	filled := 0
	for i := range cells {
		if g.empty.get(i) && !reach.get(i) {
			g.empty.clear(i)
			filled++
		}
	}
	return filled
}

// cell rend l'indice d'une cellule sur quatre octets. Une vague en porte des
// millions, d'où la moitié de place ; maxCells les borne bien en deçà de deux
// milliards. Tous les indices d'une vague passent par ici, faute de quoi la
// même justification se réécrirait à chaque conversion.
func cell(i int) int32 {
	// #nosec G115 -- maxCells borne la grille à neuf cents millions de cellules.
	return int32(i)
}

// rim rend les cellules que keep retient et qui ont une voisine, par une face,
// que touches retient. C'est la frontière d'une région, d'où part toute vague.
func (g *grid) rim(keep func(int) bool, touches func(int) bool) []int32 {
	var out []int32
	for z := range g.n[2] {
		for y := range g.n[1] {
			for x := range g.n[0] {
				i := g.index(x, y, z)
				if !keep(i) {
					continue
				}
				found := false
				g.neighbours(x, y, z, func(j int) {
					found = found || touches(j)
				})
				if found {
					out = append(out, cell(i))
				}
			}
		}
	}
	return out
}

// eachBorder appelle visit sur chaque cellule de la face extérieure de la
// grille, d'où toute boule venue du dehors doit partir.
func (g *grid) eachBorder(visit func(int)) {
	for z := range g.n[2] {
		for y := range g.n[1] {
			last := z == 0 || y == 0 || z == g.n[2]-1 || y == g.n[1]-1
			for x := range g.n[0] {
				if last || x == 0 || x == g.n[0]-1 {
					visit(g.index(x, y, z))
				}
			}
		}
	}
}

// neighbours appelle visit sur les six cellules qui partagent une face avec
// celle-ci, en s'arrêtant aux bords de la grille.
func (g *grid) neighbours(x, y, z int, visit func(int)) {
	i := g.index(x, y, z)
	for axis, c := range [3]int{x, y, z} {
		for _, d := range [2]int{-1, 1} {
			if n := c + d; n >= 0 && n < g.n[axis] {
				visit(i + d*g.stride(axis))
			}
		}
	}
}

// stride rend l'écart d'indice entre deux cellules voisines sur un axe.
func (g *grid) stride(axis int) int {
	switch axis {
	case 0:
		return 1
	case 1:
		return g.n[0]
	default:
		return g.n[0] * g.n[1]
	}
}

// advance étend une vague d'une cellule dans les six directions et rend la
// suivante : les voisines que take accepte. À charge pour take de marquer ce
// qu'il prend, faute de quoi la vague reviendrait sur ses pas.
func (g *grid) advance(wave []int32, take func(int) bool) []int32 {
	var next []int32
	for _, i := range wave {
		x := int(i) % g.n[0]
		y := int(i) / g.n[0] % g.n[1]
		z := int(i) / g.n[0] / g.n[1]
		g.neighbours(x, y, z, func(j int) {
			if take(j) {
				next = append(next, cell(j))
			}
		})
	}
	return next
}
