// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

package figurine

import (
	"slices"

	"github.com/sprimault/figurine-wow/internal/blizzard"
)

// Groupes de geosets : l'identifiant d'une section vaut groupe × 100 + valeur.
const (
	groupGloves    = 4
	groupBoots     = 5
	groupSleeves   = 8
	groupKnees     = 9
	groupChest     = 10
	groupPants     = 11
	groupTabard    = 12
	groupTrousers  = 13
	groupCloak     = 15
	groupEyeGlow   = 17
	groupBelt      = 18
	groupFeet      = 20
	groupSkull     = 21
	groupTorso     = 22
	groupHands     = 23
	groupShoulders = 26
	groupHelm      = 27
	groupUpperArm  = 28
	groupFace      = 32
	groupPiercings = 35
)

// slotGroups donne, pour chaque emplacement, le groupe piloté par chacune des
// colonnes GeosetGroup d'ItemDisplayInfo.
var slotGroups = map[int][]int{
	blizzard.SlotHead:     {groupHelm, groupSkull},
	blizzard.SlotShoulder: {groupShoulders},
	blizzard.SlotShirt:    {groupSleeves, groupChest},
	blizzard.SlotChest:    {groupSleeves, groupChest, groupTrousers, groupTorso, groupUpperArm},
	blizzard.SlotWaist:    {groupBelt},
	blizzard.SlotLegs:     {groupPants, groupKnees, groupTrousers},
	blizzard.SlotFeet:     {groupBoots, groupFeet},
	blizzard.SlotHands:    {groupGloves, groupHands},
	blizzard.SlotBack:     {groupCloak},
	blizzard.SlotTabard:   {groupTabard},
}

// Ordre dans lequel les pièces se recouvrent, la plus visible d'abord.
var slotPriority = []int{
	blizzard.SlotHead, blizzard.SlotShoulder, blizzard.SlotBack, blizzard.SlotTabard,
	blizzard.SlotHands, blizzard.SlotChest, blizzard.SlotWaist, blizzard.SlotLegs,
	blizzard.SlotFeet, blizzard.SlotShirt,
}

// defaultGeoset dit si une section se montre sur un corps nu et sans réglage.
func defaultGeoset(id int) bool {
	switch id / 100 {
	case 0:
		return id == 0
	case groupEyeGlow, groupPiercings:
		return false
	case groupFace:
		return true
	}
	return id%100 == 1
}

// equipped calcule la valeur imposée par l'équipement à chaque groupe.
func (l *lookup) equipped() map[int]int {
	worn := map[int]int{}
	claimed := map[int]bool{}
	for _, slot := range slotPriority {
		for _, it := range l.items {
			if it.slot != slot || it.left {
				continue
			}
			for column, group := range slotGroups[slot] {
				value := it.display.groups[column]
				// Une pièce qui ne modifie pas un groupe le laisse à celle
				// qu'elle recouvre.
				if claimed[group] {
					continue
				}
				claimed[group] = value != 0
				switch {
				case group == groupFeet && value == 0:
					worn[group] = 2
				case group == groupFeet:
					worn[group] = value
				default:
					worn[group] = value + 1
				}
			}
			// Des gants à manchette remplacent l'extrémité des manches.
			if slot == blizzard.SlotHands && it.display.groups[0] != 0 {
				claimed[groupSleeves] = true
				worn[groupSleeves] = 1
			}
		}
	}
	return worn
}

// visible indique les sections du corps à conserver : réglages d'usine, puis
// personnalisation, puis équipement, puis masquage par le casque.
func (l *lookup) visible() func(int) bool {
	worn := l.equipped()
	replaced := map[int]bool{}
	for _, s := range l.skinned {
		replaced[s.group] = true
	}
	return func(id int) bool {
		if id == 0 {
			return true
		}
		group, value := id/100, id%100
		if slices.Contains(l.hidden, group) || replaced[group] {
			return false
		}
		if v, ok := worn[group]; ok {
			return v == value
		}
		if chosen, ok := l.geosets[group]; ok {
			return chosen[value]
		}
		return defaultGeoset(id)
	}
}

// wornGeosets choisit les sections d'une pièce qui suit le squelette.
func wornGeosets(it wornItem) func(int) bool {
	groups := slotGroups[it.slot]
	return func(id int) bool {
		for column, group := range groups {
			if id/100 == group {
				return id%100 == it.display.attach[column]+1
			}
		}
		return false
	}
}
