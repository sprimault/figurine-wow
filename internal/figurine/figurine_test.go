// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

package figurine

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/sprimault/figurine-wow/internal/blizzard"
	"github.com/sprimault/figurine-wow/internal/gamedata"
	"github.com/sprimault/figurine-wow/internal/m2"
	"github.com/sprimault/figurine-wow/internal/skin"
)

// Fabrique de fichiers M2 : chaque section est un triangle posé à la hauteur
// de son numéro, ce qui permet de la reconnaître dans la figurine assemblée.

// Fichiers de squelette d'essai : les deux formes du squelette dérivé, et un
// squelette qui n'a pas l'animation du repos debout.
const (
	derivedSkel   = 3001
	parentSkel    = 3002
	animFile      = 3003
	standlessSkel = 3004
)

// Identifiants d'animation, tels qu'internal/m2 les cherche.
const (
	animStand      = 0
	animHandClosed = 15
)

// testBone décrit un os, tourné ou non.
type testBone struct {
	key, parent int
	crc         uint32
	pivot       m2.Vec3
	rotation    *[4]float64
}

// testSection décrit une section d'un triangle.
type testSection struct {
	geoset, blend, bone int
	at                  m2.Vec3
	// kind est la nature de la texture que la section réclame. Zéro désigne
	// une image que le modèle porterait lui-même, et comme aucun modèle
	// d'essai n'en a, une section à zéro sort sans couleur.
	kind int
	// normals donne la direction de surface de chacun des trois sommets.
	// Laissée à zéro, la section reste une facette plate : seule celle qui
	// éprouve la courbure a besoin de les poser.
	normals [3]m2.Vec3
}

// put écrit des valeurs petit-boutistes à une position.
func put(b []byte, at int, v ...any) {
	var w bytes.Buffer
	for _, x := range v {
		binary.Write(&w, binary.LittleEndian, x)
	}
	copy(b[at:], w.Bytes())
}

// f32 convertit vers la précision du format.
func f32(v m2.Vec3) [3]float32 { return [3]float32{float32(v[0]), float32(v[1]), float32(v[2])} }

// block est un bloc de fichier dont les décalages partent du début.
type block struct{ b []byte }

// place ajoute un tableau et inscrit son couple nombre/décalage en header, sauf
// si header est négatif.
func (k *block) place(header int, count int, data []byte) int {
	at := len(k.b)
	k.b = append(k.b, data...)
	if header >= 0 {
		put(k.b, header, uint32(count), uint32(at))
	}
	return at
}

// chunk emballe des données sous une étiquette.
func chunk(tag string, data []byte) []byte {
	out := append([]byte(tag), 0, 0, 0, 0)
	binary.LittleEndian.PutUint32(out[4:], uint32(len(data)))
	return append(out, data...)
}

// u32s encode une suite d'entiers.
func u32s(v ...uint32) []byte {
	var w bytes.Buffer
	binary.Write(&w, binary.LittleEndian, v)
	return w.Bytes()
}

// bonesInto écrit les os et leurs pistes de rotation. Les clés vont dans keys,
// qui est un autre bloc quand l'animation vit dans un fichier .anim.
func bonesInto(k *block, header int, bones []testBone, keys *block) {
	records := make([]byte, 88*len(bones))
	for i, bone := range bones {
		r := records[88*i:]
		put(r, 0, int32(bone.key), uint32(0), int16(bone.parent), uint16(0), bone.crc)
		for _, track := range []int{16, 36, 56} {
			put(r, track, uint16(0), int16(-1))
		}
		if q := bone.rotation; q != nil {
			value := make([]byte, 8)
			for c, x := range q {
				binary.LittleEndian.PutUint16(value[2*c:], uint16(math.Round(x*32767)+32767))
			}
			times := k.place(-1, 0, u32s(1, uint32(keys.place(-1, 0, u32s(0)))))
			values := k.place(-1, 0, u32s(1, uint32(keys.place(-1, 0, value))))
			put(r, 36+4, uint32(1), uint32(times), uint32(1), uint32(values))
		}
		put(r, 76, f32(bone.pivot))
	}
	k.place(header, len(bones), records)
}

// sequences écrit les séquences demandées, dans l'ordre.
func sequences(flags uint32, ids ...uint32) []byte {
	b := make([]byte, 64*len(ids))
	for i, id := range ids {
		put(b, 64*i, uint16(id))
		put(b, 64*i+12, flags)
	}
	return b
}

// attachmentsInto écrit les points d'attache.
func attachmentsInto(k *block, header int, list []m2.Attachment) {
	b := make([]byte, 40*len(list))
	for i, a := range list {
		put(b, 40*i, uint32(a.ID), uint16(a.Bone), uint16(0), f32(a.Pos))
	}
	k.place(header, len(list), b)
}

