// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"

	"github.com/sprimault/figurine-wow/internal/render"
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
// solide qu'on imprime, sur quatre lignes d'angles. Ce que l'impression coûte
// en détail se lit alors ligne par ligne.
func writePreview(path string, model, solid render.Mesh) error {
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
