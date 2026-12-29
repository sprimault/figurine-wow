// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

package casc

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"sort"
)

// encodingTable fait correspondre clés de contenu et clés d'encodage. Les pages
// sont triées, first en porte la première clé.
type encodingTable struct {
	keySize  int
	ekeySize int
	pageSize int
	first    [][]byte
	pages    []byte
}

// parseEncoding repère les pages sans les parcourir.
func parseEncoding(b []byte) (encodingTable, error) {
	var t encodingTable
	if len(b) < 22 || string(b[:2]) != "EN" {
		return t, errors.New("table d'encodage illisible")
	}
	t.keySize, t.ekeySize = int(b[3]), int(b[4])
	t.pageSize = int(binary.BigEndian.Uint16(b[5:])) * 1024
	count := int(binary.BigEndian.Uint32(b[9:]))
	at := 22 + int(binary.BigEndian.Uint32(b[18:]))
	step := t.keySize + 16
	if at+count*(step+t.pageSize) > len(b) {
		return t, errors.New("table d'encodage tronquée")
	}
	for i := range count {
		t.first = append(t.first, b[at+i*step:at+i*step+t.keySize])
	}
	at += count * step
	t.pages = b[at : at+count*t.pageSize]
	return t, nil
}

// lookup cherche une clé de contenu, par dichotomie sur les pages.
func (t encodingTable) lookup(ckey []byte) ([]byte, bool) {
	page := sort.Search(len(t.first), func(i int) bool { return bytes.Compare(t.first[i], ckey) > 0 }) - 1
	if page < 0 {
		return nil, false
	}
	b := t.pages[page*t.pageSize : (page+1)*t.pageSize]
	for len(b) > 0 && b[0] != 0 {
		n := 6 + t.keySize + int(b[0])*t.ekeySize
		if n > len(b) {
			break
		}
		if bytes.Equal(b[6:6+t.keySize], ckey) {
			return b[6+t.keySize : 6+t.keySize+t.ekeySize], true
		}
		b = b[n:]
	}
	return nil, false
}

// rootLookup rend les clés de contenu associées à un FileDataID, les variantes
// censurées en dernier.
func rootLookup(b []byte, id int) ([][]byte, error) {
	if len(b) < 12 {
		return nil, errors.New("fichier racine tronqué")
	}
	u32 := func(o int) int { return int(binary.LittleEndian.Uint32(b[o:])) }

	var version, total, named, at int
	legacy := string(b[:4]) != "TSFM"
	if !legacy {
		if u32(4) == 24 {
			if len(b) < 24 {
				return nil, errors.New("fichier racine tronqué")
			}
			version, total, named, at = u32(8), u32(12), u32(16), 24
			if version != 1 && version != 2 {
				return nil, fmt.Errorf("fichier racine : version %d non prise en charge", version)
			}
		} else {
			total, named, at = u32(4), u32(8), 12
		}
	}

	var keys, censored [][]byte
	for at+12 <= len(b) {
		n, flags := u32(at), u32(at+4)
		at += 12
		if version == 2 {
			if at+5 > len(b) {
				return nil, errors.New("fichier racine tronqué")
			}
			flags = u32(at-4) | u32(at) | int(b[at+4])<<17
			at += 5
		}
		ids := at
		contents := ids + 4*n
		stride := 16
		end := contents + 16*n
		switch {
		case legacy:
			stride, end = 24, contents+24*n
		case total == named || flags&flagNoNameHash == 0:
			end += 8 * n
		}
		if end > len(b) {
			return nil, errors.New("fichier racine tronqué")
		}
		current := -1
		for i := range n {
			// #nosec G115 -- l'écart est signé dans le format, la conversion le relit.
			current += 1 + int(int32(u32(ids+4*i)))
			if current > id {
				break
			}
			if current == id {
				k := b[contents+i*stride : contents+i*stride+16]
				if flags&flagLowViolence != 0 {
					censored = append(censored, k)
				} else {
					keys = append(keys, k)
				}
				break
			}
		}
		at = end
	}
	keys = append(keys, censored...)
	if len(keys) == 0 {
		return nil, ErrMissing
	}
	return keys, nil
}

// decodeBLTE décompresse un conteneur BLTE entier.
func decodeBLTE(b []byte) ([]byte, error) {
	if len(b) < 9 || string(b[:4]) != "BLTE" {
		return nil, ErrMissing
	}
	header := int(binary.BigEndian.Uint32(b[4:]))
	if header == 0 {
		return decodeBlock(nil, b[8:])
	}
	if header < 12 || header > len(b) {
		return nil, errors.New("en-tête BLTE invalide")
	}
	count := int(b[9])<<16 | int(b[10])<<8 | int(b[11])
	if 12+24*count > header {
		return nil, errors.New("table de blocs BLTE invalide")
	}
	var out []byte
	at := header
	for i := range count {
		size := int(binary.BigEndian.Uint32(b[12+24*i:]))
		if at+size > len(b) {
			return nil, errors.New("bloc BLTE tronqué")
		}
		var err error
		if out, err = decodeBlock(out, b[at:at+size]); err != nil {
			return nil, err
		}
		at += size
	}
	return out, nil
}

// decodeBlock ajoute à out un bloc décodé selon son octet de type.
func decodeBlock(out, b []byte) ([]byte, error) {
	if len(b) == 0 {
		return out, nil
	}
	switch b[0] {
	case 'N':
		return append(out, b[1:]...), nil
	case 'Z':
		r, err := zlib.NewReader(bytes.NewReader(b[1:]))
		if err != nil {
			return nil, err
		}
		buf := bytes.NewBuffer(out)
		// #nosec G110 -- archives écrites par le lanceur du jeu, pas une entrée distante.
		if _, err := io.Copy(buf, r); err != nil {
			return nil, err
		}
		return buf.Bytes(), nil
	case 'F':
		inner, err := decodeBLTE(b[1:])
		return append(out, inner...), err
	case 'E':
		return nil, errors.New("fichier chiffré par Blizzard")
	}
	return nil, fmt.Errorf("bloc BLTE de type %q inconnu", b[0])
}
