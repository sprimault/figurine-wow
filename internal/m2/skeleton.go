// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

package m2

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"

	"github.com/sprimault/figurine-wow/internal/chunk"
)

// Tailles des enregistrements et drapeaux des séquences.
const (
	boneSize     = 88
	sequenceSize = 64

	sequenceEmbedded = 0x20
	sequenceAlias    = 0x40

	noGlobalSequence = 0xFFFF
)

// track situe les clés d'une piste d'animation sans les lire.
type track struct {
	global int
	// Décalages, dans le bloc d'origine, des tableaux d'instants et de
	// valeurs : un couple nombre/position par séquence.
	times, values   int
	nTimes, nValues int
}

// Bone est un os. Key désigne son rôle quand il en a un, doigts compris, et CRC
// son nom.
type Bone struct {
	Key    int
	Parent int
	CRC    int
	Pivot  Vec3

	move, rotate, scale track
}

// sequence est une animation du modèle, ou un renvoi vers une autre.
type sequence struct {
	id, variation int
	flags         int
	alias         int
}

// animFile associe une séquence au fichier .anim qui la porte.
type animFile struct {
	id, variation, file int
}

// clipSet réunit des séquences et les os qui les animent. Un squelette dérivé
// en a deux : les siennes, puis celles de son parent.
type clipSet struct {
	data      []byte
	sequences []sequence
	bones     []Bone
	files     []animFile
}

// Skeleton porte la hiérarchie des os et de quoi les animer.
type Skeleton struct {
	Bones []Bone

	clips []clipSet
	load  Loader
}

// readSequences lit la table des animations.
func readSequences(r *chunk.Reader, at int) []sequence {
	n, o := r.Array(at, sequenceSize)
	out := make([]sequence, n)
	for i := range out {
		p := o + i*sequenceSize
		out[i] = sequence{id: r.U16(p), variation: r.U16(p + 2), flags: r.U32(p + 12), alias: r.U16(p + 62)}
	}
	return out
}

// readBones lit les os et situe leurs pistes.
func readBones(r *chunk.Reader, at int) []Bone {
	n, o := r.Array(at, boneSize)
	out := make([]Bone, n)
	for i := range out {
		p := o + i*boneSize
		out[i] = Bone{
			// #nosec G115 -- champ signé, -1 vaut « aucun rôle ».
			Key:    int(int32(r.U32(p))),
			Parent: r.I16(p + 8),
			CRC:    r.U32(p + 12),
			move:   readTrack(r, p+16),
			rotate: readTrack(r, p+36),
			scale:  readTrack(r, p+56),
			Pivot:  vec3(r, p+76),
		}
	}
	return out
}

// readTrack situe une piste.
func readTrack(r *chunk.Reader, p int) track {
	t := track{global: r.U16(p + 2)}
	t.nTimes, t.times = r.Array(p+4, 8)
	t.nValues, t.values = r.Array(p+12, 8)
	return t
}

// parseAnimFiles lit le bloc AFID.
func parseAnimFiles(b []byte) []animFile {
	out := make([]animFile, len(b)/8)
	for i := range out {
		e := b[8*i:]
		out[i] = animFile{
			id:        int(binary.LittleEndian.Uint16(e)),
			variation: int(binary.LittleEndian.Uint16(e[2:])),
			file:      int(binary.LittleEndian.Uint32(e[4:])),
		}
	}
	return out
}

// loadSkel charge un .skel et son parent éventuel, qui apporte alors la
// structure et les points d'attache.
func loadSkel(id int, load Loader) (*Skeleton, []Attachment, error) {
	own, attachments, parent, err := readSkel(id, load)
	if err != nil {
		return nil, nil, err
	}
	s := &Skeleton{Bones: own.bones, clips: []clipSet{own}, load: load}
	if parent != 0 {
		base, inherited, _, err := readSkel(parent, load)
		if err != nil {
			return nil, nil, err
		}
		s.clips = append(s.clips, base)
		if len(base.bones) > 0 {
			s.Bones = base.bones
		}
		if len(inherited) > 0 {
			attachments = inherited
		}
	}
	return s, attachments, nil
}

