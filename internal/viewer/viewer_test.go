// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

package viewer

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sprimault/figurine-wow/internal/render"
)

// figure monte une figurine d'essai : un petit modèle et un solide plus gros,
// pour que les deux côtés se distinguent.
func figure() Figure {
	return Figure{
		Name: "Essai",
		Model: render.Mesh{
			Points:    [][3]float32{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}},
			Triangles: [][3]int32{{0, 1, 2}},
		},
		Solid: render.Mesh{
			Points:    [][3]float32{{0, 0, 0}, {4, 0, 0}, {0, 4, 0}, {0, 0, 4}},
			Triangles: [][3]int32{{0, 1, 2}, {0, 1, 3}, {0, 2, 3}, {1, 2, 3}},
		},
		Size: [3]float32{4, 4, 4},
	}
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
	if s.Triangles != [2]int{1, 4} {
		t.Errorf("triangles %v, attendu [1 4]", s.Triangles)
	}
	// Le cadrage du seul modèle tiendrait dans un rayon inférieur à 1 ; celui
	// des deux doit contenir le solide, qui s'étend jusqu'à 4.
	if s.Rayon < 2 {
		t.Errorf("rayon %.2f : le cadrage ignore le solide", s.Rayon)
	}
}

// TestGeometry relit la géométrie servie et confronte ce qu'elle annonce à ce
// qu'elle porte.
func TestGeometry(t *testing.T) {
	fig := figure()
	for _, c := range []struct {
		side string
		mesh render.Mesh
	}{{"modele", fig.Model}, {"solide", fig.Solid}} {
		res := get(t, "/geometrie?cote="+c.side)
		if res.StatusCode != http.StatusOK {
			t.Fatalf("%s : code %d", c.side, res.StatusCode)
		}
		raw := make([]byte, 1<<16)
		n, _ := res.Body.Read(raw)
		raw = raw[:n]

		points := binary.LittleEndian.Uint32(raw)
		tris := binary.LittleEndian.Uint32(raw[4:])
		if int(points) != len(c.mesh.Points) || int(tris) != len(c.mesh.Triangles) {
			t.Fatalf("%s : %d sommets et %d triangles annoncés", c.side, points, tris)
		}
		if want := 8 + 12*int(points) + 12*int(tris); len(raw) != want {
			t.Fatalf("%s : %d octets, attendu %d", c.side, len(raw), want)
		}
		for i, p := range c.mesh.Points {
			for k, v := range p {
				at := 8 + 12*i + 4*k
				if got := math.Float32frombits(binary.LittleEndian.Uint32(raw[at:])); got != v {
					t.Fatalf("%s : sommet %d axe %d vaut %v, attendu %v", c.side, i, k, got, v)
				}
			}
		}
		for i, tri := range c.mesh.Triangles {
			for k, v := range tri {
				at := 8 + 12*int(points) + 12*i + 4*k
				if got := binary.LittleEndian.Uint32(raw[at:]); int32(got) != v {
					t.Fatalf("%s : triangle %d indice %d vaut %d, attendu %d", c.side, i, k, got, v)
				}
			}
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
