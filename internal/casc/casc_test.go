// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

package casc

import (
	"bytes"
	"compress/zlib"
	"crypto/md5"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// blte emballe des morceaux en alternant blocs bruts et blocs compressés.
func blte(parts ...[]byte) []byte {
	var body, table bytes.Buffer
	for i, p := range parts {
		var block bytes.Buffer
		if i%2 == 0 {
			block.WriteByte('N')
			block.Write(p)
		} else {
			block.WriteByte('Z')
			z := zlib.NewWriter(&block)
			z.Write(p)
			z.Close()
		}
		binary.Write(&table, binary.BigEndian, uint32(block.Len()))
		binary.Write(&table, binary.BigEndian, uint32(len(p)))
		sum := md5.Sum(block.Bytes())
		table.Write(sum[:])
		body.Write(block.Bytes())
	}
	out := bytes.NewBufferString("BLTE")
	binary.Write(out, binary.BigEndian, uint32(12+table.Len()))
	out.Write([]byte{0x0F, 0, 0, byte(len(parts))})
	out.Write(table.Bytes())
	out.Write(body.Bytes())
	return out.Bytes()
}

// fakeStore accumule une archive et son index.
type fakeStore struct {
	archive, index bytes.Buffer
}

// add range un contenu et rend sa clé d'encodage.
func (f *fakeStore) add(data []byte) (ekey [16]byte) {
	ekey = md5.Sum(data)
	offset := uint32(f.archive.Len())
	f.archive.Write(make([]byte, dataHeaderSize))
	f.archive.Write(data)
	f.index.Write(ekey[:9])
	f.index.WriteByte(0)
	binary.Write(&f.index, binary.BigEndian, offset)
	binary.Write(&f.index, binary.LittleEndian, uint32(len(data)+dataHeaderSize))
	return ekey
}

// rootFile bâtit un fichier racine à deux blocs, le premier censuré : la bonne
// version doit passer devant bien qu'elle vienne après.
func rootFile(version int, id int, plain, censored [16]byte) []byte {
	var b bytes.Buffer
	le := func(v ...uint32) { binary.Write(&b, binary.LittleEndian, v) }
	b.WriteString("TSFM")
	le(24, uint32(version), 3, 2, 0)
	block := func(flags uint32, hashes bool, ids []uint32, keys ...[16]byte) {
		le(uint32(len(ids)))
		if version == 2 {
			le(0xFFFFFFFF, flags, 0)
			b.WriteByte(0)
		} else {
			le(flags, 0xFFFFFFFF)
		}
		le(ids...)
		for _, k := range keys {
			b.Write(k[:])
		}
		if hashes {
			b.Write(make([]byte, 8*len(ids)))
		}
	}
	block(flagLowViolence, true, []uint32{uint32(id)}, censored)
	block(flagNoNameHash, false, []uint32{uint32(id - 5), 4}, [16]byte{1}, plain)
	return b.Bytes()
}

// install écrit sur disque une installation minimale mais complète.
func install(t *testing.T, version int) string {
	t.Helper()
	dir := t.TempDir()
	write := func(data []byte, parts ...string) {
		path := filepath.Join(append([]string{dir}, parts...)...)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	var store fakeStore
	model, censored := []byte("contenu du modèle, en deux blocs"), []byte("version censurée")
	contents := map[[16]byte][16]byte{}
	keep := func(data []byte, packed []byte) [16]byte {
		ckey := md5.Sum(data)
		contents[ckey] = store.add(packed)
		return ckey
	}
	plain := keep(model, blte(model[:10], model[10:]))
	root := rootFile(version, 1011653, plain, keep(censored, blte(censored)))
	rootKey := keep(root, blte(root))

	var keys [][16]byte
	for k := range contents {
		keys = append(keys, k)
	}
	for i := range keys {
		for j := range i {
			if bytes.Compare(keys[i][:], keys[j][:]) < 0 {
				keys[i], keys[j] = keys[j], keys[i]
			}
		}
	}
	// Une page par clé, pour exercer la recherche de page.
	enc := bytes.NewBufferString("EN")
	enc.Write([]byte{1, 16, 16, 0, 1, 0, 1})
	binary.Write(enc, binary.BigEndian, []uint32{uint32(len(keys)), 0})
	enc.WriteByte(0)
	binary.Write(enc, binary.BigEndian, uint32(3))
	enc.WriteString("n:\x00")
	for _, k := range keys {
		enc.Write(k[:])
		enc.Write(make([]byte, 16))
	}
	for _, k := range keys {
		page := make([]byte, 1024)
		page[0] = 1
		copy(page[6:], k[:])
		e := contents[k]
		copy(page[22:], e[:])
		enc.Write(page)
	}
	encKey := store.add(blte(enc.Bytes()))

	var idx bytes.Buffer
	binary.Write(&idx, binary.LittleEndian, []uint32{16, 0})
	idx.Write(make([]byte, 24))
	binary.Write(&idx, binary.LittleEndian, []uint32{uint32(store.index.Len()), 0})
	idx.Write(store.index.Bytes())

	build := "aabbccdd00112233445566778899eeff"
	write([]byte("Branch!STRING:0|Active!DEC:1|Build Key!HEX:16|Version!STRING:0|Product!STRING:0\r\n"+
		"eu|1|ffff|12.1.0.70000|wow\r\neu|1|"+build+"|1.60.1.70959|wowf\r\n"), ".build.info")
	write([]byte("# Build Configuration\n\nroot = "+hex.EncodeToString(rootKey[:])+
		"\nencoding = 00 "+hex.EncodeToString(encKey[:])+"\n"), "Data", "config", "aa", "bb", build)
	write(idx.Bytes(), "Data", "data", "0000000002.idx")
	write(store.archive.Bytes(), "Data", "data", "data.000")
	return dir
}

// TestReadFile suit toute la chaîne, de .build.info au contenu, pour les deux
// versions du fichier racine en circulation.
func TestReadFile(t *testing.T) {
	for _, version := range []int{1, 2} {
		t.Run(fmt.Sprint("racine v", version), func(t *testing.T) {
			s, err := Open(install(t, version), "wowf")
			if err != nil {
				t.Fatal(err)
			}
			if s.Version != "1.60.1.70959" {
				t.Errorf("version %q", s.Version)
			}
			data, err := s.File(1011653)
			if err != nil {
				t.Fatal(err)
			}
			if string(data) != "contenu du modèle, en deux blocs" {
				t.Errorf("contenu %q", data)
			}
			if _, err := s.File(42); !errors.Is(err, ErrMissing) {
				t.Errorf("fichier inconnu : %v", err)
			}
		})
	}
}
