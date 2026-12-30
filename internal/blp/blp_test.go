// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

package blp

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"testing"
)

// grey est une palette dont l'indice i vaut le gris i, ce qui rend les
// vérifications lisibles : l'indice écrit se relit comme couleur.
func grey() []byte {
	p := make([]byte, 1024)
	for i := range 256 {
		p[4*i], p[4*i+1], p[4*i+2] = uint8(i), uint8(i), uint8(i)
	}
	return p
}

// blp2 assemble un BLP2 d'un seul niveau.
func blp2(compression, alphaSize, alphaType, w, h int, pal, level []byte) []byte {
	raw := make([]byte, header2)
	copy(raw, "BLP2")
	binary.LittleEndian.PutUint32(raw[4:], 1)
	raw[8], raw[9], raw[10] = uint8(compression), uint8(alphaSize), uint8(alphaType)
	binary.LittleEndian.PutUint32(raw[12:], uint32(w))
	binary.LittleEndian.PutUint32(raw[16:], uint32(h))
	binary.LittleEndian.PutUint32(raw[20:], uint32(header2))
	binary.LittleEndian.PutUint32(raw[20+4*16:], uint32(len(level)))
	if pal != nil {
		copy(raw[header2-1024:], pal)
	}
	return append(raw, level...)
}

// blp1 assemble un BLP1 d'un seul niveau. head n'est lu que pour un JPEG.
func blp1(compression, alphaSize, w, h int, pal, head, level []byte) []byte {
	const header1 = 28 + 2*4*16
	raw := make([]byte, header1)
	copy(raw, "BLP1")
	binary.LittleEndian.PutUint32(raw[4:], uint32(compression))
	binary.LittleEndian.PutUint32(raw[8:], uint32(alphaSize))
	binary.LittleEndian.PutUint32(raw[12:], uint32(w))
	binary.LittleEndian.PutUint32(raw[16:], uint32(h))

	var tail []byte
	switch {
	case pal != nil:
		tail = append(tail, pal...)
	default:
		tail = binary.LittleEndian.AppendUint32(tail, uint32(len(head)))
		tail = append(tail, head...)
	}
	binary.LittleEndian.PutUint32(raw[28:], uint32(header1+len(tail)))
	binary.LittleEndian.PutUint32(raw[28+4*16:], uint32(len(level)))
	return append(append(raw, tail...), level...)
}

// at rend la couleur d'un pixel sous une forme comparable.
func at(img *image.NRGBA, x, y int) color.NRGBA {
	return img.NRGBAAt(x, y)
}

// want compare un pixel à la couleur attendue.
func want(t *testing.T, img *image.NRGBA, x, y int, c color.NRGBA) {
	t.Helper()
	if got := at(img, x, y); got != c {
		t.Errorf("pixel (%d,%d) = %v, attendu %v", x, y, got, c)
	}
}

// TestPalette vérifie qu'une image à indices retrouve ses couleurs, et que
// l'absence de plan d'alpha rend l'image opaque.
func TestPalette(t *testing.T) {
	img, err := Decode(blp2(compressPalette, 0, 0, 2, 2, grey(), []byte{0, 64, 128, 255}))
	if err != nil {
		t.Fatalf("Decode : %v", err)
	}
	if b := img.Bounds(); b.Dx() != 2 || b.Dy() != 2 {
		t.Fatalf("taille %v, attendu 2 × 2", b)
	}
	want(t, img, 0, 0, color.NRGBA{0, 0, 0, 255})
	want(t, img, 1, 0, color.NRGBA{64, 64, 64, 255})
	want(t, img, 0, 1, color.NRGBA{128, 128, 128, 255})
	want(t, img, 1, 1, color.NRGBA{255, 255, 255, 255})
}

// TestPaletteOrder vérifie que les composantes de la palette sont relues dans
// l'ordre du jeu, bleu d'abord. Une palette grise ne le dirait pas.
func TestPaletteOrder(t *testing.T) {
	pal := make([]byte, 1024)
	pal[0], pal[1], pal[2] = 200, 20, 10 // bleu, vert, rouge
	img, err := Decode(blp2(compressPalette, 0, 0, 1, 1, pal, []byte{0}))
	if err != nil {
		t.Fatalf("Decode : %v", err)
	}
	want(t, img, 0, 0, color.NRGBA{10, 20, 200, 255})
}

