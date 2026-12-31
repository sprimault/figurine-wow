// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

package viewer

import (
	"encoding/binary"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sprimault/figurine-wow/internal/render"
)

// figure monte une figurine d'essai : deux surfaces, dont une seule peinte, et
// un solide plus gros, pour que les deux côtés se distinguent.
func figure() Figure {
	return Figure{
		Name: "Essai",
		Model: []Surface{{
			Mesh: render.Mesh{
				Points:    [][3]float32{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}},
				Triangles: [][3]int32{{0, 1, 2}},
			},
			UV:    [][2]float32{{0, 0}, {1, 0}, {0, 1}},
			Image: 0,
			// La première est opaque et la seconde non : sans les deux,
			// une opacité écrite en dur passerait inaperçue.
			Opaque: true,
		}, {
			Mesh: render.Mesh{
				Points:    [][3]float32{{0, 0, 1}, {1, 0, 1}, {0, 1, 1}, {1, 1, 1}},
				Triangles: [][3]int32{{0, 1, 2}, {1, 2, 3}},
			},
			Image: -1,
		}},
		Solid: render.Mesh{
			Points:    [][3]float32{{0, 0, 0}, {4, 0, 0}, {0, 4, 0}, {0, 0, 4}},
			Triangles: [][3]int32{{0, 1, 2}, {0, 1, 3}, {0, 2, 3}, {1, 2, 3}},
		},
		Images: [][]byte{[]byte("un PNG d'essai")},
		Size:   [3]float32{4, 4, 4},
	}
}

// read vide le corps d'une réponse.
func read(t *testing.T, res *http.Response) []byte {
	t.Helper()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// get interroge le serveur et rend la réponse.
func get(t *testing.T, path string) *http.Response {
	t.Helper()
	w := httptest.NewRecorder()
	Handler(figure()).ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
	return w.Result()
}

// TestPageIsServed vérifie que la racine rend la page, et qu'elle porte bien le
// script : un fichier embarqué qui se viderait ne se verrait pas autrement.
func TestPageIsServed(t *testing.T) {
	res := get(t, "/")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("code %d", res.StatusCode)
	}
	if got := res.Header.Get("Content-Type"); !strings.HasPrefix(got, "text/html") {
		t.Errorf("type %q", got)
	}
	body := make([]byte, 1<<16)
	n, _ := res.Body.Read(body)
	if !strings.Contains(string(body[:n]), "webgl2") {
		t.Error("la page ne demande pas de contexte WebGL2")
	}
}

// TestState vérifie le résumé : le cadrage y porte sur les deux maillages à la
// fois, faute de quoi la page mettrait les deux côtés à des échelles
// différentes.
func TestState(t *testing.T) {
	res := get(t, "/figurine")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("code %d", res.StatusCode)
	}
	var s state
	if err := json.NewDecoder(res.Body).Decode(&s); err != nil {
		t.Fatal(err)
	}
	if s.Nom != "Essai" {
		t.Errorf("nom %q", s.Nom)
	}
	if s.Triangles != [2]int{3, 4} {
		t.Errorf("triangles %v, attendu [3 4]", s.Triangles)
	}
	// Le cadrage du seul modèle tiendrait dans un rayon inférieur à 1 ; celui
	// des deux doit contenir le solide, qui s'étend jusqu'à 4.
	if s.Rayon < 2 {
		t.Errorf("rayon %.2f : le cadrage ignore le solide", s.Rayon)
	}
}

// u32 lit un entier dans le tampon servi.
func u32(raw []byte, at int) uint32 { return binary.LittleEndian.Uint32(raw[at:]) }

// f32 lit un flottant dans le tampon servi.
func f32(raw []byte, at int) float32 { return math.Float32frombits(u32(raw, at)) }

