// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

// Package viewer sert une page qui montre deux maillages côte à côte, tournés
// ensemble : le modèle assemblé et le solide qu'on imprime.
//
// Le dessin est fait par le navigateur, en WebGL, et non ici. Le rastériseur de
// internal/render, pourtant réparti sur tous les cœurs, tient 152 ms par vue sur
// le plus gros maillage d'essai — six millions sept cent mille triangles —, soit
// trois images par seconde pour les deux côtés. Le coût est dans la géométrie et
// non dans les pixels, si bien qu'aucun réglage ne le rattrape, là où une carte
// graphique avale ces triangles sans se forcer. Ce paquet ne fait donc que
// servir la géométrie telle quelle.
//
// Il n'écoute pas lui-même : il rend un http.Handler, et c'est l'appelant qui
// choisit où.
package viewer

import (
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"math"
	"net/http"

	"github.com/sprimault/figurine-wow/internal/render"
)

//go:embed page.html
var page []byte

// Figure est ce que la page montre : les deux maillages, et de quoi les cadrer.
type Figure struct {
	// Name paraît dans le titre de la page ; il ne sert à rien d'autre.
	Name string
	// Model est le maillage assemblé, aux surfaces ouvertes ; Solid celui que
	// la grille a fermé. Les deux sont dans le même repère.
	Model, Solid render.Mesh
	// Size est l'encombrement du solide en millimètres.
	Size [3]float32
}

// Handler rend le serveur de la figurine : la page, puis la géométrie qu'elle
// demande.
func Handler(fig Figure) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(page)
	})
	mux.HandleFunc("GET /figurine", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(describe(fig))
	})
	mux.HandleFunc("GET /geometrie", func(w http.ResponseWriter, r *http.Request) {
		var m render.Mesh
		switch r.URL.Query().Get("cote") {
		case "modele":
			m = fig.Model
		case "solide":
			m = fig.Solid
		default:
			http.Error(w, "côté inconnu : attendu modele ou solide", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		if err := writeMesh(w, m); err != nil {
			// L'en-tête est parti : il ne reste qu'à fermer court, et le
			// navigateur verra une réponse tronquée.
			return
		}
	})
	return mux
}

// state est ce que la page lit avant de demander la géométrie : de quoi poser
// sa caméra et écrire son titre.
type state struct {
	Nom       string     `json:"nom"`
	Dimension [3]float32 `json:"dimension"`
	Centre    [3]float64 `json:"centre"`
	Rayon     float64    `json:"rayon"`
	Triangles [2]int     `json:"triangles"`
}

// describe résume la figurine pour la page.
//
// Le cadrage est calculé sur les deux maillages à la fois, comme celui de la
// planche : une caméra par côté les mettrait à des échelles différentes, et la
// comparaison porterait sur autre chose que ce qu'elle annonce.
func describe(fig Figure) state {
	f := render.Fit(fig.Model, fig.Solid)
	return state{
		Nom:       fig.Name,
		Dimension: fig.Size,
		Centre:    f.Center,
		Rayon:     f.Radius,
		Triangles: [2]int{len(fig.Model.Triangles), len(fig.Solid.Triangles)},
	}
}

// writeMesh écrit le maillage : deux compteurs, les sommets, puis les indices.
//
// Tout est en petit-boutien, ce qui permet à la page de poser un Float32Array
// sur le tampon reçu sans le relire valeur par valeur. Les deux compteurs font
// huit octets, donc sommets et indices tombent sur des multiples de quatre, que
// ces vues exigent.
func writeMesh(w http.ResponseWriter, m render.Mesh) error {
	buf := make([]byte, 0, 8+12*len(m.Points)+12*len(m.Triangles))
	buf = binary.LittleEndian.AppendUint32(buf, uint32(len(m.Points)))    // #nosec G115 -- un maillage tient sous 2^32 sommets.
	buf = binary.LittleEndian.AppendUint32(buf, uint32(len(m.Triangles))) // #nosec G115 -- idem pour les triangles.
	for _, p := range m.Points {
		for _, v := range p {
			buf = binary.LittleEndian.AppendUint32(buf, math.Float32bits(v))
		}
	}
	for _, t := range m.Triangles {
		for _, i := range t {
			buf = binary.LittleEndian.AppendUint32(buf, uint32(i)) // #nosec G115 -- les indices sont positifs par construction.
		}
	}
	_, err := w.Write(buf)
	return err
}