// model fabrique un modèle et son .skin, plus un .skel si skel est non nul.
func model(files map[int][]byte, id, skel int, bones []testBone, attachments []m2.Attachment, sections []testSection) {
	root := skel
	k := &block{b: make([]byte, 0x130)}
	copy(k.b, "MD20")
	vertices := make([]byte, 0, 48*3*len(sections))
	materials := []byte{}
	s := &block{b: make([]byte, 64)}
	copy(s.b, "SKIN")
	var indices []uint16
	recs, batches := []byte{}, []byte{}
	textures, lookup := []byte{}, []byte{}
	for i, sec := range sections {
		for c := range 3 {
			v := make([]byte, 48)
			p := sec.at
			// Sommets 1 et 2 décalés, l'un sur x, l'autre sur y.
			if c > 0 {
				p[c-1] += 0.1
			}
			put(v, 0, f32(p), [4]uint8{255}, [4]uint8{uint8(sec.bone)}, f32(sec.normals[c]))
			vertices = append(vertices, v...)
			indices = append(indices, uint16(len(indices)))
		}
		rec := make([]byte, 48)
		put(rec, 0, uint16(sec.geoset), uint16(0), uint16(3*i), uint16(3), uint16(3*i), uint16(3))
		recs = append(recs, rec...)
		batch := make([]byte, 24)
		put(batch, 4, uint16(i))
		put(batch, 10, uint16(i))
		put(batch, 0x10, uint16(i))
		batches = append(batches, batch...)
		m := make([]byte, 4)
		put(m, 2, uint16(sec.blend))
		materials = append(materials, m...)
		// Une texture et un rang de correspondance par section, dans le même
		// ordre : aucun modèle d'essai n'en partage, et l'identité se relit.
		tex := make([]byte, 16)
		put(tex, 0, uint32(sec.kind))
		textures = append(textures, tex...)
		l := make([]byte, 2)
		put(l, 0, uint16(i))
		lookup = append(lookup, l...)
	}
	k.place(0x3C, 3*len(sections), vertices)
	k.place(0x50, len(sections), textures)
	// Une transparence unique à 0x58, la place qu'elle occupe vraiment, pour
	// que la correspondance reste à 0x80 comme dans un fichier du jeu.
	k.place(0x58, 1, []byte{0, 0})
	k.place(0x80, len(sections), lookup)
	k.place(0x70, len(sections), materials)
	chunks := []byte{}
	if skel == 0 {
		k.place(0x1C, 2, sequences(0x20, animStand, animHandClosed))
		bonesInto(k, 0x2C, bones, k)
		attachmentsInto(k, 0xF0, attachments)
	} else {
		seq := &block{b: make([]byte, 32)}
		bone := &block{b: make([]byte, 16)}
		keys := bone
		switch skel {
		case derivedSkel:
			// Le squelette dérivé n'a que son parent ; l'animation du parent
			// est dans un fichier à part.
			files[skel] = chunk("SKPD", append(make([]byte, 8), u32s(parentSkel, 0)...))
			skel = parentSkel
			keys = &block{}
			seq.place(8, 2, sequences(0, animStand, animHandClosed))
		case standlessSkel:
			seq.place(8, 1, sequences(0x20, animHandClosed))
		default:
			seq.place(8, 2, sequences(0x20, animStand, animHandClosed))
		}
		bonesInto(bone, 0, bones, keys)
		att := &block{b: make([]byte, 16)}
		attachmentsInto(att, 0, attachments)
		files[skel] = append(append(chunk("SKS1", seq.b), chunk("SKB1", bone.b)...), chunk("SKA1", att.b)...)
		chunks = chunk("SKID", u32s(uint32(root)))
		if keys != bone {
			// Les deux animations vivent dans le même .anim : seul l'endroit
			// où les clés sont lues distingue cette forme de squelette.
			files[skel] = append(files[skel], chunk("AFID", u32s(animStand, animFile, animHandClosed, animFile))...)
			files[animFile] = chunk("AFSB", keys.b)
		}
	}
	var raw bytes.Buffer
	binary.Write(&raw, binary.LittleEndian, indices)
	s.place(0x04, len(indices), raw.Bytes())
	s.place(0x0C, len(indices), raw.Bytes())
	s.place(0x1C, len(sections), recs)
	s.place(0x24, len(sections), batches)
	files[id] = append(append(chunk("MD21", k.b), chunks...), chunk("SFID", u32s(uint32(id+1)))...)
	files[id+1] = s.b
}

// itemHeader reprend les colonnes lues dans ItemDisplayInfo.
const itemHeader = "ID,ModelResourcesID_0,ModelResourcesID_1," +
	"ModelMaterialResourcesID_0,ModelMaterialResourcesID_1," +
	"GeosetGroup_0,GeosetGroup_1,GeosetGroup_2,GeosetGroup_3,GeosetGroup_4,GeosetGroup_5," +
	"AttachmentGeosetGroup_0,AttachmentGeosetGroup_1,AttachmentGeosetGroup_2,AttachmentGeosetGroup_3,AttachmentGeosetGroup_4,AttachmentGeosetGroup_5," +
	"HelmetGeosetVis_0,HelmetGeosetVis_1\n"