// readSkel lit un seul fichier .skel et rend l'identifiant de son parent.
func readSkel(id int, load Loader) (set clipSet, attachments []Attachment, parent int, err error) {
	raw, err := load(id)
	if err != nil {
		return set, nil, 0, err
	}
	err = chunk.Each(raw, func(tag string, data []byte) error {
		r := chunk.New(data)
		switch tag {
		case "SKS1":
			set.sequences = readSequences(r, 8)
		case "SKB1":
			set.data = data
			set.bones = readBones(r, 0)
		case "SKA1":
			attachments = readAttachments(r, 0)
		case "SKPD":
			parent = r.U32(8)
		case "AFID":
			set.files = parseAnimFiles(data)
		}
		return r.Err()
	})
	if err != nil {
		err = fmt.Errorf(".skel %d : %w", id, err)
	}
	return set, attachments, parent, err
}

// clip est une séquence prête à lire : ses données externes éventuelles sont
// chargées.
type clip struct {
	set      *clipSet
	index    int
	external []byte
}

// clip cherche une animation, d'abord dans le squelette dérivé. Il rend nil si
// aucun jeu de séquences ne la contient.
func (s *Skeleton) clip(id int) (*clip, error) {
	for c := range s.clips {
		set := &s.clips[c]
		for i, seq := range set.sequences {
			if seq.id != id || seq.variation != 0 {
				continue
			}
			// La longueur de la chaîne d'alias borne la boucle.
			for range set.sequences {
				if seq.flags&sequenceAlias == 0 || seq.alias >= len(set.sequences) {
					break
				}
				i = seq.alias
				seq = set.sequences[i]
			}
			if seq.flags&sequenceEmbedded != 0 {
				return &clip{set: set, index: i}, nil
			}
			for _, f := range set.files {
				if f.id != seq.id || f.variation != seq.variation || f.file == 0 {
					continue
				}
				raw, err := s.load(f.file)
				if err != nil {
					return nil, err
				}
				return &clip{set: set, index: i, external: animData(raw)}, nil
			}
		}
	}
	return nil, nil
}

// animData isole les données d'os d'un fichier .anim, découpé en blocs ou non.
func animData(raw []byte) []byte {
	var model, bones []byte
	err := chunk.Each(raw, func(tag string, data []byte) error {
		switch tag {
		case "AFM2":
			model = data
		case "AFSB":
			bones = data
		}
		return nil
	})
	switch {
	case err == nil && bones != nil:
		return bones
	case err == nil && model != nil:
		return model
	}
	return raw
}

// first rend l'emplacement de la première clé d'une piste.
func (c *clip) first(t track, size int) (*chunk.Reader, int, bool) {
	header := chunk.New(c.set.data)
	index, data := c.index, c.external
	if t.global != noGlobalSequence {
		index, data = 0, nil
	}
	if index >= t.nTimes || index >= t.nValues || header.U32(t.times+8*index) == 0 {
		return nil, 0, false
	}
	count, offset := header.U32(t.values+8*index), header.U32(t.values+8*index+4)
	if data == nil {
		data = c.set.data
	}
	if count == 0 || header.Err() != nil || offset+size > len(data) {
		return nil, 0, false
	}
	return chunk.New(data), offset, true
}

// local calcule la transformation propre d'un os autour de son pivot.
func (c *clip) local(b *Bone, pivot Vec3) Mat {
	m := Translation(pivot)
	if r, o, ok := c.first(b.move, 12); ok {
		m = m.Mul(Translation(vec3(r, o)))
	}
	if r, o, ok := c.first(b.rotate, 8); ok {
		var q [4]float64
		for i := range q {
			q[i] = (float64(r.U16(o+2*i)) - 32767) / 32767
		}
		m = m.Mul(rotation(q))
	}
	if r, o, ok := c.first(b.scale, 12); ok {
		v := vec3(r, o)
		m = m.Mul(Mat{{v[0]}, {0, v[1]}, {0, 0, v[2]}})
	}
	return m.Mul(Translation(Vec3{-pivot[0], -pivot[1], -pivot[2]}))
}

// Animations utilisées : debout, et mains refermées.
const (
	animStand      = 0
	animHandClosed = 15
)

// ErrIncompletePose signale qu'une animation manque au squelette. Pose rend
// alors les matrices quand même : les os qu'elle aurait animés gardent la pose
// de référence du modèle, et le message dit laquelle manque et ce qui s'ensuit.
//
// Une erreur plutôt qu'un indicateur parce que l'appelant seul peut le dire à
// l'utilisateur, et qu'un appelant qui l'oublie arrête la figurine au lieu de
// l'imprimer de travers.
var ErrIncompletePose = errors.New("pose incomplète")

