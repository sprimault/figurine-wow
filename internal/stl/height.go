// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

package stl

import "math"

// Height est le relief d'une surface, lu aux coordonnées de texture.
//
// Les valeurs vont de 0 à 1, où 1 laisse la surface où elle est et 0 la creuse
// de toute l'amplitude demandée. Le relief ne fait donc qu'enlever de la
// matière : une gravure ne crée pas de surplomb, là où une bosse en créerait,
// et l'impression n'a pas de support à poser pour un détail de surface.
//
// Le paquet ne sait rien des images. Ce qui remplit Z — une luminance, une
// carte de hauteur publiée, autre chose — regarde celui qui la construit.
type Height struct {
	W, H int
	Z    []float32
}

// at lit le relief en (u, v), coordonnées de texture bouclées sur la carte.
//
// Le bouclage plutôt que le bord le plus proche : les modèles du jeu posent
// couramment des coordonnées hors de [0, 1[ pour répéter un motif, et un
// rabattement sur le bord étirerait sa dernière colonne sur toute la pièce.
func (h *Height) at(u, v float64) float64 {
	if h == nil || h.W <= 0 || h.H <= 0 {
		return 1
	}
	// math.Floor, et non la troncature de la conversion : celle-ci ramène
	// vers zéro, si bien que tout un intervalle à cheval sur l'origine
	// retombe sur le premier pixel au lieu de boucler sur le dernier.
	x := int(math.Floor(u*float64(h.W))) % h.W
	if x < 0 {
		x += h.W
	}
	y := int(math.Floor(v*float64(h.H))) % h.H
	if y < 0 {
		y += h.H
	}
	return float64(h.Z[y*h.W+x])
}
