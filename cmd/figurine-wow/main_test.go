// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"path/filepath"
	"testing"

	"github.com/sprimault/figurine-wow/internal/blizzard"
)

// TestOutputPath garde le dossier par défaut et la primauté de -sortie.
func TestOutputPath(t *testing.T) {
	ch := &blizzard.Character{Name: "Prénom", Realm: "Royaume"}
	for _, c := range []struct {
		name string
		out  string
		want string
	}{
		{"défaut", "", filepath.Join("characters", "prenom-royaume.stl")},
		{"sortie donnée", filepath.Join("ailleurs", "x.stl"), filepath.Join("ailleurs", "x.stl")},
		{"sortie à la racine", "x.stl", "x.stl"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := outputPath(c.out, ch); got != c.want {
				t.Errorf("outputPath(%q) = %q, attendu %q", c.out, got, c.want)
			}
		})
	}
}

// TestFileNameFoldsAccents garde le dépliage des accents : un nom de fichier
// voyage d'une machine à l'autre, pas le jeu de caractères qui le porte.
func TestFileNameFoldsAccents(t *testing.T) {
	ch := &blizzard.Character{Name: "Prénom", Realm: "Confrérie"}
	if got, want := fileName(ch), "prenom-confrerie"; got != want {
		t.Errorf("fileName = %q, attendu %q", got, want)
	}
}