// Pose calcule les matrices des os au repos debout, doigts refermés du côté
// demandé. Elle rend ErrIncompletePose, avec les matrices, quand une des deux
// animations manque.
func (s *Skeleton) Pose(gripRight, gripLeft bool) ([]Mat, error) {
	out := make([]Mat, len(s.Bones))
	for i := range out {
		out[i] = Identity
	}
	stand, err := s.clip(animStand)
	if err != nil {
		return nil, err
	}
	if stand == nil {
		return out, fmt.Errorf("%w : animation debout absente, le corps garde la pose de référence du modèle, bras écartés", ErrIncompletePose)
	}
	// Les deux manques s'excluent : sans le repos debout, la main ouverte est
	// le moindre des défauts de la figurine.
	var closed *clip
	var incomplete error
	if gripRight || gripLeft {
		if closed, err = s.clip(animHandClosed); err != nil {
			return nil, err
		}
		if closed == nil {
			incomplete = fmt.Errorf("%w : animation des mains refermées absente, les doigts restent tendus autour de ce qu'ils tiennent", ErrIncompletePose)
		}
	}

	done := make([]bool, len(s.Bones))
	var solve func(i, depth int)
	solve = func(i, depth int) {
		if done[i] || depth > len(s.Bones) {
			return
		}
		done[i] = true
		b := &s.Bones[i]
		c := stand
		// Os de doigts : 8 à 12 à droite, 13 à 17 à gauche.
		right, left := b.Key >= 8 && b.Key <= 12, b.Key >= 13 && b.Key <= 17
		if closed != nil && (gripRight && right || gripLeft && left) {
			c = closed
		}
		if i < len(c.set.bones) {
			out[i] = c.local(&c.set.bones[i], b.Pivot)
		}
		if b.Parent >= 0 && b.Parent < len(s.Bones) {
			solve(b.Parent, depth+1)
			out[i] = out[b.Parent].Mul(out[i])
		}
	}
	for i := range s.Bones {
		solve(i, 0)
	}
	return out, incomplete
}

// Borrow associe à chaque os du modèle la matrice de l'os correspondant du
// personnage, reconnu par son pivot et son nom.
func (s *Skeleton) Borrow(body *Skeleton, pose []Mat) []Mat {
	out := make([]Mat, len(s.Bones))
	for i, b := range s.Bones {
		best := -1
		for j, c := range body.Bones {
			samePivot := true
			for k := range 3 {
				samePivot = samePivot && math.Abs(b.Pivot[k]-c.Pivot[k]) < 1e-4
			}
			if samePivot && b.CRC == c.CRC {
				best = j
				break
			}
			if best < 0 && (samePivot || b.CRC != 0 && b.CRC == c.CRC) {
				best = j
			}
		}
		switch {
		case best >= 0:
			out[i] = pose[best]
		case b.Parent >= 0 && b.Parent < i:
			out[i] = out[b.Parent]
		default:
			out[i] = Identity
		}
	}
	return out
}

// Skin applique une pose aux sommets et rend, pour chacun, sa position et la
// direction de la surface. Un sommet qu'aucune matrice n'entraîne échoue :
// le laisser en pose de référence le détacherait du reste du modèle, et une
// figurine disloquée se découvre à la sortie du bac.
//
// La normale suit les mêmes os que la position, mais sans leur translation.
// Une moyenne de directions n'est plus unitaire, d'où la renormalisation ;
// un sommet dont les os s'opposent exactement n'en a plus, et reçoit celle de
// la pose de référence faute de mieux.
func (m *Model) Skin(pose []Mat) (points, normals []Vec3, err error) {
	points = make([]Vec3, len(m.Vertices))
	normals = make([]Vec3, len(m.Vertices))
	for i, v := range m.Vertices {
		var sum, dir Vec3
		total := 0.0
		for k, w := range v.Weights {
			if w == 0 {
				continue
			}
			b := int(v.Bones[k])
			if b >= len(pose) {
				return nil, nil, fmt.Errorf("sommet %d : os %d au-delà des %d de la pose", i, b, len(pose))
			}
			f := float64(w)
			sum = sum.Add(pose[b].Apply(v.Pos).Scale(f))
			dir = dir.Add(pose[b].Rotate(v.Normal).Scale(f))
			total += f
		}
		if total == 0 {
			return nil, nil, fmt.Errorf("sommet %d : tous ses poids sont nuls", i)
		}
		points[i] = sum.Scale(1 / total)
		if n := math.Sqrt(dir.Dot(dir)); n > 1e-9 {
			normals[i] = dir.Scale(1 / n)
		} else {
			normals[i] = v.Normal
		}
	}
	return points, normals, nil
}