// Un orc masculin : race 2, modèle 3, options 19 (visage) et 20 (coiffure).
var tables = map[string]string{
	// La race 96 partage le corps de la race 2 mais a son propre ChrModel, sans
	// repli déclaré : c'est la forme qu'une édition prend quand elle ajoute une
	// race, et celle qui laisse ses objets sans modèle.
	"ChrRaceXChrModel": "ID,ChrRacesID,ChrModelID,Sex\n3,2,3,0\n4,2,4,1\n5,96,5,0\n",
	"ChrModel": "ID,DisplayID,ModelFallbackChrModelID,HelmVisFallbackChrModelID,CharComponentTextureLayoutID\n" +
		"3,51894,0,0,7\n4,51895,0,0,7\n5,51894,0,0,7\n",
	// Le familier d'essai : l'échelle 2 de l'affichage est un leurre, seules
	// comptent celles du modèle, 1,5 × (0 valant 1).
	"CreatureDisplayInfo": "ID,ModelID,CreatureModelScale," +
		"TextureVariationFileDataID_0,TextureVariationFileDataID_1,TextureVariationFileDataID_2\n" +
		"51894,6838,1,0,0,0\n60000,6900,2,9100,0,0\n",
	"CreatureModelData":      "ID,FileDataID,ModelScale,TamedPetBaseScale\n6838,1000,1,1\n6900,3100,1.5,0\n",
	"ChrCustomizationOption": "Name_lang,ID,ChrModelID\n\"Face, jaw\",19,3\nHair,20,3\nHair,90,4\n",
	"ChrCustomizationElement": "ID,ChrCustomizationChoiceID,RelatedChrCustomizationChoiceID," +
		"ChrCustomizationGeosetID,ChrCustomizationSkinnedModelID,ChrCustomizationCondModelID,ChrCustomizationMaterialID\n" +
		"1,400,0,80,0,0,0\n2,401,0,81,0,0,0\n3,402,0,82,0,0,0\n4,900,0,83,0,0,0\n" +
		// Deux matières : la carnation, posée sur toute la toile, et un
		// visage qui ne vise qu'une région.
		"5,400,0,0,0,0,7000\n6,402,0,0,0,0,7001\n",
	"ChrCustomizationGeoset": "ID,GeosetType,GeosetID\n80,0,5\n81,0,6\n82,1,3\n83,1,4\n",
	"ItemModifiedAppearance": "ID,ItemID,ItemAppearanceModifierID,ItemAppearanceID\n1,10,0,100\n2,11,0,101\n3,11,3,102\n4,12,0,103\n5,13,0,104\n6,14,0,105\n7,15,0,106\n8,16,0,107\n9,17,0,108\n10,18,0,109\n11,19,0,110\n12,20,0,111\n",
	"ItemAppearance":         "ID,ItemDisplayInfoID\n100,500\n101,501\n102,502\n103,503\n104,504\n105,505\n106,506\n107,507\n108,508\n109,509\n110,510\n111,511\n",
	// Les épaulières portent la ressource de texture 90, l'épée la 91 — dont
	// une seule mène à un fichier, pour que les deux cas se distinguent.
	"ItemDisplayInfo": itemHeader +
		"500,70,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,246,307\n" + // casque
		"501,0,0,0,0,1,0,0,0,0,0,0,0,0,0,0,0,0,0\n" +
		"502,0,0,0,0,2,0,1,0,0,0,0,0,0,0,0,0,0,0\n" + // robe, variante 3
		"503,71,71,90,90,0,0,0,0,0,0,0,0,0,0,0,0,0,0\n" + // épaulières
		"504,72,0,91,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0\n" + // épée
		"505,73,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0\n" + // bouclier
		"506,74,0,0,0,2,0,0,0,0,0,1,0,0,0,0,0,0,0\n" + // ceinture épousant le corps
		"507,75,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0\n" + // cape
		"508,76,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0\n" + // ceinture réduite à sa boucle
		"509,76,0,0,0,2,0,0,0,0,0,0,0,0,0,0,0,0,0\n" + // même boucle, sangle sur le corps
		"510,77,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0\n" + // arc
		"511,78,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0\n", // arme à feu
	// La ressource 91 n'y figure pas : une texture introuvable laisse la pièce
	// sans couleur sans rien interrompre. Le rang d'emploi 1 est un effet, que
	// la figurine n'imprime pas.
	"TextureFileData": "FileDataID,MaterialResourcesID,UsageType\n9000,90,0\n9001,90,1\n" +
		"9500,950,0\n9501,951,0\n9502,952,0\n9503,953,0\n",
	"ChrCustomizationMaterial": "ID,ChrModelTextureTargetID,MaterialResourcesID\n7000,1,950\n7001,2,951\n",
	// Le plastron (affichage 501) et les bracelets (510) peignent sur la
	// section 5. Les bracelets passent par-dessus : la table les donne dans
	// l'ordre inverse, pour qu'un tri absent se voie.
	"ItemDisplayInfoMaterialRes": "ItemDisplayInfoID,MaterialResourcesID,ComponentSection\n" +
		"510,953,5\n501,952,5\n",
	"CharComponentTextureLayouts":  "ID,Width,Height\n7,128,64\n",
	"CharComponentTextureSections": "CharComponentTextureLayoutID,SectionType,X,Y,Width,Height\n7,5,0,0,32,16\n",
	// La carnation couvre la toile, le visage ne vise que la section 5
	// — bit 5, soit 0x20. L'ordre des lignes inverse celui des calques,
	// pour qu'un tri absent se voie.
	"ChrModelTextureLayer": "CharComponentTextureLayoutsID,TextureType,Layer,BlendMode," +
		"ChrModelTextureTargetID_0,TextureSectionTypeBitMask\n" +
		"7,1,1,1,2,32\n7,1,0,1,1,-1\n",
	// Les objets 19 et 20 sont les deux armes à distance : un arc, qui se tient
	// de la main gauche, et une arme à feu, qui se tient de la droite.
	"Item":                   "ID,InventoryType\n10,1\n11,20\n12,3\n13,21\n14,14\n15,6\n16,16\n17,6\n18,6\n19,15\n20,26\n",
	"ModelFileData":          "FileDataID,ModelResourcesID\n2000,70\n2010,70\n2100,71\n2110,71\n2200,72\n2300,73\n2400,74\n2500,75\n2600,76\n2700,77\n2800,78\n",
	"ComponentModelFileData": "ID,GenderIndex,ClassID,RaceID,PositionIndex\n2000,0,0,1,-1\n2010,0,0,2,-1\n2100,2,0,0,0\n2110,2,0,0,1\n2400,0,0,2,-1\n",
	"HelmetGeosetData":       "ID,RaceID,HideGeosetGroup,HelmetGeosetVisDataID\n1,2,0,246\n2,1,1,246\n",
}

// bodySections couvre les groupes touchés par l'équipement d'essai, avec un halo
// que l'assemblage doit écarter.
func bodySections() []testSection {
	var out []testSection
	for i, geoset := range []int{0, 5, 6, 101, 103, 801, 802, 803, 1301, 1302, 1701, 1801, 1803} {
		out = append(out, testSection{geoset: geoset, at: m2.Vec3{0, 0, float64(i)}})
	}
	return append(out, testSection{geoset: 0, blend: 4, at: m2.Vec3{0, 0, 99}})
}

