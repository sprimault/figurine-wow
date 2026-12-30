// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

package blp

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"

	"github.com/sprimault/figurine-wow/internal/chunk"
)

// Les trois variantes de compression par blocs, telles que l'octet d'alpha les
// désigne dans un BLP2.
const (
	alphaDXT1 = 0
	alphaDXT3 = 1
	alphaDXT5 = 7
)

// fromDXT étend une image compressée par blocs de quatre pixels sur quatre.
//
// La largeur et la hauteur ne sont pas forcément des multiples de quatre : le
// dernier bloc d'une ligne déborde alors, et ce débordement se jette au lieu de
// s'écrire.
func fromDXT(level []byte, w, h, alphaType int) (*image.NRGBA, error) {
	var stride int
	switch alphaType {
	case alphaDXT1:
		stride = 8
	case alphaDXT3, alphaDXT5:
		stride = 16
	default:
		return nil, fmt.Errorf("variante DXT %d inconnue", alphaType)
	}

	bw, bh := (w+3)/4, (h+3)/4
	if len(level) < bw*bh*stride {
		return nil, fmt.Errorf("%d octets pour %d blocs de %d", len(level), bw*bh, stride)
	}

	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	var rgba [16][4]uint8
	for by := range bh {
		for bx := range bw {
			b := level[(by*bw+bx)*stride:]
			switch alphaType {
			case alphaDXT1:
				colors(b, &rgba, true)
			case alphaDXT3:
				colors(b[8:], &rgba, false)
				explicitAlpha(b, &rgba)
			case alphaDXT5:
				colors(b[8:], &rgba, false)
				interpolatedAlpha(b, &rgba)
			}
			for i, c := range rgba {
				x, y := bx*4+i%4, by*4+i/4
				if x >= w || y >= h {
					continue
				}
				copy(img.Pix[img.PixOffset(x, y):], c[:])
			}
		}
	}
	return img, nil
}

// colors étend les seize couleurs d'un bloc à partir de ses deux extrêmes.
//
// Quand le premier extrême n'est pas le plus grand, le bloc n'a que trois
// couleurs et la quatrième est transparente. Cette règle ne vaut qu'en DXT1 :
// en DXT3 et DXT5, l'alpha est porté à part et le bloc a toujours quatre
// couleurs, quel que soit l'ordre des extrêmes.
func colors(b []byte, out *[16][4]uint8, punchThrough bool) {
	c0 := int(b[0]) | int(b[1])<<8
	c1 := int(b[2]) | int(b[3])<<8
	var c [4][4]uint8
	c[0], c[1] = rgb565(c0), rgb565(c1)
	if c0 > c1 || !punchThrough {
		for k := range 3 {
			c[2][k] = mix(c[0][k], c[1][k], 1, 3)
			c[3][k] = mix(c[0][k], c[1][k], 2, 3)
		}
		c[2][3], c[3][3] = 255, 255
	} else {
		for k := range 3 {
			c[2][k] = mix(c[0][k], c[1][k], 1, 2)
		}
		c[2][3] = 255
		c[3] = [4]uint8{0, 0, 0, 0}
	}
	for i := range 16 {
		out[i] = c[b[4+i/4]>>(2*(i%4))&3]
	}
}

// mix interpole entre deux composantes, b comptant pour num sur den, et arrondit
// au plus proche. Toutes les couleurs et les transparences dérivées d'un bloc
// passent par ici, faute de quoi la même interpolation se réécrirait six fois.
func mix(a, b uint8, num, den int) uint8 {
	// #nosec G115 -- une moyenne pondérée de deux octets reste un octet.
	return uint8(((den-num)*int(a) + num*int(b) + den/2) / den)
}

// rgb565 étend une couleur de seize bits, en répétant les bits hauts pour que
// le blanc reste blanc.
func rgb565(v int) [4]uint8 {
	r, g, b := uint8(v>>11&0x1F), uint8(v>>5&0x3F), uint8(v&0x1F)
	return [4]uint8{r<<3 | r>>2, g<<2 | g>>4, b<<3 | b>>2, 255}
}

// explicitAlpha lit les seize transparences d'un bloc DXT3, quatre bits chacune.
func explicitAlpha(b []byte, out *[16][4]uint8) {
	for i := range 16 {
		v := b[i/2] >> (4 * (i % 2)) & 0xF
		out[i][3] = v<<4 | v
	}
}

// interpolatedAlpha lit la transparence d'un bloc DXT5 : deux extrêmes et un
// indice de trois bits par pixel, sur six octets.
//
// Comme pour les couleurs, l'ordre des extrêmes change la table : huit valeurs
// réparties entre les deux, ou six plus l'opaque et le transparent francs.
func interpolatedAlpha(b []byte, out *[16][4]uint8) {
	var a [8]uint8
	a[0], a[1] = b[0], b[1]
	if a[0] > a[1] {
		for i := 1; i < 7; i++ {
			a[i+1] = mix(a[0], a[1], i, 7)
		}
	} else {
		for i := 1; i < 5; i++ {
			a[i+1] = mix(a[0], a[1], i, 5)
		}
		a[6], a[7] = 0, 255
	}

	bits := uint64(b[2]) | uint64(b[3])<<8 | uint64(b[4])<<16 |
		uint64(b[5])<<24 | uint64(b[6])<<32 | uint64(b[7])<<40
	for i := range 16 {
		out[i][3] = a[bits>>(3*i)&7]
	}
}

// fromJPEG étend un niveau JPEG d'un BLP1.
//
// L'en-tête JPEG est commun à tous les niveaux et rangé une fois pour toutes
// après celui du BLP : un niveau seul n'est pas un fichier décodable, il faut
// le recoller derrière. Les couleurs en sortent rangées bleu, vert, rouge.
func fromJPEG(raw []byte, at int, level []byte, w, h int) (*image.NRGBA, error) {
	if len(raw) < at+4 {
		return nil, errors.New("taille de l'en-tête JPEG manquante")
	}
	r := chunk.New(raw)
	n := r.U32(at)
	if r.Err() != nil {
		return nil, r.Err()
	}
	head, err := slice(raw, at+4, n)
	if err != nil {
		return nil, fmt.Errorf("en-tête JPEG : %w", err)
	}

	src, err := jpeg.Decode(bytes.NewReader(append(append([]byte{}, head...), level...)))
	if err != nil {
		return nil, fmt.Errorf("JPEG : %w", err)
	}
	if b := src.Bounds(); b.Dx() < w || b.Dy() < h {
		return nil, fmt.Errorf("JPEG de %d × %d pour une texture de %d × %d", b.Dx(), b.Dy(), w, h)
	}

	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := color.NRGBAModel.Convert(src.At(x, y)).(color.NRGBA)
			// Le jeu range ses composantes à l'envers de ce que le décodeur
			// rend : ce qu'il nomme rouge est le bleu.
			copy(img.Pix[img.PixOffset(x, y):], []uint8{c.B, c.G, c.R, 255})
		}
	}
	return img, nil
}
