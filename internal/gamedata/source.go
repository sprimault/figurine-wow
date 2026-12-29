// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

// Package gamedata fournit les tables et les fichiers du jeu.
package gamedata

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/sprimault/figurine-wow/internal/casc"
)

// DefaultURL est le service qui publie les tables et les fichiers du jeu.
const DefaultURL = "https://wago.tools"

// errAbsent distingue une table inexistante d'une panne du service.
var errAbsent = errors.New("absent de wago.tools")

// Source lit les fichiers dans l'installation locale quand elle existe, et sur
// wago.tools sinon. Les tables viennent toujours de wago.tools, pour la version
// exacte des fichiers.
type Source struct {
	HTTP    *http.Client
	URL     string
	Version string
	Cache   string
	Local   *casc.Storage
	Log     func(format string, args ...any)
}

// Open choisit la source des fichiers et la version des tables. Un install vide
// renonce à l'installation locale.
func Open(ctx context.Context, product, install, cache, baseURL string, log func(string, ...any)) (*Source, error) {
	s := &Source{HTTP: &http.Client{Timeout: 5 * time.Minute}, URL: baseURL, Log: log}
	if install != "" {
		local, err := casc.Open(install, product)
		if err != nil {
			return nil, fmt.Errorf("installation %s : %w", install, err)
		}
		s.Local, s.Version = local, local.Version
	} else {
		raw, err := s.fetch(ctx, "/api/builds/"+product+"/latest")
		if err != nil {
			return nil, fmt.Errorf("version courante de %s : %w", product, err)
		}
		var b struct {
			Version string `json:"version"`
		}
		if err := json.Unmarshal(raw, &b); err != nil || b.Version == "" {
			return nil, fmt.Errorf("version courante de %s illisible", product)
		}
		s.Version = b.Version
	}
	s.Cache = filepath.Join(cache, filepath.Base(s.Version))
	return s, os.MkdirAll(s.Cache, 0o750)
}

// File rend un fichier du jeu, depuis l'installation si elle le contient.
func (s *Source) File(ctx context.Context, id int) ([]byte, error) {
	if s.Local != nil {
		data, err := s.Local.File(id)
		if err == nil {
			return data, nil
		}
		s.Log("fichier %d illisible dans l'installation (%v), repli sur wago.tools", id, err)
	}
	n := strconv.Itoa(id)
	return s.cached(ctx, n+".bin", "/api/casc/"+n+"?version="+s.Version+"&build="+s.Version)
}

// cached rend un fichier du cache, ou le télécharge.
func (s *Source) cached(ctx context.Context, name, path string) ([]byte, error) {
	file := filepath.Join(s.Cache, name)
	// #nosec G304 -- nom de table ou numéro de fichier, dans le dossier de cache.
	if data, err := os.ReadFile(file); err == nil {
		return data, nil
	}
	data, err := s.fetch(ctx, path)
	if err != nil {
		return nil, err
	}
	// Écriture en deux temps : une interruption ne laisse pas de fichier
	// tronqué dans le cache.
	if err := os.WriteFile(file+".part", data, 0o600); err != nil {
		return nil, err
	}
	return data, os.Rename(file+".part", file)
}

// fetch insiste quand le service est saturé, avec une attente croissante.
func (s *Source) fetch(ctx context.Context, path string) ([]byte, error) {
	for attempt := 1; ; attempt++ {
		data, retry, err := s.fetchOnce(ctx, path)
		if err == nil || !retry || attempt == 4 {
			return data, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Duration(attempt) * 2 * time.Second):
		}
	}
}

// fetchOnce fait une tentative et dit si une autre a un sens.
func (s *Source) fetchOnce(ctx context.Context, path string) (data []byte, retry bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.URL+path, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", "figurine-wow/1.0")
	resp, err := s.HTTP.Do(req)
	if err != nil {
		return nil, ctx.Err() == nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, false, fmt.Errorf("%w : %s", errAbsent, path)
	case resp.StatusCode != http.StatusOK:
		busy := resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500
		return nil, busy, fmt.Errorf("wago.tools : HTTP %d sur %s", resp.StatusCode, path)
	}
	data, err = io.ReadAll(resp.Body)
	return data, err != nil, err
}