// source sert les tables et les modèles d'essai comme le ferait wago.tools.
func source(t *testing.T, skel int) *gamedata.Source {
	t.Helper()
	half := math.Sqrt(0.5)
	bones := []testBone{
		{key: -1, parent: -1, crc: 1},
		// Le bras droit pivote d'un quart de tour autour de x, en (0, 0, 5).
		{key: -1, parent: 0, crc: 2, pivot: m2.Vec3{0, 0, 5}, rotation: &[4]float64{half, 0, 0, half}},
		{key: 8, parent: 1, crc: 3, pivot: m2.Vec3{0, 1, 5}},
	}
	files := map[int][]byte{}
	model(files, 1000, skel, bones, []m2.Attachment{
		{ID: 0, Bone: 0, Pos: m2.Vec3{0, 0, 20}},
		{ID: 1, Bone: 2, Pos: m2.Vec3{0, 1, 5}},
		{ID: 2, Bone: 0, Pos: m2.Vec3{0, 0, 80}},
		{ID: 5, Bone: 0, Pos: m2.Vec3{0, 0, 30}},
		{ID: 6, Bone: 0, Pos: m2.Vec3{0, 0, 40}},
		{ID: 11, Bone: 0, Pos: m2.Vec3{0, 0, 50}},
		{ID: 12, Bone: 0, Pos: m2.Vec3{0, 0, 60}},
		{ID: 53, Bone: 0, Pos: m2.Vec3{0, 0, 70}},
	}, bodySections())
	plain := []testBone{{key: -1, parent: -1}}
	// Les pièces d'équipement réclament une texture d'objet, le familier la
	// première des trois natures de créature.
	mark := func(x float64) []testSection {
		return []testSection{{at: m2.Vec3{x, 0, 0}, kind: m2.TextureObjectSkin}}
	}
	model(files, 2000, 0, plain, nil, mark(1))
	model(files, 2010, 0, plain, nil, mark(2))
	model(files, 2100, 0, plain, nil, mark(3))
	model(files, 2110, 0, plain, nil, mark(4))
	model(files, 2200, 0, plain, nil, mark(5))
	model(files, 2300, 0, plain, nil, mark(6))
	model(files, 2500, 0, plain, nil, mark(9))
	model(files, 2600, 0, plain, nil, mark(10))
	model(files, 2700, 0, plain, nil, mark(7))
	model(files, 2800, 0, plain, nil, mark(8))
	// Le familier est loin des autres marques : son emplacement ne doit pas
	// pouvoir coïncider avec celui d'une pièce d'armure.
	// Le familier porte des normales divergentes et tournées vers le bas,
	// comme le coussinet d'une patte : sa facette est plate, mais la surface
	// qu'elle décrit passe sous ses trois sommets. C'est le seul modèle
	// d'essai à en avoir, et c'est ce qui rend le sol commun mesurable.
	model(files, 3100, 0, plain, nil, []testSection{{at: m2.Vec3{20, 0, 0}, kind: m2.TextureMonster,
		normals: [3]m2.Vec3{{-1, -1, -1}, {1, -1, -1}, {-1, 1, -1}}}})
	// Os dans un autre ordre que ceux du corps : le bras vient en premier.
	model(files, 2400, 0, []testBone{{parent: -1, crc: 2, pivot: m2.Vec3{0, 0, 5}}}, nil, []testSection{
		{geoset: 1802, at: m2.Vec3{7, 0, 5}}, {geoset: 1801, at: m2.Vec3{8, 0, 5}},
	})

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if name, ok := strings.CutPrefix(r.URL.Path, "/api/casc/"); ok {
			for id, data := range files {
				if name == strconv.Itoa(id) {
					w.Write(data)
					return
				}
			}
		}
		if r.URL.Path == "/api/builds/wowf/latest" {
			w.Write([]byte(`{"product":"wowf","version":"1.60.1.70959"}`))
			return
		}
		name, _, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/db2/"), "/")
		if data, ok := tables[name]; ok && r.URL.Query().Get("build") == "1.60.1.70959" {
			w.Write([]byte(data))
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(server.Close)
	src, err := gamedata.Open(context.Background(), "wowf", "", t.TempDir(), server.URL, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	return src
}

// build assemble l'orc d'essai et rend les sections de corps visibles.
func build(t *testing.T, skel int, items ...blizzard.Item) (*Figure, map[int]bool) {
	t.Helper()
	ch := &blizzard.Character{Race: 2, Class: 3, Items: items, Choices: []blizzard.Choice{
		{Option: 20, Choice: 400}, {Option: 19, Choice: 402}, {Option: 90, Choice: 900},
	}}
	f, err := Build(context.Background(), source(t, skel), ch, Options{Weapons: true, Helmet: true, Cloak: true})
	if err != nil {
		t.Fatal(err)
	}
	shown := map[int]bool{}
	sections := bodySections()
	for tr := range f.All() {
		if p := tr.Points[0]; p[0] == 0 && p[1] == 0 {
			if p[2] == 99 {
				t.Error("un halo lumineux a été conservé")
				continue
			}
			shown[sections[int(math.Round(p[2]))].geoset] = true
		}
	}
	return f, shown
}

// same compare un ensemble de sections à l'attendu, dans les deux sens.
func same(t *testing.T, got map[int]bool, want ...int) {
	t.Helper()
	w := set(want...)
	for id := range w {
		if !got[id] {
			t.Errorf("section %d absente", id)
		}
	}
	for id := range got {
		if !w[id] {
			t.Errorf("section %d en trop", id)
		}
	}
}

// has cherche une pièce par la position de son premier sommet.
func has(f *Figure, want m2.Vec3) bool {
	for tr := range f.All() {
		if d := tr.Points[0].Sub(want); math.Sqrt(d.Dot(d)) < 1e-3 {
			return true
		}
	}
	return false
}

// hasBeside cherche une pièce par le seul placement latéral de son premier
// sommet. Son altitude dépend du bombement des carreaux et ne se calcule pas
// de tête ; la garder ici mêlerait deux propriétés dans un même relevé.
func hasBeside(f *Figure, x, y float64) bool {
	for tr := range f.All() {
		p := tr.Points[0]
		if math.Abs(p[0]-x) < 1e-3 && math.Abs(p[1]-y) < 1e-3 {
			return true
		}
	}
	return false
}

// TestNakedBody vérifie les réglages d'usine et le choix de coiffure, et qu'un
// réglage d'une autre forme n'a pas d'effet.
func TestNakedBody(t *testing.T) {
	_, shown := build(t, 0)
	same(t, shown, 0, 5, 103, 801, 1301, 1801)
}

// TestArmor habille l'orc de pied en cap, avec les os dans le .m2 puis dans un
// .skel, puis dans un .skel dérivé animé par un .anim.
func TestArmor(t *testing.T) {
	for name, skel := range map[string]int{"squelette interne": 0, "squelette externe": 3000, "squelette dérivé": derivedSkel} {
		t.Run(name, func(t *testing.T) {
			f, shown := build(t, skel,
				blizzard.Item{Slot: blizzard.SlotHead, ID: 10},
				blizzard.Item{Slot: blizzard.SlotChest, ID: 11, Modifier: 3},
				blizzard.Item{Slot: blizzard.SlotShoulder, ID: 12},
				blizzard.Item{Slot: blizzard.SlotMainHand, ID: 13},
				blizzard.Item{Slot: blizzard.SlotOffHand, ID: 14},
				blizzard.Item{Slot: blizzard.SlotWaist, ID: 15},
				blizzard.Item{Slot: blizzard.SlotBack, ID: 16},
			)
			// Le casque cache les cheveux, la robe change manches et jambes.
			same(t, shown, 0, 103, 803, 1302, 1803)
			for what, at := range map[string]m2.Vec3{
				"casque de la bonne race": {2, 0, 50},
				"cape":                    {9, 0, 60},
				"épaulière droite":        {4, 0, 30},
				"épaulière gauche":        {3, 0, 40},
				"bouclier":                {6, 0, 20},
				// La main est en y = 1 ; le quart de tour l'envoie en z = 6.
				"épée dans la main levée": {5, 0, 6},
				"ceinture sur le bras":    {7, 0, 5},
			} {
				if !has(f, at) {
					t.Errorf("%s introuvable en %v", what, at)
				}
			}
			if has(f, m2.Vec3{8, 0, 5}) {
				t.Error("variante de ceinture non voulue")
			}
		})
	}
}

// TestHiddenPieces vérifie que -sans-casque et -sans-cape retirent la pièce et
// rendent au corps ce qu'elle lui prenait.
//
// Le casque est le cas qui compte : il masque des groupes entiers du corps, et
// le retirer après la lecture des tables sortirait un orc chauve sous un casque
// absent. La coiffure doit donc revenir, et c'est la seule chose que ce test
// ne peut pas déduire du reste.
func TestHiddenPieces(t *testing.T) {
	worn := []blizzard.Item{
		{Slot: blizzard.SlotHead, ID: 10},
		{Slot: blizzard.SlotBack, ID: 16},
	}
	for _, c := range []struct {
		name string
		opt  Options
		hair bool
		at   m2.Vec3
	}{
		{"sans casque", Options{Cloak: true}, true, m2.Vec3{2, 0, 50}},
		{"sans cape", Options{Helmet: true}, false, m2.Vec3{9, 0, 60}},
	} {
		t.Run(c.name, func(t *testing.T) {
			ch := &blizzard.Character{Race: 2, Class: 3, Items: worn, Choices: []blizzard.Choice{
				{Option: 20, Choice: 400}, {Option: 19, Choice: 402},
			}}
			f, err := Build(context.Background(), source(t, 0), ch, c.opt)
			if err != nil {
				t.Fatal(err)
			}
			if has(f, c.at) {
				t.Errorf("la pièce retirée est en %v", c.at)
			}
			// La coiffure 5 vient du réglage 400 ; le casque la masque.
			if got := has(f, m2.Vec3{0, 0, 1}); got != c.hair {
				t.Errorf("coiffure présente : %v, attendu %v", got, c.hair)
			}
		})
	}
}

// TestPetBesideCharacter vérifie les trois choses que le placement du familier
// décide d'un coup, sur un seul sommet.
//
// Le corps nu de l'orc d'essai occupe y jusqu'à 0,1 et commence à z = 0. Le
// familier est un triangle en x = 20 ; son affichage porte l'échelle 2, qui ne
// doit pas compter, et son modèle 1,5 × 0, le facteur nul valant 1. Il doit
// donc sortir en {30 ; 0,1 + l'écart ; 0} : à l'échelle, de côté, au même sol.
func TestPetBesideCharacter(t *testing.T) {
	for _, c := range []struct {
		name    string
		opt     Options
		present bool
	}{
		{"familier posé", Options{Pet: true}, true},
		{"sans familier", Options{}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			ch := &blizzard.Character{Race: 2, Class: blizzard.ClassHunter,
				Pet: &blizzard.Pet{Display: 60000, Name: "Bête", Species: "Chat"}}
			f, err := Build(context.Background(), source(t, 0), ch, c.opt)
			if err != nil {
				t.Fatal(err)
			}
			x, y := 30.0, 0.1+petGap
			if got := hasBeside(f, x, y); got != c.present {
				t.Errorf("familier en x=%v y=%v : %v, attendu %v", x, y, got, c.present)
			}
		})
	}
}

// TestPetStandsOnTheBodyFloor garde le sol commun là où il se joue vraiment :
// sur la matière, et non sur les sommets.
//
// Une patte est un coussinet, donc une facette presque plate aux normales très
// divergentes ; la fermeture la courbe et la surface passe sous ses trois
// coins. Aligner les sommets laissait donc le familier enfoncé d'autant, et le
// personnage en l'air une fois le tout posé — un millimètre mesuré sur un
// chasseur, assez pour que rien n'adhère au plateau.
//
// Le relevé compare deux planchers courbés plutôt qu'une altitude écrite en
// dur : c'est la coïncidence qui est la propriété, et elle ne dépend d'aucun
// chiffre qu'il faudrait reprendre à chaque retouche des modèles d'essai.
func TestPetStandsOnTheBodyFloor(t *testing.T) {
	ch := &blizzard.Character{Race: 2, Class: blizzard.ClassHunter,
		Pet: &blizzard.Pet{Display: 60000, Name: "Bête", Species: "Chat"}}
	f, err := Build(context.Background(), source(t, 0), ch, Options{Pet: true})
	if err != nil {
		t.Fatal(err)
	}
	var beast, rest []Surface
	for _, s := range f.Surfaces {
		if s.Texture.Kind == m2.TextureMonster {
			beast = append(beast, s)
		} else {
			rest = append(rest, s)
		}
	}
	if len(beast) == 0 {
		t.Fatal("aucune surface de familier : le relevé ne garde rien")
	}
	floor, man := floorOf(beast), floorOf(rest)
	if math.Abs(floor-man) > 1e-9 {
		t.Errorf("familier posé à %.6f, personnage à %.6f : les deux ne partagent pas leur sol", floor, man)
	}
	// Et le bombement existe bien, sans quoi le relevé ci-dessus tiendrait
	// aussi avec un alignement des sommets et ne garderait plus rien.
	low := math.Inf(1)
	for _, s := range beast {
		for _, tr := range s.Triangles {
			for _, p := range tr.Points {
				low = math.Min(low, p[2])
			}
		}
	}
	if low-floor < 1e-6 {
		t.Errorf("sommets du familier à %.6f pour un sol à %.6f : la facette ne bombe pas, le relevé est creux", low, floor)
	}
}

// TestRangedWeapon garde l'emplacement propre aux éditions Classic, où l'arme
// à distance ne partage pas celui de la main droite.
//
// Les deux mains comptent : un arc se tient de la main qui ne tire pas, une
// arme à feu s'épaule de l'autre côté. Le point d'attache de la main droite est
// porté par l'os qui pivote d'un quart de tour, d'où le z = 6.
func TestRangedWeapon(t *testing.T) {
	for _, c := range []struct {
		name string
		item int
		at   m2.Vec3
	}{
		{"arc dans la main gauche", 19, m2.Vec3{7, 0, 80}},
		{"arme à feu dans la main droite", 20, m2.Vec3{8, 0, 6}},
	} {
		t.Run(c.name, func(t *testing.T) {
			f, _ := build(t, 0, blizzard.Item{Slot: blizzard.SlotRanged, ID: c.item})
			if !has(f, c.at) {
				t.Errorf("l'arme à distance n'a pas été posée en %v", c.at)
			}
		})
	}
}

// TestRangedWeaponDropped vérifie que -sans-armes vide aussi cette main-là.
func TestRangedWeaponDropped(t *testing.T) {
	ch := &blizzard.Character{Race: 2, Items: []blizzard.Item{{Slot: blizzard.SlotRanged, ID: 19}}}
	f, err := Build(context.Background(), source(t, 0), ch, Options{Helmet: true, Cloak: true})
	if err != nil {
		t.Fatal(err)
	}
	if has(f, m2.Vec3{7, 0, 80}) {
		t.Error("l'arc est resté en main malgré -sans-armes")
	}
}

// TestFallbackRaceLendsItsModels garde le cas d'une race qu'une édition ajoute :
// elle a son corps, mais aucun objet n'a de déclinaison pour elle, et son
// ChrModel ne déclare pas de repli. Le casque disparaissait donc.
//
// Les tables ne portent nulle part la ressemblance entre cette race et celle
// dont elle s'inspire : seule la fiche peut la dire. Le test garde aussi que
// l'échec reste parlant quand elle ne la dit pas, en nommant les races qui ont
// un modèle — un message qui constate laisse chercher dans les tables.
func TestFallbackRaceLendsItsModels(t *testing.T) {
	for _, c := range []struct {
		name     string
		fallback int
		at       m2.Vec3
		said     string
	}{
		{"sans repli déclaré", 0, m2.Vec3{}, "race_de_repli"},
		{"repli sur la race 1", 1, m2.Vec3{1, 0, 50}, "modèle emprunté à la race 1"},
	} {
		t.Run(c.name, func(t *testing.T) {
			src := source(t, 0)
			var said []string
			src.Log = func(format string, args ...any) { said = append(said, fmt.Sprintf(format, args...)) }

			ch := &blizzard.Character{Race: 96, FallbackRace: c.fallback,
				Items: []blizzard.Item{{Slot: blizzard.SlotHead, ID: 10}}}
			f, err := Build(context.Background(), src, ch, Options{Helmet: true, Cloak: true})
			if err != nil {
				t.Fatal(err)
			}
			if c.at != (m2.Vec3{}) && !has(f, c.at) {
				t.Errorf("le casque n'a pas été posé en %v", c.at)
			}
			if c.at == (m2.Vec3{}) && has(f, m2.Vec3{1, 0, 50}) {
				t.Error("le casque a été posé alors qu'aucun repli n'est déclaré")
			}
			found := false
			for _, s := range said {
				found = found || strings.Contains(s, c.said)
			}
			if !found {
				t.Errorf("rien n'a dit %q, journal : %v", c.said, said)
			}
		})
	}
}

// TestUnknownSlotIsAnnounced garde ce qui a laissé l'arme à distance disparaître
// pendant des mois : la liste des emplacements visibles est une liste blanche,
// et tout ce qui n'y figure pas tombait dans le même silence. Un bijou se tait,
// un emplacement imprévu parle.
func TestUnknownSlotIsAnnounced(t *testing.T) {
	for _, c := range []struct {
		name string
		slot int
		said bool
	}{
		{"emplacement imprévu", 42, true},
		{"bague", blizzard.SlotFinger1, false},
		{"babiole", blizzard.SlotTrinket2, false},
		{"collier", blizzard.SlotNeck, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			src := source(t, 0)
			var said []string
			src.Log = func(format string, args ...any) { said = append(said, fmt.Sprintf(format, args...)) }

			ch := &blizzard.Character{Race: 2, Items: []blizzard.Item{{Slot: c.slot, ID: 19}}}
			if _, err := Build(context.Background(), src, ch, Options{Helmet: true, Cloak: true}); err != nil {
				t.Fatal(err)
			}
			got := false
			for _, s := range said {
				got = got || strings.Contains(s, "ne connaît pas")
			}
			if got != c.said {
				t.Errorf("emplacement signalé : %v, attendu %v ; dit : %q", got, c.said, said)
			}
		})
	}
}

