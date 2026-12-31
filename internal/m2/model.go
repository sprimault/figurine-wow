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
	Pos Vec3
	// Normal est la direction de la surface au sommet. Elle ne décrit pas la
	// facette, qui est plate, mais la surface courbe que le modèle approche :
	// c'est ce qui permet de rendre au maillage la rondeur que le jeu ne
	// simule qu'à l'éclairage.
	Normal Vec3
	// UV situe le sommet sur la texture de sa section. Un sommet en porte
	// deux jeux ; le second ne sert qu'aux reflets d'environnement, et une
	// figurine n'en a pas l'usage.
	UV      [2]float64
	Weights [4]uint8
	Bones   [4]uint8
}

// Les natures de texture. Seule la première est un fichier que le modèle
// désigne lui-même : les autres sont fournies par le contexte, et leur
// identifiant est nul.
const (
	TextureFile = iota
	TextureSkin
	TextureObjectSkin
	_ // lame d'arme
	_ // manche d'arme
	_ // environnement
	TextureHair
	TextureFacialHair
	TextureSkinExtra
	_ // interface
	_ // peau de personnage cuite
	// TextureMonster est la première des trois natures d'une créature, qui se
	// suivent. Leurs images viennent de l'affichage de la créature.
	TextureMonster
	_ // monstre 2
	_ // monstre 3
	_ // icône d'objet
	_ // fond de blason
	_ // couleur d'emblème
	_ // bordure de blason
	_ // emblème de guilde
	// Les deux dernières sont des calques de personnalisation apparus avec
	// Shadowlands. Le corps d'un personnage moderne les réclame.
	TextureEyes
	TextureAccessory
)

// TextureNone est le Kind d'une surface qui ne désigne aucune image.
//
// Sans lui, une section sans texture et une section dont le modèle porte
// l'identifiant sont la même valeur : Kind vaut zéro dans les deux cas, et
// FileID aussi tant que le fichier n'a pas été lu. L'écart ne se voit alors
// nulle part, et un défaut de lecture passe pour une absence de donnée.
const TextureNone = -1

// Texture dit où prendre l'image d'une surface.
//
// Kind vaut TextureFile quand le modèle porte lui-même l'identifiant du
// fichier. Toute autre valeur désigne une image que le modèle ne connaît pas et
// que l'habillage doit fournir : la peau du personnage, sa pilosité, la texture
// composée d'une pièce d'armure. FileID est alors nul, et ce n'est pas un
// manque.
type Texture struct {
	Kind   int
	FileID int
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
	Glow bool
	// Texture est l'indice dans Model.Textures, ou -1 quand la section n'en
	// a pas — ce qui arrive sur un modèle dont la table est vide.
	Texture int
	// Opaque dit que l'alpha de la texture ne compte pas. Le jeu ne découpe
	// une surface d'après son alpha que dans le mode de fusion prévu pour
	// cela ; une image peut très bien porter un canal alpha que son mode
	// ignore, et la trouer alors en fait apparaître le fond.
	Opaque    bool
	Triangles [][3]int
}

// Model est la géométrie d'un M2 et de son premier .skin, le plus détaillé.
type Model struct {
	Vertices    []Vertex
	Sections    []Section
	Textures    []Texture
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
	textureSize    = 16
	firstAdditive  = 3
)

// blendOpaque est le mode de fusion qui ignore l'alpha de sa texture.
//
// Les autres modes en font quelque chose — une découpe, un fondu, un ajout —,
// celui-ci non : l'image est posée telle quelle et son canal alpha, quand elle
// en a un, ne décide de rien. Beaucoup de textures d'équipement en portent un
// qui ne sert qu'à une autre couche, et les trouer en fait voir le fond.
const blendOpaque = 0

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
	var body, textureIDs []byte
	var skinID, skelID int
	var anims []animFile
	err := chunk.Each(raw, func(tag string, data []byte) error {
		switch tag {
		case "MD21":
			body = data
		case "TXID":
			textureIDs = data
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
		v.Normal = vec3(r, p+20)
		v.UV = [2]float64{r.F32(p + 32), r.F32(p + 36)}
	}
	n, o = r.Array(0x70, 4)
	blends := make([]int, n)
	for i := range blends {
		blends[i] = r.U16(o + 4*i + 2)
	}
	m.Textures = readTextures(r, textureIDs)
	lookup := readTextureLookup(r)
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
	if m.Sections, err = parseSkin(raw, blends, lookup, len(m.Textures), len(m.Vertices)); err != nil {
		return nil, fmt.Errorf(".skin %d : %w", skinID, err)
	}
	return m, nil
}

// readTextures lit la table des textures du modèle.
//
// Le type vit dans le corps du M2, l'identifiant du fichier dans un bloc à
// part : les deux tables sont parallèles, et un modèle ancien n'a pas la
// seconde. Il désigne alors ses images par un chemin, que rien ici ne sait
// ouvrir — gamedata ne connaît que les identifiants. Ces modèles sortent donc
// sans texture plutôt qu'avec une fausse.
func readTextures(r *chunk.Reader, ids []byte) []Texture {
	n, o := r.Array(0x50, textureSize)
	out := make([]Texture, n)
	for i := range out {
		out[i].Kind = r.U32(o + i*textureSize)
		if 4*i+4 <= len(ids) {
			out[i].FileID = int(binary.LittleEndian.Uint32(ids[4*i:]))
		}
	}
	return out
}

// readTextureLookup lit la table qui sépare les lots de dessin des textures.
// Un lot ne nomme pas sa texture : il donne un rang dans cette table.
//
// Le décalage se compte depuis le début du bloc MD21, et six tableaux séparent
// celui des textures de celui-ci : transparences, transformations, index par
// identifiant, matériaux, correspondance des os. Viser 0x58, le premier des
// six, rend les transparences — qu'un modèle n'a presque jamais qu'en un seul
// exemplaire. La table paraît alors longue de 1, aucun lot ne trouve son rang,
// et les sections sortent sans image.
func readTextureLookup(r *chunk.Reader) []int {
	n, o := r.Array(0x80, 2)
	out := make([]int, n)
	for i := range out {
		out[i] = r.U16(o + 2*i)
	}
	return out
}

// parseSkin lit les sections. blends donne le mode de fusion de chaque
// matériau du modèle, lookup le rang de texture de chaque lot, et textures le
// nombre d'entrées de la table du modèle.
func parseSkin(raw []byte, blends, lookup []int, textures, vertices int) ([]Section, error) {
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
	opaque := make([]bool, n)
	textured := make([]bool, n)
	image := make([]int, n)
	for i := range image {
		image[i] = -1
	}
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
		// Une section a souvent plusieurs lots, un par couche ; la première
		// porte la matière, les suivantes des effets. Seule la première
		// compte ici, d'où le test.
		if image[section] < 0 {
			opaque[section] = material < len(blends) && blends[material] == blendOpaque
			if combo := r.U16(o + 0x10); combo < len(lookup) && lookup[combo] < textures {
				image[section] = lookup[combo]
			}
		}
	}

	sections := make([]Section, n)
	for i := range sections {
		o := sectionAt + i*sectionSize
		s := &sections[i]
		s.Geoset = r.U16(o)
		s.Glow = textured[i] && !solid[i]
		s.Opaque = opaque[i]
		s.Texture = image[i]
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