// TestPaletteAlpha vérifie les trois finesses de transparence, qui ne sont pas
// rangées avec les indices mais à la suite, en un plan séparé.
func TestPaletteAlpha(t *testing.T) {
	cases := []struct {
		size  int
		plane []byte
		want  [2]uint8
	}{
		{8, []byte{0x00, 0xFF}, [2]uint8{0, 255}},
		{4, []byte{0xF0}, [2]uint8{0, 255}},
		{1, []byte{0x02}, [2]uint8{0, 255}},
	}
	for _, c := range cases {
		raw := blp2(compressPalette, c.size, 0, 2, 1, grey(), append([]byte{100, 100}, c.plane...))
		img, err := Decode(raw)
		if err != nil {
			t.Fatalf("alpha sur %d bits : %v", c.size, err)
		}
		for x, a := range c.want {
			if got := at(img, x, 0).A; got != a {
				t.Errorf("alpha sur %d bits, pixel %d = %d, attendu %d", c.size, x, got, a)
			}
		}
	}
}

// dxtBlock assemble un bloc de couleurs, les seize indices tenant sur quatre
// octets.
func dxtBlock(c0, c1 uint16, idx [4]byte) []byte {
	b := make([]byte, 8)
	binary.LittleEndian.PutUint16(b, c0)
	binary.LittleEndian.PutUint16(b[2:], c1)
	copy(b[4:], idx[:])
	return b
}

// TestDXT1 vérifie les deux extrêmes d'un bloc et la couleur interpolée au
// tiers, qui est celle que le reste du bloc partage.
func TestDXT1(t *testing.T) {
	// Blanc et noir, puis les indices 0, 1, 2 et 3 sur la première ligne.
	img, err := Decode(blp2(compressDXT, 0, alphaDXT1, 4, 4, nil,
		dxtBlock(0xFFFF, 0x0000, [4]byte{0b11100100, 0, 0, 0})))
	if err != nil {
		t.Fatalf("Decode : %v", err)
	}
	want(t, img, 0, 0, color.NRGBA{255, 255, 255, 255})
	want(t, img, 1, 0, color.NRGBA{0, 0, 0, 255})
	want(t, img, 2, 0, color.NRGBA{170, 170, 170, 255})
	want(t, img, 3, 0, color.NRGBA{85, 85, 85, 255})
}

// TestDXT1PunchThrough vérifie le second mode d'un bloc, choisi par l'ordre des
// extrêmes : trois couleurs et un quatrième indice transparent. Le confondre
// avec le premier mode peint du noir là où il ne doit rien y avoir.
func TestDXT1PunchThrough(t *testing.T) {
	img, err := Decode(blp2(compressDXT, 0, alphaDXT1, 4, 4, nil,
		dxtBlock(0x0000, 0xFFFF, [4]byte{0b11100100, 0, 0, 0})))
	if err != nil {
		t.Fatalf("Decode : %v", err)
	}
	want(t, img, 2, 0, color.NRGBA{128, 128, 128, 255})
	want(t, img, 3, 0, color.NRGBA{0, 0, 0, 0})
}

// TestDXT1KeepsFourColoursWithAlpha vérifie que l'ordre des extrêmes ne crée
// pas de transparence en DXT3 et DXT5, où l'alpha vient d'ailleurs.
func TestDXT1KeepsFourColoursWithAlpha(t *testing.T) {
	block := append(make([]byte, 8), dxtBlock(0x0000, 0xFFFF, [4]byte{0b11000000, 0, 0, 0})...)
	copy(block, bytes.Repeat([]byte{0xFF}, 8))
	img, err := Decode(blp2(compressDXT, 0, alphaDXT3, 4, 4, nil, block))
	if err != nil {
		t.Fatalf("Decode : %v", err)
	}
	if got := at(img, 3, 0); got.A != 255 || got.R == 0 {
		t.Errorf("pixel d'indice 3 = %v, attendu une quatrième couleur opaque", got)
	}
}