// TestBuckleOnlyBeltIsAnnounced garde le dernier emplacement resté muet. Une
// ceinture qui pose un modèle sans réclamer de groupe au corps n'est qu'une
// boucle : le joueur la voit apparaître sans sangle, là où un plastron sans
// modèle, lui, s'explique. Une ceinture qui épouse le corps ne dit rien.
func TestBuckleOnlyBeltIsAnnounced(t *testing.T) {
	for _, c := range []struct {
		name string
		item int
		at   m2.Vec3
		said bool
	}{
		{"boucle seule", 17, m2.Vec3{10, 0, 70}, true},
		{"boucle et sangle sur le corps", 18, m2.Vec3{10, 0, 70}, false},
		{"ceinture épousant le corps", 15, m2.Vec3{7, 0, 5}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			src := source(t, 0)
			var said []string
			src.Log = func(format string, args ...any) { said = append(said, fmt.Sprintf(format, args...)) }

			ch := &blizzard.Character{Race: 2, Class: 3, Items: []blizzard.Item{
				{Slot: blizzard.SlotWaist, ID: c.item},
			}}
			f, err := Build(context.Background(), src, ch, Options{Helmet: true, Cloak: true})
			if err != nil {
				t.Fatal(err)
			}
			if !has(f, c.at) {
				t.Errorf("la pièce n'a pas été posée en %v", c.at)
			}
			got := false
			for _, s := range said {
				got = got || strings.Contains(s, "boucle") && strings.Contains(s, "peinte")
			}
			if got != c.said {
				t.Errorf("boucle signalée : %v, attendu %v ; dit : %q", got, c.said, said)
			}
		})
	}
}

