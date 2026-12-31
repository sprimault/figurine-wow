// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

package m2

import (
	"encoding/binary"
	"math"
	"testing"
)

// testSection décrit une section du .skin d'essai : son geoset, le rang de
// texture que porte son lot de dessin, et ses triangles.
type testSection struct {
	geoset int
	combo  int
	// material désigne un des deux matériaux que body écrit : 0 est
	// opaque, 1 découpe la surface sur l'alpha de son image.
	material  int
	triangles [][3]int
}

// testModel décrit un modèle d'essai. Seul ce dont la lecture a besoin y
// figure : la pose et le squelette ont leur propre fabrique.
type testModel struct {
	vertices [][2]float64 // les coordonnées de texture, la position suit l'indice
	textures []Texture
	lookup   []int
	sections []testSection
	noTXID   bool
}

// skinID est l'identifiant que le M2 d'essai donne à son .skin.
const skinID = 7

// put écrit un couple nombre/décalage dans un en-tête.
func put(head []byte, at, count, offset int) {
	binary.LittleEndian.PutUint32(head[at:], uint32(count))
	binary.LittleEndian.PutUint32(head[at+4:], uint32(offset))
}

// f32 écrit un flottant sur quatre octets.
func f32(b []byte, v float64) {
	binary.LittleEndian.PutUint32(b, math.Float32bits(float32(v)))
}

// wrap enveloppe un contenu dans un bloc étiqueté.
func wrap(tag string, data []byte) []byte {
	out := append([]byte(tag), make([]byte, 4)...)
	binary.LittleEndian.PutUint32(out[4:], uint32(len(data)))
	return append(out, data...)
}

// body assemble le corps MD20 d'un modèle d'essai.
//
// L'en-tête fait 0x100 octets, et les tableaux viennent à la suite : chacun
// s'ajoute au bout et son décalage se note dans l'en-tête, ce qui évite de
// tenir une carte des emplacements à la main.
func body(m testModel) []byte {
	head := make([]byte, 0x100)
	copy(head, "MD20")
	out := head

	vertices := make([]byte, vertexSize*len(m.vertices))
	for i, uv := range m.vertices {
		p := i * vertexSize
		f32(vertices[p:], float64(i)) // une position qui dit son indice
		vertices[p+12] = 255          // un os porte le sommet en entier
		// Une normale hors de l'intervalle d'une vraie, qui est unitaire :
		// lue au mauvais décalage, elle se confondrait avec la position ou
		// les coordonnées de texture sans que rien ne le signale.
		for k := range 3 {
			f32(vertices[p+20+4*k:], float64(100*(k+1)+i))
		}
		f32(vertices[p+32:], uv[0])
		f32(vertices[p+36:], uv[1])
	}
	put(out, 0x3C, len(m.vertices), len(out))
	out = append(out, vertices...)

	textures := make([]byte, textureSize*len(m.textures))
	for i, t := range m.textures {
		binary.LittleEndian.PutUint32(textures[i*textureSize:], uint32(t.Kind))
	}
	put(out, 0x50, len(m.textures), len(out))
	out = append(out, textures...)

	// Une transparence unique, à la place qu'elle occupe vraiment. Elle n'est
	// lue nulle part : elle est là pour que viser 0x58 au lieu de 0x80 rende
	// une table d'un seul élément, comme sur un vrai modèle, au lieu de ne rien
	// rendre du tout. Sans elle, la fabrique reproduirait le malentendu qu'on
	// veut justement prendre en défaut.
	put(out, 0x58, 1, len(out))
	out = append(out, 0, 0)

	lookup := make([]byte, 2*len(m.lookup))
	for i, v := range m.lookup {
		binary.LittleEndian.PutUint16(lookup[2*i:], uint16(v))
	}
	put(out, 0x80, len(m.lookup), len(out))
	out = append(out, lookup...)

	// Deux matériaux, l'un opaque et l'autre à découpe. Tous deux sont en
	// deçà du premier mode additif, donc aucune section ne passe pour un
	// halo ; c'est l'alpha qui les sépare, pas la matière.
	put(out, 0x70, 2, len(out))
	out = append(out, 0, 0, 0, 0, 0, 0, 1, 0)
	return out
}

