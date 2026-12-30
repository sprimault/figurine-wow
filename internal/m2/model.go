// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

// Package m2 lit les modèles M2 et leurs fichiers associés (.skin, .skel,
// .anim), uniquement pour ce qui touche à la géométrie.
package m2

import (
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/sprimault/figurine-wow/internal/chunk"
)

// Vertex est un sommet et les os qui l'entraînent.
type Vertex struct {
	Pos     Vec3
	Weights [4]uint8
	Bones   [4]uint8
}

// Attachment est un point du squelette où se fixe un objet.
type Attachment struct {
	ID   int
	Bone int
	Pos  Vec3
}

// Section est un morceau de surface qui s'affiche ou se masque d'un bloc.
type Section struct {
	Geoset int
	// Glow signale une surface uniquement lumineuse (halo, reflet), sans
	// matière à imprimer.
	Glow      bool
	Triangles [][3]int
}

// Model est la géométrie d'un M2 et de son premier .skin, le plus détaillé.
type Model struct {
	Vertices    []Vertex
	Sections    []Section
	Skeleton    *Skeleton
	Attachments []Attachment
}

// Loader rend le contenu d'un fichier du jeu.
type Loader func(id int) ([]byte, error)

// Tailles des enregistrements, et premier mode de fusion purement additif.
const (
	vertexSize     = 48
	attachmentSize = 40
	sectionSize    = 48
	batchSize      = 24
	firstAdditive  = 3
)

// Load lit un modèle et tous les fichiers dont il dépend.
func Load(id int, load Loader) (*Model, error) {
	raw, err := load(id)
	if err != nil {
		return nil, err
	}
	m, err := parse(raw, load)
	if err != nil {
		return nil, fmt.Errorf("modèle %d : %w", id, err)
	}
	return m, nil
}

// parse assemble un modèle à partir de son fichier principal.
func parse(raw []byte, load Loader) (*Model, error) {
	var body []byte
	var skinID, skelID int
	var anims []animFile
	err := chunk.Each(raw, func(tag string, data []byte) error {
		switch tag {
		case "MD21":
			body = data
		case "SFID":
			if len(data) >= 4 {
				skinID = int(binary.LittleEndian.Uint32(data))
			}
		case "SKID":
			if len(data) >= 4 {
				skelID = int(binary.LittleEndian.Uint32(data))
			}
		case "AFID":
			anims = parseAnimFiles(data)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(body) < 0x100 || string(body[:4]) != "MD20" {
		return nil, errors.New("en-tête M2 non reconnu")
	}
	if skinID == 0 {
		return nil, errors.New("aucun fichier .skin")
	}

	r := chunk.New(body)
	m := &Model{}
	n, o := r.Array(0x3C, vertexSize)
	m.Vertices = make([]Vertex, n)
	for i := range m.Vertices {
		v := &m.Vertices[i]
		p := o + i*vertexSize
		v.Pos = vec3(r, p)
		copy(v.Weights[:], r.At(p+12, 4))
		copy(v.Bones[:], r.At(p+16, 4))
	}
	n, o = r.Array(0x70, 4)
	blends := make([]int, n)
	for i := range blends {
		blends[i] = r.U16(o + 4*i + 2)
	}
	m.Attachments = readAttachments(r, 0xF0)
	seqs := readSequences(r, 0x1C)
	bones := readBones(r, 0x2C)
	if r.Err() != nil {
		return nil, r.Err()
	}

	if skelID != 0 {
		var attachments []Attachment
		if m.Skeleton, attachments, err = loadSkel(skelID, load); err != nil {
			return nil, err
		}
		if len(attachments) > 0 {
			m.Attachments = attachments
		}
	} else {
		m.Skeleton = &Skeleton{Bones: bones, clips: []clipSet{{data: body, sequences: seqs, bones: bones, files: anims}}, load: load}
	}

	raw, err = load(skinID)
	if err != nil {
		return nil, err
	}
	if m.Sections, err = parseSkin(raw, blends, len(m.Vertices)); err != nil {
		return nil, fmt.Errorf(".skin %d : %w", skinID, err)
	}
	return m, nil
}

// parseSkin lit les sections. blends donne le mode de fusion de chaque
// matériau du modèle.
func parseSkin(raw []byte, blends []int, vertices int) ([]Section, error) {
	if len(raw) < 48 || string(raw[:4]) != "SKIN" {
		return nil, errors.New("en-tête non reconnu")
	}
	r := chunk.New(raw)
	lookups, lookupAt := r.Array(0x04, 2)
	indices, indexAt := r.Array(0x0C, 2)
	n, sectionAt := r.Array(0x1C, sectionSize)
	batches, batchAt := r.Array(0x24, batchSize)
	if r.Err() != nil {
		return nil, r.Err()
	}

	solid := make([]bool, n)
	textured := make([]bool, n)
	for i := range batches {
		o := batchAt + i*batchSize
		section, material := r.U16(o+4), r.U16(o+10)
		if section >= n {
			continue
		}
		textured[section] = true
		if material >= len(blends) || blends[material] < firstAdditive {
			solid[section] = true
		}
	}

	sections := make([]Section, n)
	for i := range sections {
		o := sectionAt + i*sectionSize
		s := &sections[i]
		s.Geoset = r.U16(o)
		s.Glow = textured[i] && !solid[i]
		// Au-delà de 65 535 indices, le champ de niveau porte les bits hauts.
		start, count := r.U16(o+8)+r.U16(o+2)<<16, r.U16(o+10)
		if start+count > indices {
			return nil, fmt.Errorf("section %d hors des indices", i)
		}
		s.Triangles = make([][3]int, count/3)
		for t := range s.Triangles {
			for c := range 3 {
				l := r.U16(indexAt + 2*(start+3*t+c))
				if l >= lookups {
					return nil, fmt.Errorf("section %d : indice %d hors table", i, l)
				}
				v := r.U16(lookupAt + 2*l)
				if v >= vertices {
					return nil, fmt.Errorf("section %d : sommet %d inexistant", i, v)
				}
				s.Triangles[t][c] = v
			}
		}
	}
	return sections, r.Err()
}

// readAttachments lit les points d'attache, dans un .m2 comme dans un .skel.
func readAttachments(r *chunk.Reader, at int) []Attachment {
	n, o := r.Array(at, attachmentSize)
	out := make([]Attachment, n)
	for i := range out {
		p := o + i*attachmentSize
		out[i] = Attachment{ID: r.U32(p), Bone: r.U16(p + 4), Pos: vec3(r, p+8)}
	}
	return out
}