// TestGeometry relit le modèle servi et confronte ce qu'il annonce à ce qu'il
// porte : les deux surfaces, leurs sommets entrelacés avec leurs coordonnées,
// et le rang d'image de chacune.
func TestGeometry(t *testing.T) {
	raw := read(t, get(t, "/geometrie?cote=modele"))
	model := figure().Model
	if n := u32(raw, 0); int(n) != len(model) {
		t.Fatalf("%d surfaces annoncées, attendu %d", n, len(model))
	}

	o := 4 + 16*len(model)
	for i, s := range model {
		nb, nt := u32(raw, 4+16*i), u32(raw, 8+16*i)
		if int(nb) != len(s.Mesh.Points) || int(nt) != len(s.Mesh.Triangles) {
			t.Fatalf("surface %d : %d sommets et %d triangles annoncés", i, nb, nt)
		}
		want := uint32(noImage)
		if s.Image >= 0 {
			want = uint32(s.Image)
		}
		if got := u32(raw, 12+16*i); got != want {
			t.Errorf("surface %d : image %d, attendu %d", i, got, want)
		}
		// L'opacité décide du test alpha de la page : une surface opaque
		// qui part à zéro se découpe sur l'alpha de son image.
		var opaque uint32
		if s.Opaque {
			opaque = 1
		}
		if got := u32(raw, 16+16*i); got != opaque {
			t.Errorf("surface %d : opacité %d, attendu %d", i, got, opaque)
		}

		for j, p := range s.Mesh.Points {
			for k, v := range p {
				if got := f32(raw, o+20*j+4*k); got != v {
					t.Fatalf("surface %d sommet %d axe %d = %v, attendu %v", i, j, k, got, v)
				}
			}
			// Une surface sans coordonnées en reçoit de nulles, pour que la
			// page lise toujours la même disposition.
			var uv [2]float32
			if j < len(s.UV) {
				uv = s.UV[j]
			}
			for k, v := range uv {
				if got := f32(raw, o+20*j+12+4*k); got != v {
					t.Fatalf("surface %d sommet %d coordonnée %d = %v, attendu %v", i, j, k, got, v)
				}
			}
		}
		at := o + 20*len(s.Mesh.Points)
		for j, tri := range s.Mesh.Triangles {
			for k, v := range tri {
				if got := u32(raw, at+12*j+4*k); int32(got) != v {
					t.Fatalf("surface %d triangle %d indice %d = %d, attendu %d", i, j, k, got, v)
				}
			}
		}
		o = at + 12*len(s.Mesh.Triangles)
	}
	if o != len(raw) {
		t.Errorf("%d octets servis, attendu %d", len(raw), o)
	}
}

// TestSolidHasOneSurface vérifie que le solide passe par le même format que le
// modèle, en une seule surface et sans image : la page n'a ainsi qu'une façon
// de lire un côté.
func TestSolidHasOneSurface(t *testing.T) {
	raw := read(t, get(t, "/geometrie?cote=solide"))
	if n := u32(raw, 0); n != 1 {
		t.Fatalf("%d surfaces, attendu 1", n)
	}
	solid := figure().Solid
	if nt := u32(raw, 8); int(nt) != len(solid.Triangles) {
		t.Errorf("%d triangles, attendu %d", nt, len(solid.Triangles))
	}
	if got := u32(raw, 12); got != noImage {
		t.Errorf("le solide annonce l'image %d", got)
	}
}

// TestImage vérifie qu'une texture se sert telle quelle, et qu'un rang qui
// n'existe pas se dit.
func TestImage(t *testing.T) {
	res := get(t, "/image/0")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("code %d", res.StatusCode)
	}
	if got := res.Header.Get("Content-Type"); got != "image/png" {
		t.Errorf("type %q", got)
	}
	if got := string(read(t, res)); got != "un PNG d'essai" {
		t.Errorf("contenu %q", got)
	}
	for _, path := range []string{"/image/1", "/image/-1", "/image/bleu"} {
		if res := get(t, path); res.StatusCode != http.StatusNotFound {
			t.Errorf("%s : code %d, attendu %d", path, res.StatusCode, http.StatusNotFound)
		}
	}
}

// TestUnknownSide vérifie qu'un côté qu'on ne connaît pas se dit, au lieu de
// servir l'un des deux au hasard.
func TestUnknownSide(t *testing.T) {
	for _, path := range []string{"/geometrie", "/geometrie?cote=", "/geometrie?cote=plateau"} {
		if res := get(t, path); res.StatusCode != http.StatusBadRequest {
			t.Errorf("%s : code %d, attendu %d", path, res.StatusCode, http.StatusBadRequest)
		}
	}
}

// TestUnknownRoute vérifie qu'une route inconnue ne rend pas la page.
func TestUnknownRoute(t *testing.T) {
	if res := get(t, "/trancheur"); res.StatusCode != http.StatusNotFound {
		t.Errorf("code %d, attendu %d", res.StatusCode, http.StatusNotFound)
	}
}
