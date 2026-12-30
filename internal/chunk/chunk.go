// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

// Package chunk lit les fichiers binaires du jeu.
//
// Un fichier du jeu peut être tronqué, chiffré ou d'une autre version : la
// lecture échoue, elle ne panique jamais. Tout ce qui lit de tels octets passe
// par ici, pour qu'il n'y ait qu'une mécanique à tenir — le premier
// débordement est mémorisé, les lectures suivantes rendent des zéros, et
// l'erreur se teste une fois à la fin du bloc au lieu de champ en champ.
package chunk

import (
	"encoding/binary"
	"fmt"
	"math"
)

// Reader lit un bloc dont les décalages internes partent du début.
//
// Le début d'un bloc n'est pas toujours celui du fichier : dans un .anim, les
// clés se comptent depuis le bloc qui les porte. Un Reader par bloc évite d'y
// ajouter une origine à la main.
type Reader struct {
	b   []byte
	err error
}

// New ouvre la lecture d'un bloc.
func New(b []byte) *Reader { return &Reader{b: b} }

// Err rend le premier débordement rencontré, ou nil.
func (r *Reader) Err() error { return r.err }

// Len rend la taille du bloc.
func (r *Reader) Len() int { return len(r.b) }

// At rend n octets, ou des zéros si la demande sort du bloc.
func (r *Reader) At(o, n int) []byte {
	if o < 0 || n < 0 || o+n > len(r.b) || o+n < 0 {
		if r.err == nil {
			r.err = fmt.Errorf("lecture hors limites (%d+%d sur %d)", o, n, len(r.b))
		}
		return make([]byte, max(0, min(n, 64)))
	}
	return r.b[o : o+n]
}

// U8 lit un octet non signé.
func (r *Reader) U8(o int) int { return int(r.At(o, 1)[0]) }

// U16 lit un entier court non signé.
func (r *Reader) U16(o int) int { return int(binary.LittleEndian.Uint16(r.At(o, 2))) }

// I16 lit un entier court signé.
func (r *Reader) I16(o int) int {
	// #nosec G115 -- champ signé, la conversion le relit.
	return int(int16(binary.LittleEndian.Uint16(r.At(o, 2))))
}

// U32 lit un entier non signé.
//
// Le résultat est un int : sur une machine 32 bits, un champ qui dépasse deux
// milliards en sortirait négatif, mais aucun fichier du jeu n'en porte — et
// At refuserait de toute façon le décalage qui en découlerait.
func (r *Reader) U32(o int) int { return int(binary.LittleEndian.Uint32(r.At(o, 4))) }

// F32 lit un flottant.
func (r *Reader) F32(o int) float64 {
	return float64(math.Float32frombits(binary.LittleEndian.Uint32(r.At(o, 4))))
}

// Array lit un couple nombre/décalage et vérifie que les éléments tiennent dans
// le bloc, avant toute allocation.
func (r *Reader) Array(o, size int) (count, offset int) {
	count, offset = r.U32(o), r.U32(o+4)
	if count == 0 {
		return 0, 0
	}
	r.At(offset, count*size)
	if r.err != nil {
		return 0, 0
	}
	return count, offset
}

// Each parcourt les blocs étiquetés d'un fichier.
func Each(b []byte, visit func(tag string, data []byte) error) error {
	for len(b) >= 8 {
		n := int(binary.LittleEndian.Uint32(b[4:]))
		if 8+n > len(b) || 8+n < 0 {
			return fmt.Errorf("bloc %q tronqué", b[:4])
		}
		if err := visit(string(b[:4]), b[8:8+n]); err != nil {
			return fmt.Errorf("bloc %s : %w", b[:4], err)
		}
		b = b[8+n:]
	}
	return nil
}