// TestPaintedPieceIsAnnounced garde le cas le plus courant de tous : un
// plastron, un pantalon ou des gants n'ont pas de modèle, leur relief est une
// texture. Le taire laisse croire que la figurine a perdu son armure.
func TestPaintedPieceIsAnnounced(t *testing.T) {
	src := source(t, 0)
	var said []string
	src.Log = func(format string, args ...any) { said = append(said, fmt.Sprintf(format, args...)) }

	ch := &blizzard.Character{Race: 2, Class: 3, Choices: []blizzard.Choice{
		{Option: 20, Choice: 400}, {Option: 19, Choice: 402}, {Option: 90, Choice: 900},
	}, Items: []blizzard.Item{{Slot: blizzard.SlotChest, ID: 11}}}
	if _, err := Build(context.Background(), src, ch, Options{}); err != nil {
		t.Fatal(err)
	}
	for _, s := range said {
		if strings.Contains(s, "plastron") && strings.Contains(s, "peint") {
			return
		}
	}
	t.Errorf("le plastron sans modèle n'a pas été signalé ; dit : %q", said)
}

// TestStandlessSkeletonIsAnnounced garde le cas qu'aucun des personnages
// d'essai n'a déclenché : un squelette sans animation de repos sort le corps
// dans la pose de référence du modèle, bras écartés. La figurine reste
// imprimable, mais ce n'est pas celle qu'on croyait commander.
func TestStandlessSkeletonIsAnnounced(t *testing.T) {
	src := source(t, standlessSkel)
	var said []string
	src.Log = func(format string, args ...any) { said = append(said, fmt.Sprintf(format, args...)) }

	ch := &blizzard.Character{Race: 2, Class: 3, Choices: []blizzard.Choice{
		{Option: 20, Choice: 400}, {Option: 19, Choice: 402}, {Option: 90, Choice: 900},
	}}
	f, err := Build(context.Background(), src, ch, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if f.Count() == 0 {
		t.Error("le corps n'a pas été assemblé")
	}
	for _, s := range said {
		if strings.Contains(s, "debout") && strings.Contains(s, "bras écartés") {
			return
		}
	}
	t.Errorf("l'animation debout absente n'a pas été signalée ; dit : %q", said)
}

// texturesOf rend les textures des surfaces d'une nature donnée. Chercher par
// nature plutôt que par position : la pose déplace les sommets, et le corps
// d'essai ne réclame aucune des natures éprouvées ici.
func texturesOf(f *Figure, kind int) []m2.Texture {
	var out []m2.Texture
	for _, s := range f.Surfaces {
		if s.Texture.Kind == kind {
			out = append(out, s.Texture)
		}
	}
	return out
}

// TestSurfaceWithoutTextureSaysSo garde la distinction entre une section qui ne
// désigne aucune image et une section dont le modèle porterait l'identifiant.
// Les deux valent zéro dans une m2.Texture laissée vide, et sans TextureNone un
// défaut de lecture passe pour une absence de donnée — c'est exactement ce qui
// a masqué le décalage de la table de correspondance.
func TestSurfaceWithoutTextureSaysSo(t *testing.T) {
	m := &m2.Model{
		Vertices: make([]m2.Vertex, 3),
		Sections: []m2.Section{
			{Texture: -1, Triangles: [][3]int{{0, 1, 2}}},
			{Texture: 0, Triangles: [][3]int{{0, 1, 2}}},
		},
		Textures: []m2.Texture{{Kind: m2.TextureFile, FileID: 77}},
	}
	f := &Figure{}
	pts := make([]m2.Vec3, 3)
	f.add(m, pts, pts, func(int) bool { return true }, nil)

	if len(f.Surfaces) != 2 {
		t.Fatalf("%d surfaces, attendu 2", len(f.Surfaces))
	}
	if got := f.Surfaces[0].Texture; got.Kind != m2.TextureNone {
		t.Errorf("section sans texture : %+v, attendu la nature m2.TextureNone", got)
	}
	if got := f.Surfaces[1].Texture; got.Kind != m2.TextureFile || got.FileID != 77 {
		t.Errorf("section avec texture : %+v, attendu la nature 0 et le fichier 77", got)
	}
}

// TestSkinLayersStack vérifie la recette de la peau : les calques de
// personnalisation d'abord, dans l'ordre de la table, puis l'armure peinte
// par-dessus. C'est cet ordre qui décide de ce qu'on voit.
func TestSkinLayersStack(t *testing.T) {
	f, _ := build(t, 0, blizzard.Item{Slot: blizzard.SlotChest, ID: 11})
	if f.Canvas != [2]int{128, 64} {
		t.Fatalf("toile %v, attendu 128 × 64", f.Canvas)
	}
	got := f.Skin[m2.TextureSkin]
	if len(got) != 3 {
		t.Fatalf("%d calques de peau, attendu 3", len(got))
	}
	// La carnation couvre la toile, le reste vise la section 5.
	want := []SkinLayer{
		{File: 9500, Blend: 1},
		{File: 9501, Region: skin.Region{W: 32, H: 16}, Blend: 1},
		{File: 9502, Region: skin.Region{W: 32, H: 16}, Blend: 1},
	}
	for i, w := range want {
		if got[i] != w {
			t.Errorf("calque %d : %+v, attendu %+v", i, got[i], w)
		}
	}
}

// TestWornPaintFollowsSlotOrder garde l'ordre de superposition de l'armure
// peinte : des bracelets passent par-dessus un plastron, et la table les donne
// dans l'ordre inverse pour qu'un tri absent se voie.
func TestWornPaintFollowsSlotOrder(t *testing.T) {
	f, _ := build(t, 0,
		blizzard.Item{Slot: blizzard.SlotWrist, ID: 19},
		blizzard.Item{Slot: blizzard.SlotChest, ID: 11},
	)
	got := f.Skin[m2.TextureSkin]
	if len(got) != 4 {
		t.Fatalf("%d calques de peau, attendu 4", len(got))
	}
	if got[2].File != 9502 || got[3].File != 9503 {
		t.Errorf("armure posée dans l'ordre %d puis %d, attendu le plastron 9502 puis les bracelets 9503",
			got[2].File, got[3].File)
	}
}

// TestItemTexture vérifie qu'une pièce reçoit la texture de son affichage. Le
// modèle ne la porte pas : il réclame une image d'équipement, et c'est la
// table qui dit laquelle.
func TestItemTexture(t *testing.T) {
	f, _ := build(t, 0, blizzard.Item{Slot: blizzard.SlotShoulder, ID: 12})
	got := texturesOf(f, m2.TextureObjectSkin)
	// Les épaulières posent leurs deux moitiés, qui partagent une ressource.
	if len(got) != 2 {
		t.Fatalf("%d surfaces d'équipement, attendu 2", len(got))
	}
	for i, tex := range got {
		if tex.FileID != 9000 {
			t.Errorf("surface %d : fichier %d, attendu 9000", i, tex.FileID)
		}
	}
}

// TestItemTextureMissing garde l'autre versant : une ressource que la table ne
// mène à aucun fichier laisse la pièce sans couleur, et n'emprunte pas celle
// d'une autre.
func TestItemTextureMissing(t *testing.T) {
	f, _ := build(t, 0, blizzard.Item{Slot: blizzard.SlotMainHand, ID: 13})
	got := texturesOf(f, m2.TextureObjectSkin)
	if len(got) != 1 {
		t.Fatalf("%d surfaces d'équipement, attendu 1", len(got))
	}
	if got[0].FileID != 0 {
		t.Errorf("fichier %d, attendu aucun", got[0].FileID)
	}
}

// TestPetTexture vérifie que le familier reçoit la première des trois
// variations de son affichage. Un modèle de créature ne porte pas ses images.
func TestPetTexture(t *testing.T) {
	ch := &blizzard.Character{Race: 2, Class: 3, Pet: &blizzard.Pet{Display: 60000}}
	f, err := Build(context.Background(), source(t, 0), ch, Options{Pet: true})
	if err != nil {
		t.Fatal(err)
	}
	var tex m2.Texture
	found := false
	for _, s := range f.Surfaces {
		if s.Texture.Kind == m2.TextureMonster {
			tex, found = s.Texture, true
		}
	}
	if !found {
		t.Fatal("aucune surface de créature")
	}
	if tex.FileID != 9100 {
		t.Errorf("fichier %d, attendu 9100", tex.FileID)
	}
}
