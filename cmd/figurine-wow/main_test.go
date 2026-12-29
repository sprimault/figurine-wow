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

// TestRecordSilhouette garde le cumul du drapeau et de la fiche, et surtout
// qu'une fiche qui éteint une pièce ne se rallume pas faute de drapeau : c'est
// ce qui permet de ne répondre qu'une fois.
func TestRecordSilhouette(t *testing.T) {
	for _, c := range []struct {
		name                   string
		sheet, flags           config
		helmet, cloak, weapons bool
	}{
		{"rien", config{}, config{}, false, false, false},
		{"drapeau seul", config{}, config{noHelmet: true}, true, false, false},
		{"fiche seule", config{noHelmet: true}, config{}, true, false, false},
		{"les deux", config{noCloak: true}, config{noCloak: true}, false, true, false},
		{"cumul de deux sources", config{noHelmet: true}, config{noWeapons: true}, true, false, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			ch := &blizzard.Character{
				NoHelmet:  c.sheet.noHelmet,
				NoCloak:   c.sheet.noCloak,
				NoWeapons: c.sheet.noWeapons,
			}
			recordSilhouette(ch, c.flags)
			if ch.NoHelmet != c.helmet || ch.NoCloak != c.cloak || ch.NoWeapons != c.weapons {
				t.Errorf("casque=%v cape=%v armes=%v, attendu %v/%v/%v",
					ch.NoHelmet, ch.NoCloak, ch.NoWeapons, c.helmet, c.cloak, c.weapons)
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
