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
	"strconv"

	"github.com/sprimault/figurine-wow/internal/render"
)

//go:embed page.html
var page []byte

// Surface est un morceau du modèle qui partage une même image, donc que la
// page dessine d'un seul tenant.
type Surface struct {
	Mesh render.Mesh
	// UV situe chaque sommet de Mesh.Points sur l'image.
	UV [][2]float32
	// Image est le rang dans Figure.Images, ou -1 quand la surface n'en a
	// pas : elle sort alors en gris, comme le solide.
	Image int
	// Opaque dit que l'alpha de l'image ne taille pas la surface. Sans lui,
	// une texture d'équipement dont l'alpha sert à une autre couche se
	// découpe et laisse voir le fond à travers l'armure.
	Opaque bool
}

// Figure est ce que la page montre : les deux côtés, et de quoi les cadrer.
type Figure struct {
	// Name paraît dans le titre de la page ; il ne sert à rien d'autre.
	Name string
	// Model est le modèle assemblé, découpé en surfaces ; Solid le maillage
	// que la grille a fermé, d'un seul bloc et sans image. Les deux sont dans
	// le même repère.
	Model []Surface
	Solid render.Mesh
	// Images porte les textures en PNG. Plusieurs surfaces partagent souvent
	// la même, d'où le partage par rang plutôt qu'une image par surface.
	Images [][]byte
	// Size est l'encombrement du solide en millimètres.
	Size [3]float32
}

// meshes rend les maillages du modèle, pour les cadrer avec le solide.
func (f Figure) meshes() []render.Mesh {
	out := make([]render.Mesh, 0, len(f.Model)+1)
	for _, s := range f.Model {
		out = append(out, s.Mesh)
	}
	return append(out, f.Solid)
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
		side := r.URL.Query().Get("cote")
		if side != "modele" && side != "solide" {
			http.Error(w, "côté inconnu : attendu modele ou solide", http.StatusBadRequest)
			return
		}
		surfaces := fig.Model
		if side == "solide" {
			// Le solide sort de la grille : il n'a ni image ni coordonnées,
			// et une seule surface suffit à le décrire.
			surfaces = []Surface{{Mesh: fig.Solid, Image: -1}}
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		// Une erreur ici veut dire que l'en-tête est déjà parti : il ne reste
		// qu'à fermer court, et le navigateur verra une réponse tronquée.
		_ = writeModel(w, surfaces)
	})
	mux.HandleFunc("GET /image/{rang}", func(w http.ResponseWriter, r *http.Request) {
		n, err := strconv.Atoi(r.PathValue("rang"))
		if err != nil || n < 0 || n >= len(fig.Images) {
			http.Error(w, "image inconnue", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(fig.Images[n])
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
	f := render.Fit(fig.meshes()...)
	model := 0
	for _, s := range fig.Model {
		model += len(s.Mesh.Triangles)
	}
	return state{
		Nom:       fig.Name,
		Dimension: fig.Size,
		Centre:    f.Center,
		Rayon:     f.Radius,
		Triangles: [2]int{model, len(fig.Solid.Triangles)},
	}
}

// noImage marque une surface sans texture, dans le tampon envoyé à la page.
// Le rang y est un entier non signé, d'où cette valeur plutôt que -1.
const noImage = 0xFFFFFFFF

// count rend une longueur ou un rang sur quatre octets. Tous les nombres du
// tampon passent par ici, faute de quoi la même justification se réécrirait à
// chaque ligne.
func count(n int) uint32 {
	// #nosec G115 -- une longueur de tranche est positive, et aucun modèle
	// n'approche les quatre milliards de sommets.
	return uint32(n)
}

// writeModel écrit les surfaces en un seul tampon : un compteur, puis trois
// nombres par surface — sommets, triangles, rang de l'image —, puis les données
// de chacune dans le même ordre.
//
// Un seul envoi plutôt qu'une requête par surface : un corps habillé en compte
// quelques dizaines, et la page n'a rien à afficher tant qu'il lui en manque
// une. Les images, elles, restent à part, parce que le navigateur sait les
// décoder et les garder.
//
// Tout est en petit-boutien, ce qui permet à la page de poser un Float32Array
// sur le tampon reçu sans le relire valeur par valeur. L'en-tête compte quatre
// octets par nombre, donc tout ce qui suit tombe sur un multiple de quatre, que
// ces vues exigent.
func writeModel(w http.ResponseWriter, surfaces []Surface) error {
	size := 4 + 16*len(surfaces)
	for _, s := range surfaces {
		size += 20*len(s.Mesh.Points) + 12*len(s.Mesh.Triangles)
	}
	buf := make([]byte, 0, size)

	buf = binary.LittleEndian.AppendUint32(buf, count(len(surfaces)))
	for _, s := range surfaces {
		image := uint32(noImage)
		if s.Image >= 0 {
			image = count(s.Image)
		}
		buf = binary.LittleEndian.AppendUint32(buf, count(len(s.Mesh.Points)))
		buf = binary.LittleEndian.AppendUint32(buf, count(len(s.Mesh.Triangles)))
		buf = binary.LittleEndian.AppendUint32(buf, image)
		var opaque uint32
		if s.Opaque {
			opaque = 1
		}
		buf = binary.LittleEndian.AppendUint32(buf, opaque)
	}

	for _, s := range surfaces {
		for i, p := range s.Mesh.Points {
			for _, v := range p {
				buf = binary.LittleEndian.AppendUint32(buf, math.Float32bits(v))
			}
			// Une surface sans coordonnées en reçoit de nulles : la page lit
			// toujours la même disposition, et le nuanceur ignore l'image.
			var uv [2]float32
			if i < len(s.UV) {
				uv = s.UV[i]
			}
			buf = binary.LittleEndian.AppendUint32(buf, math.Float32bits(uv[0]))
			buf = binary.LittleEndian.AppendUint32(buf, math.Float32bits(uv[1]))
		}
		for _, t := range s.Mesh.Triangles {
			for _, i := range t {
				buf = binary.LittleEndian.AppendUint32(buf, uint32(i)) // #nosec G115 -- indices positifs par construction.
			}
		}
	}
	_, err := w.Write(buf)
	return err
}
