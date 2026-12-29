// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

package m2

import (
	"encoding/binary"
	"fmt"
	"math"
)

// reader lit un bloc dont les décalages internes partent du début. Une lecture
// hors limites est mémorisée et rend zéro, ce qui évite de tester chaque champ.
type reader struct {
	b   []byte
	err error
}

// at rend n octets, ou des zéros si la demande sort du bloc.
func (r *reader) at(o, n int) []byte {
	if o < 0 || n < 0 || o+n > len(r.b) {
		if r.err == nil {
			r.err = fmt.Errorf("lecture hors limites (%d+%d sur %d)", o, n, len(r.b))
		}
		return make([]byte, max(0, min(n, 64)))
	}
	return r.b[o : o+n]
}

// u16 lit un entier court non signé.
func (r *reader) u16(o int) int { return int(binary.LittleEndian.Uint16(r.at(o, 2))) }

// i16 lit un entier court signé.
func (r *reader) i16(o int) int {
	// #nosec G115 -- champ signé, la conversion le relit.
	return int(int16(binary.LittleEndian.Uint16(r.at(o, 2))))
}

// u32 lit un entier non signé.
func (r *reader) u32(o int) int { return int(binary.LittleEndian.Uint32(r.at(o, 4))) }

// f32 lit un flottant.
func (r *reader) f32(o int) float64 {
	return float64(math.Float32frombits(binary.LittleEndian.Uint32(r.at(o, 4))))
}

// vec3 lit trois flottants.
func (r *reader) vec3(o int) Vec3 { return Vec3{r.f32(o), r.f32(o + 4), r.f32(o + 8)} }

// array lit un couple nombre/décalage et vérifie que les éléments tiennent
// dans le bloc.
func (r *reader) array(o, size int) (count, offset int) {
	count, offset = r.u32(o), r.u32(o+4)
	if count == 0 {
		return 0, 0
	}
	r.at(offset, count*size)
	if r.err != nil {
		return 0, 0
	}
	return count, offset
}

// chunks parcourt les blocs étiquetés d'un fichier.
func chunks(b []byte, visit func(tag string, data []byte) error) error {
	for len(b) >= 8 {
		n := int(binary.LittleEndian.Uint32(b[4:]))
		if 8+n > len(b) {
			return fmt.Errorf("bloc %q tronqué", b[:4])
		}
		if err := visit(string(b[:4]), b[8:8+n]); err != nil {
			return fmt.Errorf("bloc %s : %w", b[:4], err)
		}
		b = b[8+n:]
	}
	return nil
}
