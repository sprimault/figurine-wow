// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
)

// envFile est cherché dans le dossier courant.
const envFile = ".env"

// loadEnv complète l'environnement avec un fichier de lignes NOM=valeur. Une
// variable déjà définie garde sa valeur, et un fichier absent n'est pas une
// erreur.
func loadEnv(path string) error {
	raw, err := os.ReadFile(path) // #nosec G304 -- nom fixe, hors tests.
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	// Le Bloc-notes et PowerShell 5 peuvent placer une marque d'ordre en tête.
	text := strings.TrimPrefix(string(raw), "\ufeff")
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, value, ok := strings.Cut(line, "=")
		name, value = strings.TrimSpace(name), strings.TrimSpace(value)
		if !ok || name == "" {
			// La ligne n'est pas citée : elle peut contenir le secret.
			return fmt.Errorf("%s, ligne %d : NOM=valeur attendu", path, i+1)
		}
		if n := len(value); n >= 2 && (value[0] == '"' || value[0] == '\'') && value[n-1] == value[0] {
			value = value[1 : n-1]
		}
		if os.Getenv(name) != "" {
			continue
		}
		if err := os.Setenv(name, value); err != nil {
			return fmt.Errorf("%s, ligne %d : %w", path, i+1, err)
		}
	}
	return nil
}