// skin assemble le .skin d'un modèle d'essai.
func skin(m testModel) []byte {
	head := make([]byte, 48)
	copy(head, "SKIN")
	out := head

	// La table de correspondance est l'identité : un triangle nomme son
	// sommet directement.
	lookup := make([]byte, 2*len(m.vertices))
	for i := range m.vertices {
		binary.LittleEndian.PutUint16(lookup[2*i:], uint16(i))
	}
	put(out, 0x04, len(m.vertices), len(out))
	out = append(out, lookup...)

	var indices []byte
	starts := make([]int, len(m.sections))
	for i, s := range m.sections {
		starts[i] = len(indices) / 2
		for _, t := range s.triangles {
			for _, v := range t {
				indices = binary.LittleEndian.AppendUint16(indices, uint16(v))
			}
		}
	}
	put(out, 0x0C, len(indices)/2, len(out))
	out = append(out, indices...)

	sections := make([]byte, sectionSize*len(m.sections))
	for i, s := range m.sections {
		o := i * sectionSize
		binary.LittleEndian.PutUint16(sections[o:], uint16(s.geoset))
		binary.LittleEndian.PutUint16(sections[o+8:], uint16(starts[i]))
		binary.LittleEndian.PutUint16(sections[o+10:], uint16(3*len(s.triangles)))
	}
	put(out, 0x1C, len(m.sections), len(out))
	out = append(out, sections...)

	batches := make([]byte, batchSize*len(m.sections))
	for i, s := range m.sections {
		o := i * batchSize
		binary.LittleEndian.PutUint16(batches[o+4:], uint16(i))
		binary.LittleEndian.PutUint16(batches[o+10:], uint16(s.material))
		binary.LittleEndian.PutUint16(batches[o+0x10:], uint16(s.combo))
	}
	put(out, 0x24, len(m.sections), len(out))
	return append(out, batches...)
}

// build assemble le fichier M2 d'essai et le chargeur qui sert son .skin.
func build(m testModel) ([]byte, Loader) {
	raw := wrap("MD21", body(m))
	if !m.noTXID {
		ids := make([]byte, 4*len(m.textures))
		for i, t := range m.textures {
			binary.LittleEndian.PutUint32(ids[4*i:], uint32(t.FileID))
		}
		raw = append(raw, wrap("TXID", ids)...)
	}
	raw = append(raw, wrap("SFID", binary.LittleEndian.AppendUint32(nil, skinID))...)

	data := skin(m)
	return raw, func(id int) ([]byte, error) {
		if id != skinID {
			t := "fichier inattendu"
			return nil, &loadError{t}
		}
		return data, nil
	}
}

// loadError est l'échec d'un chargeur d'essai.
type loadError struct{ msg string }

// Error rend le message.
func (e *loadError) Error() string { return e.msg }

// dressed est un modèle d'essai à deux sections : une peau de personnage, que
// le contexte doit fournir, et une pièce dont le modèle porte lui-même l'image.
func dressed() testModel {
	return testModel{
		vertices: [][2]float64{{0, 0}, {1, 0}, {0, 1}, {0.25, 0.75}},
		textures: []Texture{{Kind: TextureSkin}, {Kind: TextureFile, FileID: 4242}},
		lookup:   []int{1, 0},
		sections: []testSection{
			{geoset: 0, combo: 1, triangles: [][3]int{{0, 1, 2}}},
			{geoset: 701, combo: 0, triangles: [][3]int{{1, 2, 3}}},
		},
	}
}

// TestReadsTextureCoordinates vérifie que les coordonnées de texture se lisent
// à leur place. Elles suivent la normale, et non les os : les prendre douze
// octets trop tôt rendrait la normale, qui ressemble assez à un couple de
// coordonnées pour ne pas se voir.
func TestReadsTextureCoordinates(t *testing.T) {
	raw, load := build(dressed())
	m, err := parse(raw, load)
	if err != nil {
		t.Fatalf("parse : %v", err)
	}
	for i, v := range m.Vertices {
		if want := dressed().vertices[i]; v.UV != want {
			t.Errorf("sommet %d : UV = %v, attendu %v", i, v.UV, want)
		}
	}
}

// TestReadsVertexNormals vérifie que la normale se lit à sa place, entre les
// os et les coordonnées de texture. C'est elle qui donne sa rondeur à la
// figurine : prise au mauvais décalage, elle rendrait la position ou les
// coordonnées, et la courbure suivrait n'importe quoi sans qu'une lecture
// échoue nulle part.
func TestReadsVertexNormals(t *testing.T) {
	raw, load := build(dressed())
	m, err := parse(raw, load)
	if err != nil {
		t.Fatalf("parse : %v", err)
	}
	for i, v := range m.Vertices {
		want := Vec3{float64(100 + i), float64(200 + i), float64(300 + i)}
		if v.Normal != want {
			t.Errorf("sommet %d : normale %v, attendu %v", i, v.Normal, want)
		}
	}
}

// TestSectionFindsItsTexture vérifie le chemin complet d'une section à son
// image : le lot de dessin donne un rang dans la table de correspondance, qui
// donne un rang dans la table des textures. La table d'essai inverse les deux
// entrées pour qu'un court-circuit se voie.
func TestSectionFindsItsTexture(t *testing.T) {
	raw, load := build(dressed())
	m, err := parse(raw, load)
	if err != nil {
		t.Fatalf("parse : %v", err)
	}
	if len(m.Sections) != 2 {
		t.Fatalf("%d sections, attendu 2", len(m.Sections))
	}
	if got := m.Sections[0].Texture; got != 0 {
		t.Errorf("section 0 : texture %d, attendu 0", got)
	}
	if got := m.Sections[1].Texture; got != 1 {
		t.Errorf("section 1 : texture %d, attendu 1", got)
	}
}

