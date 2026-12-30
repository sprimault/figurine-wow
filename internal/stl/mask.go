// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

package stl

// mask porte un bit par cellule de la grille. Le comblage des creux en
// manipule trois à la fois, d'où ce type plutôt que le décalage recopié à
// chaque accès.
type mask []uint64

// newMask rend un masque de n bits, tous à zéro.
func newMask(n int) mask { return make(mask, (n+63)/64) }

// get dit si le bit i est posé.
func (m mask) get(i int) bool { return m[i>>6]&(1<<(i&63)) != 0 }

// set pose le bit i.
func (m mask) set(i int) { m[i>>6] |= 1 << (i & 63) }

// clear retire le bit i.
func (m mask) clear(i int) { m[i>>6] &^= 1 << (i & 63) }

// count rend le nombre de bits posés.
func (m mask) count() int {
	n := 0
	for _, w := range m {
		for ; w != 0; w &= w - 1 {
			n++
		}
	}
	return n
}
