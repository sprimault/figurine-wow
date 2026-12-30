// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

package m2

import (
	"encoding/binary"
	"errors"
	"math"
	"strings"
	"testing"
)

// rightFinger est la clé d'un os de l'index droit, de ceux que l'animation des
// mains refermées reprend au repos debout.
const rightFinger = 8

// testClip associe un identifiant d'animation à la translation qu'elle impose
// à l'os d'essai.
type testClip struct {
	id    int
	shift Vec3
}

// moveTrack fabrique une piste de translation d'une clé par séquence, et le
// bloc qui la porte : les instants d'abord, les valeurs ensuite, un couple
// nombre/décalage par séquence, puis les translations. C'est la disposition que
// first attend, et elle seule permet de distinguer deux séquences — qui
// partagent la piste et ne diffèrent que par l'indice.
func moveTrack(shifts []Vec3) (track, []byte) {
	n := len(shifts)
	values, first := 8*n, 16*n
	data := make([]byte, first+12*n)
	for i, shift := range shifts {
		at := first + 12*i
		// Les instants : first n'en lit que le nombre, jamais la position.
		binary.LittleEndian.PutUint32(data[8*i:], 1)
		binary.LittleEndian.PutUint32(data[values+8*i:], 1)
		binary.LittleEndian.PutUint32(data[values+8*i+4:], uint32(at))
		for c, x := range shift {
			binary.LittleEndian.PutUint32(data[at+4*c:], math.Float32bits(float32(x)))
		}
	}
	// global à noGlobalSequence : la piste suit la séquence, pas une séquence
	// globale, et first garde donc l'indice du clip.
	return track{global: noGlobalSequence, nTimes: n, times: 0, nValues: n, values: values}, data
}

// skeletonWith monte un squelette d'un seul os, un doigt de la main droite,
// animé par les séquences données dans l'ordre.
func skeletonWith(clips ...testClip) *Skeleton {
	shifts := make([]Vec3, len(clips))
	seqs := make([]sequence, len(clips))
	for i, c := range clips {
		shifts[i] = c.shift
		seqs[i] = sequence{id: c.id, flags: sequenceEmbedded}
	}
	move, data := moveTrack(shifts)
	bones := []Bone{{Key: rightFinger, Parent: -1, Pivot: Vec3{0, 0, 3}, move: move}}
	return &Skeleton{
		Bones: bones,
		clips: []clipSet{{data: data, bones: bones, sequences: seqs}},
	}
}

// standing et gripping sont les deux translations d'essai, choisies distinctes
// pour que la pose dise de quelle séquence elle vient.
var (
	standing = Vec3{0, 0, 7}
	gripping = Vec3{0, 0, 9}
)

// origin situe l'os unique du squelette d'essai.
func origin(pose []Mat) Vec3 { return pose[0].Apply(Vec3{}) }

// TestPoseAppliesStand vérifie qu'une animation debout présente déplace bien
// les os : sans cela, l'absence d'animation ne se distinguerait de rien.
func TestPoseAppliesStand(t *testing.T) {
	pose, err := skeletonWith(testClip{animStand, standing}).Pose(false, false)
	if err != nil {
		t.Fatalf("Pose : %v", err)
	}
	if got := origin(pose); got != standing {
		t.Errorf("os non animé : %v au lieu de %v", got, standing)
	}
}

// TestPoseClosesTheRightHand vérifie qu'un doigt de la main droite prend
// l'animation des mains refermées quand cette main tient quelque chose, et
// garde le repos debout quand c'est l'autre qui tient.
func TestPoseClosesTheRightHand(t *testing.T) {
	for _, c := range []struct {
		name                string
		gripRight, gripLeft bool
		want                Vec3
	}{
		{"main droite chargée", true, false, gripping},
		{"main gauche chargée", false, true, standing},
		{"mains vides", false, false, standing},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := skeletonWith(testClip{animStand, standing}, testClip{animHandClosed, gripping})
			pose, err := s.Pose(c.gripRight, c.gripLeft)
			if err != nil {
				t.Fatalf("Pose : %v", err)
			}
			if got := origin(pose); got != c.want {
				t.Errorf("doigt en %v, attendu %v", got, c.want)
			}
		})
	}
}

// TestPoseWithoutStandIsReported garde l'invariant du manque qui se dit : un
// squelette qui a des animations mais pas celle du repos debout rend
// ErrIncompletePose, et rend quand même la pose de référence pour que
// l'appelant puisse choisir de continuer.
func TestPoseWithoutStandIsReported(t *testing.T) {
	pose, err := skeletonWith(testClip{animHandClosed, standing}).Pose(false, false)
	if !errors.Is(err, ErrIncompletePose) || !strings.Contains(err.Error(), "debout") {
		t.Fatalf("erreur rendue : %v, attendu ErrIncompletePose sur l'animation debout", err)
	}
	if len(pose) != 1 || pose[0] != Identity {
		t.Errorf("pose rendue %v, attendu une identité par os", pose)
	}
}

// TestPoseWithoutGripIsReported garde l'autre moitié : une main qui tient une
// arme sans que le squelette sache la refermer reste ouverte, ce qui se voit
// et doit se dire. Le reste de la pose, lui, est bon.
func TestPoseWithoutGripIsReported(t *testing.T) {
	pose, err := skeletonWith(testClip{animStand, standing}).Pose(true, false)
	if !errors.Is(err, ErrIncompletePose) || !strings.Contains(err.Error(), "refermées") {
		t.Fatalf("erreur rendue : %v, attendu ErrIncompletePose sur les mains refermées", err)
	}
	if got := origin(pose); got != standing {
		t.Errorf("doigt en %v, attendu le repos debout %v", got, standing)
	}
}