// TestTextureKindAndFile vérifie que le type vient du corps du modèle et
// l'identifiant du bloc qui l'accompagne, les deux tables étant parallèles.
func TestTextureKindAndFile(t *testing.T) {
	raw, load := build(dressed())
	m, err := parse(raw, load)
	if err != nil {
		t.Fatalf("parse : %v", err)
	}
	if len(m.Textures) != 2 {
		t.Fatalf("%d textures, attendu 2", len(m.Textures))
	}
	if m.Textures[0].Kind != TextureSkin || m.Textures[0].FileID != 0 {
		t.Errorf("texture 0 = %+v, attendu une peau sans fichier", m.Textures[0])
	}
	if m.Textures[1].Kind != TextureFile || m.Textures[1].FileID != 4242 {
		t.Errorf("texture 1 = %+v, attendu le fichier 4242", m.Textures[1])
	}
}

// TestModelWithoutFileIDs garde le cas des modèles anciens : sans le bloc des
// identifiants, les types se lisent quand même et les sections gardent leur
// texture. L'image, elle, reste introuvable, et c'est dit là où il faut.
func TestModelWithoutFileIDs(t *testing.T) {
	m := dressed()
	m.noTXID = true
	raw, load := build(m)
	got, err := parse(raw, load)
	if err != nil {
		t.Fatalf("parse : %v", err)
	}
	if got.Textures[1].Kind != TextureFile {
		t.Errorf("type = %d, attendu celui d'un fichier", got.Textures[1].Kind)
	}
	if got.Textures[1].FileID != 0 {
		t.Errorf("identifiant = %d, attendu nul", got.Textures[1].FileID)
	}
	if got.Sections[1].Texture != 1 {
		t.Errorf("section 1 : texture %d, attendu 1", got.Sections[1].Texture)
	}
}

// TestSectionWithoutTexture vérifie qu'une section dont le rang sort de la
// table n'emprunte pas la texture d'une autre. Un rang hors bornes vient d'un
// modèle qu'on lit de travers, et peindre alors la première image venue ferait
// passer le défaut pour un choix.
func TestSectionWithoutTexture(t *testing.T) {
	m := dressed()
	m.sections[1].combo = 9
	raw, load := build(m)
	got, err := parse(raw, load)
	if err != nil {
		t.Fatalf("parse : %v", err)
	}
	if got.Sections[1].Texture != -1 {
		t.Errorf("texture = %d, attendu -1", got.Sections[1].Texture)
	}
}

// TestLookupOutsideTextures garde l'autre bord : la table de correspondance
// désigne une texture qui n'existe pas. Elle doit être écartée, faute de quoi
// l'habillage lirait au-delà de la table.
func TestLookupOutsideTextures(t *testing.T) {
	m := dressed()
	m.lookup = []int{5, 0}
	raw, load := build(m)
	got, err := parse(raw, load)
	if err != nil {
		t.Fatalf("parse : %v", err)
	}
	// Le rang hors bornes est le premier de la table, et c'est la seconde
	// section qui le vise.
	if got.Sections[1].Texture != -1 {
		t.Errorf("texture = %d, attendu -1", got.Sections[1].Texture)
	}
	if got.Sections[0].Texture != 0 {
		t.Errorf("l'autre section a perdu sa texture : %d", got.Sections[0].Texture)
	}
}

// TestTextureTableOutsideBody vérifie qu'une table annoncée au-delà du fichier
// est refusée au lieu d'être lue.
func TestTextureTableOutsideBody(t *testing.T) {
	m := dressed()
	raw, load := build(m)
	// Le corps commence après l'étiquette et la taille du bloc.
	put(raw[8:], 0x50, 400, 0x1000)
	if _, err := parse(raw, load); err == nil {
		t.Error("une table hors du corps a été acceptée")
	}
}

// TestSectionBlendDecidesTheCutout vérifie qu'une section reprend le mode de
// fusion de son lot. C'est lui qui dit si l'alpha de l'image taille la surface
// ou n'est qu'un canal de plus, et confondre les deux troue l'équipement.
func TestSectionBlendDecidesTheCutout(t *testing.T) {
	d := dressed()
	d.sections[0].material = 0
	d.sections[1].material = 1
	raw, load := build(d)
	model, err := parse(raw, load)
	if err != nil {
		t.Fatalf("parse : %v", err)
	}
	if !model.Sections[0].Opaque {
		t.Error("la section du matériau opaque se découpe sur son alpha")
	}
	if model.Sections[1].Opaque {
		t.Error("la section du matériau à découpe passe pour opaque")
	}
}
