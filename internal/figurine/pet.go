// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

package figurine

import (
	"context"
	"errors"
	"fmt"
	"math"

	"github.com/sprimault/figurine-wow/internal/gamedata"
	"github.com/sprimault/figurine-wow/internal/m2"
)

// petGap sépare le familier du personnage, en unités du jeu. Tout est mis à
// l'échelle ensuite, donc l'écart suit la hauteur demandée : environ 3 mm pour
// un personnage de 150 mm.
const petGap = 0.05

// pet est le familier résolu : le fichier de son modèle, et l'échelle à
// laquelle le jeu l'affiche.
type pet struct {
	file  int
	scale float64
	// skins sont les trois variations de texture de l'affichage. Un modèle de
	// créature ne porte pas ses images : il nomme trois natures, et c'est
	// l'affichage qui dit quels fichiers y poser.
	skins [3]int
}

// supply rend l'image d'une nature de créature, ou zéro.
//
// Les trois natures se suivent, et leur rang dans la table suit le même ordre.
// Une créature n'en emploie souvent qu'une.
func (p *pet) supply(kind int) int {
	if i := kind - m2.TextureMonster; i >= 0 && i < len(p.skins) {
		return p.skins[i]
	}
	return 0
}

// resolvePet trouve le modèle du familier et son échelle.
//
// L'échelle est celle du modèle et celle des bêtes apprivoisées, et **pas celle
// de l'affichage** : `TamedPetBaseScale` remplace `CreatureModelScale` au lieu
// de s'y ajouter. Là où un concepteur a saisi une valeur explicite, elle donne
// seule une bête plausible — le modèle 7050 fait 7,9 unités brutes, son
// affichage le porte à 18 et sa colonne de familier le ramène à 2. Multiplier
// les deux rendrait des familiers cinq à sept fois plus hauts que le joueur,
// et le jeu normalise au contraire la taille d'un familier : apprivoiser un
// rare surdimensionné n'en donne pas un.
//
// **Un facteur nul vaut un** : la colonne est à zéro sur une centaine de
// modèles, toujours des créatures qu'on n'apprivoise pas, et un familier de
// taille nulle n'existe pas. C'est déduit, comme le reste.
func resolvePet(ctx context.Context, src *gamedata.Source, display int) (*pet, error) {
	model := 0
	p := &pet{}
	columns := []string{
		"ID", "ModelID",
		"TextureVariationFileDataID_0", "TextureVariationFileDataID_1", "TextureVariationFileDataID_2",
	}
	err := src.Table(ctx, "CreatureDisplayInfo", columns, func(r gamedata.Row) {
		if r[0] == display {
			model = r[1]
			copy(p.skins[:], r[2:5])
		}
	})
	if err != nil {
		return nil, err
	}
	if model == 0 {
		return nil, fmt.Errorf("affichage %d absent de CreatureDisplayInfo", display)
	}

	err = src.Decimals(ctx, "CreatureModelData", []string{"ID", "FileDataID", "ModelScale", "TamedPetBaseScale"}, func(r gamedata.Decimal) {
		if int(r[0]) == model {
			p.file = int(r[1])
			p.scale = unlessZero(r[2]) * unlessZero(r[3])
		}
	})
	if err != nil {
		return nil, err
	}
	if p.file == 0 {
		return nil, fmt.Errorf("modèle de créature %d sans fichier", model)
	}
	return p, nil
}

// unlessZero rend 1 pour un facteur d'échelle laissé à zéro.
func unlessZero(f float64) float64 {
	if f == 0 {
		return 1
	}
	return f
}

// addPet pose le familier debout à côté du personnage, dans le même repère.
//
// Rien n'est mis à l'échelle ici que le modèle lui-même : l'agrandissement
// final du STL s'applique aux deux, et c'est lui qui leur donne le rapport de
// taille qu'ils ont en jeu.
//
// Le familier va du côté des y croissants, c'est-à-dire à gauche du personnage,
// qui regarde comme lui vers les x croissants.
//
// Côté et sol se prennent tous deux sur la figurine entière : le premier pour
// que le familier ne traverse ni épaulière ni arme, le second parce que ce qui
// touchera le plateau est la pièce la plus basse, botte comprise. Prendre le
// corps nu pour référence laissait le familier en l'air de l'épaisseur des
// semelles.
func (a *assembler) addPet(p *pet) error {
	m, err := m2.Load(p.file, a.load)
	if err != nil {
		return err
	}
	pose, err := m.Skeleton.Pose(false, false)
	switch {
	case errors.Is(err, m2.ErrIncompletePose):
		a.log("familier : %v", err)
	case err != nil:
		return err
	}
	// La mise à l'échelle est uniforme et le reste des translations : ni
	// l'une ni les autres ne tournent une direction, donc les normales
	// traversent sans retouche.
	points, normals, err := m.Skin(pose)
	if err != nil {
		return err
	}
	for i := range points {
		points[i] = points[i].Scale(p.scale)
	}

	beside := a.figure.sideMax() + petGap - minOf(points, 1)
	for i := range points {
		points[i][1] += beside
	}
	first, before := len(a.figure.Surfaces), a.figure.Count()
	// Les sections d'une créature sont dans le groupe 0, montré en toutes
	// circonstances ; le filtre reste celui du corps, pour la créature qui
	// réclamerait un groupe comme une pièce d'armure le fait.
	a.figure.add(m, points, normals, defaultGeoset, p.supply)
	if a.figure.Count() == before {
		return fmt.Errorf("aucune section du modèle %d ne se montre", p.file)
	}
	// Le sol ne se règle qu'ici, et non sur les points d'avant l'ajout :
	// l'altitude où une patte touchera dépend du bombement de ses carreaux,
	// donc de facettes entières, que seules les sections posées portent.
	// Aligner les sommets laissait le personnage en l'air d'un millimètre,
	// la courbure creusant davantage sous une patte que sous une semelle.
	ground := floorOf(a.figure.Surfaces[:first]) - floorOf(a.figure.Surfaces[first:])
	for _, s := range a.figure.Surfaces[first:] {
		for i := range s.Triangles {
			for k := range 3 {
				s.Triangles[i].Points[k][2] += ground
			}
		}
	}
	return nil
}

// minOf rend la plus petite coordonnée d'un axe.
func minOf(points []m2.Vec3, axis int) float64 {
	low := math.Inf(1)
	for _, v := range points {
		low = math.Min(low, v[axis])
	}
	return low
}

// sideMax rend la coordonnée latérale la plus haute de la figurine, armes et
// épaulières comprises : c'est elle, et non la seule largeur du corps, qui dit
// où le familier peut se poser sans rien toucher.
func (f *Figure) sideMax() float64 {
	high := math.Inf(-1)
	for _, s := range f.Surfaces {
		for _, t := range s.Triangles {
			for _, v := range t.Points {
				high = math.Max(high, v[1])
			}
		}
	}
	return high
}
