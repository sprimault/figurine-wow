// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

// Package blp décode les textures du jeu.
//
// Un .blp porte la même image à plusieurs finesses ; seule la première est
// lue, les suivantes ne servant qu'à l'affichage de loin.
//
// Les deux versions du format se rencontrent : BLP2 depuis Burning Crusade,
// BLP1 sur les éditions qui remontent à Vanilla. Elles partagent l'idée — un
// en-tête, une palette, des niveaux — mais ni la disposition ni les
// compressions.
package blp

import (
	"errors"
	"fmt"
	"image"

	"github.com/sprimault/figurine-wow/internal/chunk"
)

// Decode lit la première image d'une texture.
func Decode(raw []byte) (*image.NRGBA, error) {
	if len(raw) < 4 {
		return nil, errors.New("fichier trop court")
	}
	switch string(raw[:4]) {
	case "BLP2":
		return decode2(raw)
	case "BLP1":
		return decode1(raw)
	default:
		return nil, fmt.Errorf("en-tête %q non reconnu", raw[:4])
	}
}

// Les compressions de BLP2. BLP1 n'en connaît que deux, numérotées autrement.
const (
	compressJPEG    = 0
	compressPalette = 1
	compressDXT     = 2
	compressRaw     = 3
)

// header2 est l'en-tête d'un BLP2, palette comprise : 1 172 octets, après quoi
// viennent les niveaux.
const header2 = 20 + 2*4*16 + 4*256

// decode2 lit un BLP2.
//
// Les quatre compressions se distinguent par un octet, mais l'alpha par un
// second : c'est lui qui départage DXT1, DXT3 et DXT5, qui ne font pas la même
// taille de bloc. Le confondre décale toute la lecture.
func decode2(raw []byte) (*image.NRGBA, error) {
	if len(raw) < header2 {
		return nil, errors.New("en-tête BLP2 tronqué")
	}
	r := chunk.New(raw)
	compression := r.U8(8)
	alphaSize := r.U8(9)
	alphaType := r.U8(10)
	w, h := r.U32(12), r.U32(16)
	offset, size := r.U32(20), r.U32(20+4*16)
	if r.Err() != nil {
		return nil, r.Err()
	}
	level, err := slice(raw, offset, size)
	if err != nil {
		return nil, err
	}
	if err := checkSize(w, h); err != nil {
		return nil, err
	}

	switch compression {
	case compressPalette:
		return fromPalette(level, palette(raw[header2-1024:header2]), w, h, alphaSize)
	case compressDXT:
		return fromDXT(level, w, h, alphaType)
	case compressRaw:
		return fromBGRA(level, w, h)
	case compressJPEG:
		return nil, errors.New("BLP2 en JPEG, jamais rencontré dans le jeu")
	default:
		return nil, fmt.Errorf("compression %d inconnue", compression)
	}
}

// decode1 lit un BLP1, dont l'en-tête est plus court et les compressions
// numérotées à l'envers : zéro est le JPEG, un la palette.
func decode1(raw []byte) (*image.NRGBA, error) {
	const header1 = 28 + 2*4*16
	if len(raw) < header1 {
		return nil, errors.New("en-tête BLP1 tronqué")
	}
	r := chunk.New(raw)
	compression := r.U32(4)
	alphaSize := r.U32(8)
	w, h := r.U32(12), r.U32(16)
	offset, size := r.U32(28), r.U32(28+4*16)
	if r.Err() != nil {
		return nil, r.Err()
	}
	if err := checkSize(w, h); err != nil {
		return nil, err
	}
	level, err := slice(raw, offset, size)
	if err != nil {
		return nil, err
	}

	switch compression {
	case compressJPEG:
		return fromJPEG(raw, header1, level, w, h)
	case compressPalette:
		if len(raw) < header1+1024 {
			return nil, errors.New("palette BLP1 tronquée")
		}
		return fromPalette(level, palette(raw[header1:header1+1024]), w, h, alphaSize)
	default:
		return nil, fmt.Errorf("compression %d inconnue", compression)
	}
}

// maxSide borne le côté d'une texture. Le jeu n'en publie pas au-delà de 1024,
// et la borne protège l'allocation d'un en-tête abîmé.
const maxSide = 1 << 14

// checkSize refuse une taille qui ne peut pas être celle d'une texture.
func checkSize(w, h int) error {
	if w <= 0 || h <= 0 || w > maxSide || h > maxSide {
		return fmt.Errorf("taille %d × %d hors bornes", w, h)
	}
	return nil
}

// slice découpe un niveau, en refusant ce qui déborde du fichier.
func slice(raw []byte, offset, size int) ([]byte, error) {
	if offset < 0 || size < 0 || offset+size > len(raw) || offset+size < 0 {
		return nil, fmt.Errorf("niveau hors du fichier : %d octets à %d", size, offset)
	}
	if size == 0 {
		return nil, errors.New("premier niveau vide")
	}
	return raw[offset : offset+size], nil
}

// palette lit les 256 couleurs, rangées bleu, vert, rouge et un octet inutilisé.
func palette(raw []byte) [256][3]uint8 {
	var p [256][3]uint8
	for i := range p {
		p[i] = [3]uint8{raw[4*i+2], raw[4*i+1], raw[4*i]}
	}
	return p
}

// fromPalette étend une image à indices, dont l'alpha suit les indices au lieu
// de les accompagner : un plan entier, à raison de alphaSize bits par pixel.
func fromPalette(level []byte, p [256][3]uint8, w, h, alphaSize int) (*image.NRGBA, error) {
	n := w * h
	if len(level) < n {
		return nil, fmt.Errorf("%d indices pour %d pixels", len(level), n)
	}
	alpha := level[n:]
	if need := (n*alphaSize + 7) / 8; len(alpha) < need {
		return nil, fmt.Errorf("%d octets d'alpha, %d attendus", len(alpha), need)
	}

	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := range n {
		c := p[level[i]]
		a := uint8(255)
		switch alphaSize {
		case 1:
			a = 255 * (alpha[i/8] >> (i % 8) & 1)
		case 4:
			v := alpha[i/2] >> (4 * (i % 2)) & 0xF
			a = v<<4 | v
		case 8:
			a = alpha[i]
		}
		copy(img.Pix[4*i:], []uint8{c[0], c[1], c[2], a})
	}
	return img, nil
}

// fromBGRA étend une image sans compression, rangée bleu, vert, rouge, alpha.
func fromBGRA(level []byte, w, h int) (*image.NRGBA, error) {
	if len(level) < 4*w*h {
		return nil, fmt.Errorf("%d octets pour %d pixels", len(level), w*h)
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := range w * h {
		copy(img.Pix[4*i:], []uint8{level[4*i+2], level[4*i+1], level[4*i], level[4*i+3]})
	}
	return img, nil
}