// TestDXT3 vérifie la transparence explicite, quatre bits par pixel.
//
// Deux blocs et non un seul : un bloc de DXT3 fait seize octets contre huit en
// DXT1, et sur un bloc unique les deux tailles donnent les mêmes décalages. Il
// faut le second pour que le pas soit éprouvé, faute de quoi une vraie texture
// se décalerait sans qu'aucun test ne le dise.
func TestDXT3(t *testing.T) {
	first := make([]byte, 8)
	first[0] = 0xF0 // premier pixel transparent, second opaque
	copy(first[1:], bytes.Repeat([]byte{0xFF}, 7))
	first = append(first, dxtBlock(0xFFFF, 0xFFFF, [4]byte{})...)
	second := append(make([]byte, 8), dxtBlock(0x0000, 0x0000, [4]byte{})...)

	img, err := Decode(blp2(compressDXT, 0, alphaDXT3, 8, 4, nil, append(first, second...)))
	if err != nil {
		t.Fatalf("Decode : %v", err)
	}
	if a := at(img, 0, 0).A; a != 0 {
		t.Errorf("alpha du premier pixel = %d, attendu 0", a)
	}
	if a := at(img, 1, 0).A; a != 255 {
		t.Errorf("alpha du second pixel = %d, attendu 255", a)
	}
	if a := at(img, 4, 0).A; a != 0 {
		t.Errorf("alpha du second bloc = %d, attendu 0", a)
	}
}

// TestDXT5 vérifie la transparence interpolée, dont les indices tiennent sur
// trois bits et débordent donc d'un octet à l'autre.
func TestDXT5(t *testing.T) {
	block := make([]byte, 8)
	block[0], block[1] = 255, 0
	// Indices sur trois bits, du pixel 0 vers le haut : 0b010_001_000.
	block[2] = 0b0_001_000
	block = append(block, dxtBlock(0xFFFF, 0xFFFF, [4]byte{})...)

	img, err := Decode(blp2(compressDXT, 0, alphaDXT5, 4, 4, nil, block))
	if err != nil {
		t.Fatalf("Decode : %v", err)
	}
	if a := at(img, 0, 0).A; a != 255 {
		t.Errorf("alpha d'indice 0 = %d, attendu 255", a)
	}
	if a := at(img, 1, 0).A; a != 0 {
		t.Errorf("alpha d'indice 1 = %d, attendu 0", a)
	}
}

// TestDXT5SecondTable vérifie l'autre table d'alpha, choisie quand le premier
// extrême n'est pas le plus grand : six valeurs interpolées, puis le
// transparent et l'opaque francs.
func TestDXT5SecondTable(t *testing.T) {
	block := make([]byte, 8)
	block[0], block[1] = 0, 100
	block[2] = 0b00_111_110 // indices 6 et 7 sur les deux premiers pixels
	block = append(block, dxtBlock(0xFFFF, 0xFFFF, [4]byte{})...)

	img, err := Decode(blp2(compressDXT, 0, alphaDXT5, 4, 4, nil, block))
	if err != nil {
		t.Fatalf("Decode : %v", err)
	}
	if a := at(img, 0, 0).A; a != 0 {
		t.Errorf("alpha d'indice 6 = %d, attendu 0", a)
	}
	if a := at(img, 1, 0).A; a != 255 {
		t.Errorf("alpha d'indice 7 = %d, attendu 255", a)
	}
}

// TestOddSize vérifie qu'une texture dont le côté n'est pas un multiple de
// quatre se lit quand même : le dernier bloc déborde et son excédent se jette.
func TestOddSize(t *testing.T) {
	level := bytes.Repeat(dxtBlock(0xFFFF, 0xFFFF, [4]byte{}), 2)
	img, err := Decode(blp2(compressDXT, 0, alphaDXT1, 5, 3, nil, level))
	if err != nil {
		t.Fatalf("Decode : %v", err)
	}
	if b := img.Bounds(); b.Dx() != 5 || b.Dy() != 3 {
		t.Fatalf("taille %v, attendu 5 × 3", b)
	}
	want(t, img, 4, 2, color.NRGBA{255, 255, 255, 255})
}

// TestRawBGRA vérifie la lecture sans compression, composantes à l'envers.
func TestRawBGRA(t *testing.T) {
	img, err := Decode(blp2(compressRaw, 8, 0, 1, 1, nil, []byte{200, 20, 10, 128}))
	if err != nil {
		t.Fatalf("Decode : %v", err)
	}
	want(t, img, 0, 0, color.NRGBA{10, 20, 200, 128})
}

