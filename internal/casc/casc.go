// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

// Package casc lit les fichiers d'une installation locale de World of Warcraft.
package casc

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ErrMissing signale un fichier que le lanceur n'a pas téléchargé, ou que le
// produit ne connaît pas.
var ErrMissing = errors.New("fichier absent de l'installation")

// Drapeaux de contenu du fichier racine et tailles fixes des enregistrements.
const (
	flagLowViolence = 0x80
	flagNoNameHash  = 0x10000000
	indexEntrySize  = 18
	dataHeaderSize  = 30
)

// Storage donne accès aux fichiers d'un produit installé. Seules quelques
// dizaines de fichiers sont lues par exécution : les tables restent donc sous
// leur forme brute et sont parcourues à la demande.
type Storage struct {
	Version string

	dir      string
	indexes  [][]byte
	encoding encodingTable
	root     []byte
}

// Open charge les tables d'un produit installé. Il échoue tout de suite si
// l'installation est incomplète, avant toute lecture de modèle.
func Open(install, product string) (*Storage, error) {
	build, err := findBuild(filepath.Join(install, ".build.info"), product)
	if err != nil {
		return nil, err
	}
	s := &Storage{Version: build["Version"], dir: filepath.Join(install, "Data")}
	config, err := s.config(build["Build Key"])
	if err != nil {
		return nil, err
	}
	if err := s.loadIndexes(); err != nil {
		return nil, err
	}
	encKeys := strings.Fields(config["encoding"])
	if len(encKeys) < 2 {
		return nil, errors.New("configuration de version sans table d'encodage")
	}
	ekey, err := hex.DecodeString(encKeys[1])
	if err != nil {
		return nil, err
	}
	raw, err := s.readEKey(ekey)
	if err != nil {
		return nil, fmt.Errorf("table d'encodage : %w", err)
	}
	if s.encoding, err = parseEncoding(raw); err != nil {
		return nil, err
	}
	rootKeys := strings.Fields(config["root"])
	if len(rootKeys) == 0 {
		return nil, errors.New("configuration de version sans fichier racine")
	}
	ckey, err := hex.DecodeString(rootKeys[0])
	if err != nil {
		return nil, err
	}
	if s.root, err = s.readCKey(ckey); err != nil {
		return nil, fmt.Errorf("fichier racine : %w", err)
	}
	return s, nil
}

// Installed indique si un produit est installé dans le dossier donné.
func Installed(install, product string) bool {
	_, err := findBuild(filepath.Join(install, ".build.info"), product)
	return err == nil
}

// File renvoie le contenu d'un fichier désigné par son FileDataID.
func (s *Storage) File(id int) ([]byte, error) {
	keys, err := rootLookup(s.root, id)
	if err != nil {
		return nil, err
	}
	lastErr := ErrMissing
	for _, k := range keys {
		data, err := s.readCKey(k)
		if err == nil {
			return data, nil
		}
		lastErr = err
	}
	return nil, fmt.Errorf("fichier %d : %w", id, lastErr)
}

// findBuild lit .build.info, où chaque produit du dossier tient une ligne.
func findBuild(path, product string) (map[string]string, error) {
	// #nosec G304 -- le dossier du jeu est désigné par la personne qui lance l'outil.
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.ReplaceAll(string(raw), "\r", ""), "\n")
	var header []string
	for _, h := range strings.Split(lines[0], "|") {
		name, _, _ := strings.Cut(h, "!")
		header = append(header, name)
	}
	for _, line := range lines[1:] {
		cells := strings.Split(line, "|")
		if len(cells) != len(header) {
			continue
		}
		row := map[string]string{}
		for i, h := range header {
			row[h] = cells[i]
		}
		if row["Product"] == product && row["Active"] != "0" {
			return row, nil
		}
	}
	return nil, fmt.Errorf("%s n'est pas installé ici", product)
}

// config lit un fichier de configuration désigné par son empreinte.
func (s *Storage) config(key string) (map[string]string, error) {
	if len(key) < 4 {
		return nil, errors.New("clé de configuration absente de .build.info")
	}
	// #nosec G304 -- la clé vient de .build.info, dans ce même dossier.
	raw, err := os.ReadFile(filepath.Join(s.dir, "config", key[:2], key[2:4], key))
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, line := range strings.Split(string(raw), "\n") {
		if k, v, ok := strings.Cut(line, "="); ok {
			out[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	return out, nil
}

// loadIndexes charge les index locaux sans les développer en mémoire.
func (s *Storage) loadIndexes() error {
	files, err := filepath.Glob(filepath.Join(s.dir, "data", "*.idx"))
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return errors.New("aucun index dans Data/data")
	}
	// Le nom porte le numéro de version : l'index le plus récent d'abord.
	sort.Sort(sort.Reverse(sort.StringSlice(files)))
	for _, f := range files {
		// #nosec G304 -- f sort du Glob ci-dessus.
		raw, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		if len(raw) < 16 {
			continue
		}
		start := (8 + int(binary.LittleEndian.Uint32(raw)) + 15) &^ 15
		if start+8 > len(raw) {
			return fmt.Errorf("index illisible : %s", filepath.Base(f))
		}
		size := int(binary.LittleEndian.Uint32(raw[start:]))
		if start+8+size > len(raw) {
			return fmt.Errorf("index tronqué : %s", filepath.Base(f))
		}
		s.indexes = append(s.indexes, raw[start+8:start+8+size])
	}
	return nil
}

// readCKey lit un contenu désigné par sa clé de contenu.
func (s *Storage) readCKey(ckey []byte) ([]byte, error) {
	ekey, ok := s.encoding.lookup(ckey)
	if !ok {
		return nil, ErrMissing
	}
	return s.readEKey(ekey)
}

// readEKey lit un contenu désigné par sa clé d'encodage. L'index n'en garde
// que les neuf premiers octets.
func (s *Storage) readEKey(ekey []byte) ([]byte, error) {
	for _, idx := range s.indexes {
		for o := 0; o+indexEntrySize <= len(idx); o += indexEntrySize {
			if !bytes.Equal(idx[o:o+9], ekey[:9]) {
				continue
			}
			low := binary.BigEndian.Uint32(idx[o+10:])
			archive := int(idx[o+9])<<2 | int(low>>30)
			offset := int64(low & 0x3FFFFFFF)
			size := int(binary.LittleEndian.Uint32(idx[o+14:]))
			return s.readArchive(archive, offset, size)
		}
	}
	return nil, ErrMissing
}

// readArchive extrait un enregistrement d'un fichier data.NNN et le
// décompresse.
func (s *Storage) readArchive(archive int, offset int64, size int) ([]byte, error) {
	if size <= dataHeaderSize {
		return nil, ErrMissing
	}
	f, err := os.Open(filepath.Join(s.dir, "data", fmt.Sprintf("data.%03d", archive)))
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	buf := make([]byte, size-dataHeaderSize)
	if _, err := f.ReadAt(buf, offset+dataHeaderSize); err != nil {
		return nil, err
	}
	return decodeBLTE(buf)
}