// TestSkin vérifie la moyenne pondérée de deux matrices.
func TestSkin(t *testing.T) {
	m := &Model{Vertices: []Vertex{{
		Pos:     Vec3{1, 1, 1},
		Weights: [4]uint8{128, 128},
		Bones:   [4]uint8{0, 1},
	}}}
	pose := []Mat{Translation(Vec3{10, 0, 0}), Translation(Vec3{0, 20, 0})}
	points, _, err := m.Skin(pose)
	if err != nil {
		t.Fatalf("Skin : %v", err)
	}
	if points[0] != (Vec3{6, 11, 1}) {
		t.Errorf("sommet en %v, attendu {6 11 1}", points[0])
	}
}

// TestSkinTurnsNormalsWithoutMoving vérifie que la normale suit la rotation des
// os sans suivre leur translation : une direction déplacée cesse d'être une
// direction, et la figurine se courberait n'importe comment.
func TestSkinTurnsNormalsWithoutMoving(t *testing.T) {
	m := &Model{Vertices: []Vertex{{
		Pos:     Vec3{1, 0, 0},
		Normal:  Vec3{1, 0, 0},
		Weights: [4]uint8{255},
		Bones:   [4]uint8{0},
	}}}
	// Un quart de tour autour de z, puis un déplacement franc.
	turn := Mat{{0, -1, 0, 7}, {1, 0, 0, 7}, {0, 0, 1, 7}}
	points, normals, err := m.Skin([]Mat{turn})
	if err != nil {
		t.Fatalf("Skin : %v", err)
	}
	if points[0] != (Vec3{7, 8, 7}) {
		t.Errorf("sommet en %v, attendu {7 8 7}", points[0])
	}
	if normals[0] != (Vec3{0, 1, 0}) {
		t.Errorf("normale %v, attendu {0 1 0}", normals[0])
	}
}

// TestSkinRenormalizes garde la longueur unité après moyenne : deux os qui
// tournent différemment rendent une somme plus courte que un, et un carreau
// construit sur une normale courte se bombe moins qu'il ne devrait.
func TestSkinRenormalizes(t *testing.T) {
	m := &Model{Vertices: []Vertex{{
		Pos:     Vec3{0, 0, 0},
		Normal:  Vec3{1, 0, 0},
		Weights: [4]uint8{128, 128},
		Bones:   [4]uint8{0, 1},
	}}}
	quarter := Mat{{0, -1, 0, 0}, {1, 0, 0, 0}, {0, 0, 1, 0}}
	_, normals, err := m.Skin([]Mat{Identity, quarter})
	if err != nil {
		t.Fatalf("Skin : %v", err)
	}
	n := normals[0]
	if d := math.Abs(math.Sqrt(n.Dot(n)) - 1); d > 1e-9 {
		t.Errorf("normale %v de longueur %.6f, attendu 1", n, math.Sqrt(n.Dot(n)))
	}
	// À mi-chemin entre x et y, donc les deux composantes égales.
	if math.Abs(n[0]-n[1]) > 1e-9 || n[2] != 0 {
		t.Errorf("normale %v, attendue à mi-chemin entre {1 0 0} et {0 1 0}", n)
	}
}

// TestSkinKeepsNormalWhenBonesCancel garde le repli : deux os opposés annulent
// la direction, et le sommet reçoit celle de la pose de référence plutôt qu'un
// vecteur nul, qui aplatirait son carreau.
func TestSkinKeepsNormalWhenBonesCancel(t *testing.T) {
	m := &Model{Vertices: []Vertex{{
		Pos:     Vec3{0, 0, 0},
		Normal:  Vec3{0, 0, 1},
		Weights: [4]uint8{128, 128},
		Bones:   [4]uint8{0, 1},
	}}}
	flip := Mat{{1, 0, 0, 0}, {0, 1, 0, 0}, {0, 0, -1, 0}}
	_, normals, err := m.Skin([]Mat{Identity, flip})
	if err != nil {
		t.Fatalf("Skin : %v", err)
	}
	if normals[0] != (Vec3{0, 0, 1}) {
		t.Errorf("normale %v, attendu celle de référence {0 0 1}", normals[0])
	}
}

// TestSkinRefusesVertexWithoutPose garde le second versant du même invariant :
// un sommet qu'aucune matrice n'entraîne arrête le modèle au lieu de rester en
// pose de référence, où il se détacherait du reste.
func TestSkinRefusesVertexWithoutPose(t *testing.T) {
	for _, c := range []struct {
		name   string
		vertex Vertex
		want   string
	}{
		{
			"os au-delà de la pose",
			Vertex{Pos: Vec3{1, 1, 1}, Weights: [4]uint8{255}, Bones: [4]uint8{3}},
			"os 3 au-delà des 1 de la pose",
		},
		{
			"poids tous nuls",
			Vertex{Pos: Vec3{1, 1, 1}},
			"tous ses poids sont nuls",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			m := &Model{Vertices: []Vertex{c.vertex}}
			points, normals, err := m.Skin([]Mat{Identity})
			if points != nil || normals != nil {
				t.Errorf("sommets rendus malgré l'erreur : %v, %v", points, normals)
			}
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("erreur %v, attendu « sommet 0 : %s »", err, c.want)
			}
		})
	}
}