// TestBLP1Palette vérifie l'autre version du format, dont l'en-tête est plus
// court et les compressions numérotées à l'envers.
func TestBLP1Palette(t *testing.T) {
	img, err := Decode(blp1(compressPalette, 0, 2, 1, grey(), nil, []byte{32, 200}))
	if err != nil {
		t.Fatalf("Decode : %v", err)
	}
	want(t, img, 0, 0, color.NRGBA{32, 32, 32, 255})
	want(t, img, 1, 0, color.NRGBA{200, 200, 200, 255})
}

// TestBLP1JPEG vérifie le recollage de l'en-tête commun et du niveau, qui ne
// forment un fichier décodable qu'ensemble. La comparaison est large : le JPEG
// ne rend pas exactement ce qu'on lui donne.
func TestBLP1JPEG(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for i := range 64 {
		copy(src.Pix[4*i:], []uint8{10, 20, 200, 255})
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, src, nil); err != nil {
		t.Fatalf("encodage : %v", err)
	}
	// La coupure est arbitraire : c'est le recollage qui est éprouvé, pas
	// l'endroit où le jeu coupe.
	all := buf.Bytes()
	cut := len(all) / 3

	img, err := Decode(blp1(compressJPEG, 0, 8, 8, nil, all[:cut], all[cut:]))
	if err != nil {
		t.Fatalf("Decode : %v", err)
	}
	// Le jeu range ses composantes à l'envers : le bleu de la source ressort
	// en rouge.
	got := at(img, 4, 4)
	if abs(int(got.R)-200) > 12 || abs(int(got.B)-10) > 12 {
		t.Errorf("pixel = %v, attendu environ {200, 20, 10, 255}", got)
	}
}

// abs rend la valeur absolue d'un écart.
func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// TestRejects vérifie qu'un fichier abîmé est refusé, et jamais lu de travers.
// Aucun de ces cas ne doit paniquer : un .blp vient du disque de l'utilisateur,
// pas du dépôt.
func TestRejects(t *testing.T) {
	cases := map[string][]byte{
		"vide":                  nil,
		"en-tête inconnu":       []byte("PNG\x00quelques octets"),
		"BLP2 tronqué":          []byte("BLP2\x01\x00\x00\x00"),
		"BLP1 tronqué":          []byte("BLP1\x01\x00\x00\x00"),
		"compression inconnue":  blp2(9, 0, 0, 2, 2, grey(), []byte{0, 0, 0, 0}),
		"variante DXT inconnue": blp2(compressDXT, 0, 3, 4, 4, nil, make([]byte, 8)),
		"JPEG en BLP2":          blp2(compressJPEG, 0, 0, 2, 2, nil, []byte{0, 0, 0, 0}),
		"largeur nulle":         blp2(compressPalette, 0, 0, 0, 2, grey(), []byte{0}),
		"taille démesurée":      blp2(compressPalette, 0, 0, 1<<20, 2, grey(), []byte{0}),
		"niveau vide":           blp2(compressPalette, 0, 0, 2, 2, grey(), nil),
		"indices manquants":     blp2(compressPalette, 0, 0, 4, 4, grey(), []byte{0, 1, 2}),
		"alpha manquant":        blp2(compressPalette, 8, 0, 2, 1, grey(), []byte{0, 1}),
		"blocs manquants":       blp2(compressDXT, 0, alphaDXT1, 8, 8, nil, make([]byte, 8)),
		"pixels manquants":      blp2(compressRaw, 8, 0, 4, 4, nil, make([]byte, 16)),
		"JPEG illisible":        blp1(compressJPEG, 0, 2, 2, nil, []byte{0xFF, 0xD8}, []byte{0, 1}),
	}
	for name, raw := range cases {
		if _, err := Decode(raw); err == nil {
			t.Errorf("%s : accepté", name)
		}
	}
}

// TestLevelOutsideFile vérifie qu'un décalage de niveau pointant au-delà du
// fichier est refusé. Le cas se construit à la main : blp2 place toujours le
// niveau à la bonne place.
func TestLevelOutsideFile(t *testing.T) {
	raw := blp2(compressPalette, 0, 0, 2, 2, grey(), []byte{0, 0, 0, 0})
	binary.LittleEndian.PutUint32(raw[20:], uint32(len(raw)+100))
	if _, err := Decode(raw); err == nil {
		t.Error("un niveau hors du fichier a été accepté")
	}
}
