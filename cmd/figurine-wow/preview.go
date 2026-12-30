// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"

	"github.com/sprimault/figurine-wow/internal/render"
	"github.com/sprimault/figurine-wow/internal/stl"
)

// previewSize est le côté d'une vue en pixels. La planche en pose deux par
// ligne sur quatre lignes.
const previewSize = 600

// modelFront est le lacet sous lequel le personnage fait face à l'œil. Les
// modèles du jeu regardent vers +X, et la caméra à lacet nul suit +Y : sans ce
// quart de tour, la planche s'ouvre sur un profil.
//
// La constante est ici parce que c'est ici que les deux conventions se
// rencontrent : internal/render ignore d'où vient le maillage, et
// internal/figurine ignore qu'on le regarde.
const modelFront = 90

// previewPath pose le PNG à côté du maillage, sous le même nom. Comme la fiche
// `.json`, il se déduit du chemin de sortie au lieu de se demander : un second
// chemin à donner pour un fichier qui accompagne le premier n'apporte rien.
func previewPath(out string) string {
	return strings.TrimSuffix(out, filepath.Ext(out)) + ".png"
}

// writePreview écrit la planche : à gauche le modèle assemblé, à droite le
// solide qu'on imprime, sur quatre lignes d'angles.
//
// Les deux se lisent ligne par ligne — ce que l'impression coûte en détail se
// voit alors d'un coup d'œil. Le modèle reçoit le déplacement que Drop a
// appliqué au solide, sans quoi les deux colonnes ne montreraient pas le même
// objet au même endroit.
func writePreview(path string, soup [][3]stl.Point, shift [3]float32, mesh *stl.Mesh) error {
	model := fromSoup(soup, shift)
	solid := render.Mesh{Points: mesh.Points, Triangles: mesh.Triangles}
	plate := render.Compare(model, solid, render.View{Yaw: modelFront}, previewSize)
	// #nosec G304 -- le chemin suit celui du maillage, que l'option -sortie fixe.
	f, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if err := png.Encode(f, plate); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// fromSoup convertit la soupe de triangles assemblée en maillage à sommets
// numérotés, déplacée comme le solide l'a été.
//
// Les sommets ne sont pas regroupés : les pièces du jeu se comptent en
// milliers de triangles là où le solide s'en compte en millions, et partager
// les sommets d'un maillage qui ne sera que dessiné coûterait plus que le
// parcours qu'il économise.
func fromSoup(soup [][3]stl.Point, shift [3]float32) render.Mesh {
	m := render.Mesh{
		Points:    make([][3]float32, 0, 3*len(soup)),
		Triangles: make([][3]int32, 0, len(soup)),
	}
	for _, t := range soup {
		var tri [3]int32
		for k, p := range t {
			// #nosec G115 -- un assemblage tient très au large sous 2^31 sommets.
			tri[k] = int32(len(m.Points))
			m.Points = append(m.Points, [3]float32{
				float32(p[0]) + shift[0],
				float32(p[1]) + shift[1],
				float32(p[2]) + shift[2],
			})
		}
		m.Triangles = append(m.Triangles, tri)
	}
	return m
}
