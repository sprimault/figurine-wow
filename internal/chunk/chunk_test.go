// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

package chunk

import (
	"encoding/binary"
	"errors"
	"math"
	"testing"
)

// block fabrique un bloc portant les entiers donnés, sur quatre octets chacun.
func block(values ...uint32) []byte {
	b := make([]byte, 4*len(values))
	for i, v := range values {
		binary.LittleEndian.PutUint32(b[4*i:], v)
	}
	return b
}

// TestReadsFields vérifie que chaque largeur se lit au bon décalage.
func TestReadsFields(t *testing.T) {
	b := []byte{0x7F, 0x34, 0x12, 0xFF, 0xFF, 0x78, 0x56, 0x34, 0x12}
	r := New(b)
	if got := r.U8(0); got != 0x7F {
		t.Errorf("U8 = %#x, attendu 0x7f", got)
	}
	if got := r.U16(1); got != 0x1234 {
		t.Errorf("U16 = %#x, attendu 0x1234", got)
	}
	if got := r.I16(3); got != -1 {
		t.Errorf("I16 = %d, attendu -1", got)
	}
	if got := r.U32(5); got != 0x12345678 {
		t.Errorf("U32 = %#x, attendu 0x12345678", got)
	}
	if r.Err() != nil {
		t.Errorf("erreur sur une lecture valide : %v", r.Err())
	}
}

// TestFloat vérifie la lecture d'un flottant, le seul champ dont la
// représentation ne se devine pas à l'œil.
func TestFloat(t *testing.T) {
	r := New(block(math.Float32bits(-2.5)))
	if got := r.F32(0); got != -2.5 {
		t.Errorf("F32 = %v, attendu -2.5", got)
	}
}

// TestOutOfBoundsIsRemembered vérifie qu'un débordement rend zéro et se retrouve
// à la fin. C'est ce qui autorise à ne pas tester chaque champ : sans la
// mémoire, une lecture fausse passerait pour une valeur nulle légitime.
func TestOutOfBoundsIsRemembered(t *testing.T) {
	r := New([]byte{1, 2, 3})
	if got := r.U32(0); got != 0 {
		t.Errorf("U32 au-delà du bloc = %d, attendu 0", got)
	}
	if r.Err() == nil {
		t.Fatal("un débordement n'a pas été mémorisé")
	}
	first := r.Err()
	r.U32(100)
	if r.Err() != first {
		t.Error("la seconde erreur a remplacé la première")
	}
}

// TestNegativeOffset vérifie qu'un décalage négatif, qu'un champ abîmé peut
// produire, est refusé au lieu de paniquer.
func TestNegativeOffset(t *testing.T) {
	r := New([]byte{1, 2, 3, 4})
	if got := r.At(-1, 2); len(got) != 2 {
		t.Errorf("At négatif rend %d octets, attendu 2 zéros", len(got))
	}
	if r.Err() == nil {
		t.Error("un décalage négatif a été accepté")
	}
}

// TestHugeReadDoesNotAllocate vérifie qu'une demande démesurée ne se traduit pas
// par une allocation de la même taille : un en-tête abîmé annonçant deux
// gigaoctets ferait sinon tomber le programme avant que l'erreur se lise.
func TestHugeReadDoesNotAllocate(t *testing.T) {
	r := New([]byte{1})
	if got := r.At(0, 1<<40); len(got) > 64 {
		t.Errorf("At rend %d octets pour une demande hors bornes", len(got))
	}
	if r.Err() == nil {
		t.Error("une demande démesurée a été acceptée")
	}
}

// TestArrayChecksBeforeAllocating vérifie qu'un tableau qui déborde est refusé,
// et rendu vide pour que la boucle appelante ne tourne pas.
func TestArrayChecksBeforeAllocating(t *testing.T) {
	r := New(block(4, 8))
	count, offset := r.Array(0, 16)
	if count != 0 || offset != 0 {
		t.Errorf("Array = %d à %d, attendu 0 à 0", count, offset)
	}
	if r.Err() == nil {
		t.Error("un tableau hors bloc a été accepté")
	}
}

// TestEmptyArray vérifie qu'un tableau vide n'est pas une erreur : un modèle
// sans point d'attache est licite.
func TestEmptyArray(t *testing.T) {
	r := New(block(0, 0xFFFFFF))
	if count, _ := r.Array(0, 16); count != 0 {
		t.Errorf("Array vide rend %d éléments", count)
	}
	if r.Err() != nil {
		t.Errorf("un tableau vide a produit une erreur : %v", r.Err())
	}
}

// TestEachWalksChunks vérifie que les blocs étiquetés se parcourent dans l'ordre
// et que chacun reçoit son contenu seul, sans son en-tête.
func TestEachWalksChunks(t *testing.T) {
	raw := append([]byte("ABCD"), block(2)...)
	raw = append(raw, 7, 8)
	raw = append(append(raw, []byte("EFGH")...), block(0)...)

	var tags []string
	var sizes []int
	err := Each(raw, func(tag string, data []byte) error {
		tags = append(tags, tag)
		sizes = append(sizes, len(data))
		return nil
	})
	if err != nil {
		t.Fatalf("Each : %v", err)
	}
	if len(tags) != 2 || tags[0] != "ABCD" || tags[1] != "EFGH" {
		t.Errorf("étiquettes = %v, attendu [ABCD EFGH]", tags)
	}
	if sizes[0] != 2 || sizes[1] != 0 {
		t.Errorf("tailles = %v, attendu [2 0]", sizes)
	}
}

// TestEachRejectsTruncated vérifie qu'un bloc annonçant plus que le fichier ne
// contient est refusé plutôt que découpé sur ce qui reste.
func TestEachRejectsTruncated(t *testing.T) {
	raw := append([]byte("ABCD"), block(99)...)
	if err := Each(raw, func(string, []byte) error { return nil }); err == nil {
		t.Error("un bloc tronqué a été accepté")
	}
}

// TestEachReportsVisitorError vérifie que l'erreur d'un lecteur de bloc remonte
// en nommant le bloc : c'est ce qui dit lequel des quatre fichiers d'un modèle
// a échoué.
func TestEachReportsVisitorError(t *testing.T) {
	raw := append([]byte("SKID"), block(0)...)
	boom := errors.New("bloc illisible")
	err := Each(raw, func(string, []byte) error { return boom })
	if !errors.Is(err, boom) {
		t.Fatalf("erreur = %v, attendu celle du lecteur", err)
	}
	if got := err.Error(); got == boom.Error() {
		t.Error("l'erreur ne nomme pas le bloc")
	}
}
