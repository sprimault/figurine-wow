// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"image"
	"math"

	"github.com/sprimault/figurine-wow/internal/figurine"
	"github.com/sprimault/figurine-wow/internal/m2"
	"github.com/sprimault/figurine-wow/internal/stl"
)

// reliefKey identifie une carte : son image et le facteur de réduction.
type reliefKey struct {
	img  *image.NRGBA
	step int
}

// reliefs rend la carte de chaque surface, dans l'ordre de fig.Surfaces.
//
// Les surfaces qui partagent une image et une échelle partagent sa carte. Le
// groupement n'est pas qu'une économie : le voisinage se calcule sur la réunion
// de leurs régions, donc un bras et un torse peints par la même toile se voient
// l'un l'autre au lieu de se croire seuls au milieu du vide.
func reliefs(box *paintbox, fig *figurine.Figure, scale, voxel float64) []*stl.Height {
	group := map[reliefKey][]int{}
	missing := 0
	for i, s := range fig.Surfaces {
		img := box.imageOf(fig, s)
		if img == nil {
			missing++
			continue
		}
		b := img.Bounds()
		key := reliefKey{img, reduction(s, b.Dx(), b.Dy(), scale, voxel)}
		group[key] = append(group[key], i)
	}
	out := make([]*stl.Height, len(fig.Surfaces))
	lo, hi := 1<<30, 0
	for key, members := range group {
		h := carve(key, fig, members)
		for _, i := range members {
			out[i] = h
		}
		lo, hi = min(lo, key.step), max(hi, key.step)
	}
	if missing > 0 {
		logf("%d surfaces sans image sortent lisses : leur gravure manque", missing)
	}
	if len(group) > 0 {
		logf("gravure : %d cartes, réduction de %d à %d pixels par cellule", len(group), lo, hi)
	}
	return out
}

// carve tire la carte de relief d'un groupe de surfaces.
//
// Le jeu ne publie aucune carte de hauteur : celle-ci vient de la luminance de
// la texture. C'est une approximation, et elle tient à une habitude des
// graphistes plutôt qu'à une règle — l'ombrage est peint dans l'image, donc ce
// qui est sombre est ce qui s'enfonce.
func carve(key reliefKey, fig *figurine.Figure, members []int) *stl.Height {
	img := key.img
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	z := make([]float32, w*h)
	used := make([]float32, w*h)
	for y := range h {
		for x := range w {
			i := img.PixOffset(b.Min.X+x, b.Min.Y+y)
			p := img.Pix[i : i+4 : i+4]
			// Un pixel transparent n'est pas une image sombre : le
			// compter comme tel ferait croire à un creux au bord de
			// chaque découpe.
			if p[3] == 0 {
				continue
			}
			z[y*w+x] = luminance(p[0], p[1], p[2])
			used[y*w+x] = 1
		}
	}
	for _, i := range members {
		mark(used, w, h, fig.Surfaces[i])
	}
	z, used, w, h = shrinkBoth(z, used, w, h, key.step)
	return &stl.Height{W: w, H: h, Z: localContrast(z, used, w, h)}
}

// mark pose à 1 les pixels que les triangles d'une surface recouvrent.
//
// La boîte englobante ne suffirait pas : une toile de personnage pose ses
// régions en damier, et le rectangle qui les contient ramasse tout le vide
// entre elles. C'est ce vide qui tirait le voisinage vers le noir et ne
// laissait graver que des traits d'un pixel.
func mark(used []float32, w, h int, s figurine.Surface) {
	at := func(u, v float64) (int, int) {
		x := int(math.Floor(u*float64(w))) % w
		if x < 0 {
			x += w
		}
		y := int(math.Floor(v*float64(h))) % h
		if y < 0 {
			y += h
		}
		return x, y
	}
	for _, t := range s.Triangles {
		// Le triangle est rempli par balayage de sa boîte en
		// coordonnées de texture : les surfaces du jeu en ont des
		// milliers, et un remplissage exact coûterait plus que ce que
		// la moyenne qui suit en tirerait.
		lo, hi := t.UV[0], t.UV[0]
		for _, uv := range t.UV[1:] {
			lo[0], lo[1] = math.Min(lo[0], uv[0]), math.Min(lo[1], uv[1])
			hi[0], hi[1] = math.Max(hi[0], uv[0]), math.Max(hi[1], uv[1])
		}
		x0, y0 := at(lo[0], lo[1])
		x1, y1 := at(hi[0], hi[1])
		if x1 < x0 || y1 < y0 {
			continue
		}
		for y := y0; y <= y1 && y < h; y++ {
			for x := x0; x <= x1 && x < w; x++ {
				used[y*w+x] = 1
			}
		}
	}
}

// reduction rend de combien réduire une texture pour qu'il en reste deux
// pixels par cellule de la grille.
//
// Deux, parce qu'en deçà d'un pixel par cellule la grille lirait plusieurs
// fois le même point et au-delà de deux elle jetterait ce qu'on vient de
// calculer. Le produit de la densité par la cellule dit combien de pixels la
// texture pose sur une cellule ; le facteur les divise donc par deux, et les
// multiplier réduisait seize fois trop — assez pour moyenner tout motif avant
// que la grille ait eu la moindre chance de le rendre, ce qui faisait sortir
// une figurine lisse d'une texture riche.
func reduction(s figurine.Surface, w, h int, scale, voxel float64) int {
	return max(1, int(texelsPerMM(s, w, h, scale)*voxel/2))
}

// texelsPerMM estime combien de pixels de texture couvrent un millimètre de
// surface, une fois la figurine à son échelle.
//
// Le rapport se lit sur les facettes elles-mêmes : l'aire d'un triangle en
// millimètres carrés et celle du même triangle sur l'image donnent la taille
// d'un pixel sur la pièce. On somme les deux aires sur toute la surface plutôt
// que de moyenner des rapports, pour qu'une facette minuscule ou dégénérée ne
// pèse pas autant qu'une grande.
func texelsPerMM(s figurine.Surface, w, h int, scale float64) float64 {
	var area, uvArea float64
	for _, t := range s.Triangles {
		p, q, r := t.Points[0], t.Points[1], t.Points[2]
		area += 0.5 * norm(cross(q.Sub(p), r.Sub(p))) * scale * scale
		u1, v1 := t.UV[1][0]-t.UV[0][0], t.UV[1][1]-t.UV[0][1]
		u2, v2 := t.UV[2][0]-t.UV[0][0], t.UV[2][1]-t.UV[0][1]
		uvArea += 0.5 * math.Abs(u1*v2-u2*v1)
	}
	if area <= 0 || uvArea <= 0 {
		return 0
	}
	// uvArea est en carrés de la toile entière : la ramener en pixels.
	return math.Sqrt(uvArea * float64(w) * float64(h) / area)
}

// shrink réduit une carte en moyennant des blocs de k pixels de côté.
//
// Sans elle, la gravure est échantillonnée bien plus finement que la grille ne
// sait la rendre, et il n'en reste qu'une rugosité : un motif plus petit qu'une
// cellule ne devient pas un petit creux, il devient du bruit. Moyenner d'abord
// garde ce qui peut s'imprimer et jette le reste, au lieu de laisser la
// voxelisation trancher au hasard.
func shrink(z []float32, w, h, k int) ([]float32, int, int) {
	if k < 2 {
		return z, w, h
	}
	nw, nh := (w+k-1)/k, (h+k-1)/k
	out := make([]float32, nw*nh)
	for y := range nh {
		for x := range nw {
			var sum float32
			n := 0
			for dy := range k {
				sy := y*k + dy
				if sy >= h {
					break
				}
				for dx := range k {
					sx := x*k + dx
					if sx >= w {
						break
					}
					sum += z[sy*w+sx]
					n++
				}
			}
			out[y*nw+x] = sum / float32(n)
		}
	}
	return out, nw, nh
}

// cross rend le produit vectoriel de deux vecteurs.
func cross(a, b m2.Vec3) m2.Vec3 {
	return m2.Vec3{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

// norm rend la longueur d'un vecteur.
func norm(v m2.Vec3) float64 { return math.Sqrt(v.Dot(v)) }

// contrastRadii sont les rayons de voisinage, en pixels de la carte réduite.
//
// La carte étant ramenée à deux pixels par cellule, ces trois valeurs sont un
// millimètre, trois et neuf sur la figurine : la mesure est en millimètres de
// pièce, pas en pixels de texture.
//
// Trois échelles et non une, parce qu'un seul rayon ne grave jamais ce qu'on
// voit. Étroit, le voisinage d'un point au milieu d'un motif est le motif
// lui-même : l'écart est nul, seul le contour s'enfonce, et il ne reste qu'un
// réseau de filets d'un pixel — une carte blanche rayée de noir, invisible une
// fois imprimée. Large, on retombe sur la luminance brute et un cuir noir
// s'affaisse parce qu'il est noir. Les additionner donne les deux à la fois :
// le joint de plaque et le volume de la plaque.
var contrastRadii = []int{6, 20, 60}

// contrastWeights pondère chaque échelle, du détail vers le volume.
//
// Le volume pèse le plus lourd : c'est lui qui se voit à un mètre et qui
// survit à la buse, quand le filet le plus fin tient dans un cordon.
var contrastWeights = []float32{0.25, 0.35, 0.4}

// contrastGain multiplie l'écart au voisinage avant de le creuser.
//
// Les textures du jeu peignent des joints peu contrastés — un dixième de
// luminance sépare souvent une rainure de sa tôle. Sans gain, la gravure
// resterait sous le dixième de millimètre et l'imprimante ne la verrait pas.
const contrastGain = 5

// localContrast transforme une carte de clarté en carte de relief, en ne
// gardant que ce qui est plus sombre que son voisinage.
//
// La luminance brute dit « cette zone est sombre », ce qui tient autant à la
// couleur qu'au relief : un cuir noir se creuserait tout entier et un galon
// doré ressortirait en marche. Son écart au voisinage dit « ici il y a une
// arête », ce qui est exactement ce qu'on veut graver. Une pièce unie, claire
// ou sombre, sort alors lisse, et seuls ses joints s'enfoncent.
//
// used dit quels pixels appartiennent à une surface. Le voisinage ne compte
// que ceux-là : le vide d'une toile n'est pas une ombre, et le moyenner
// rendrait sombre tout ce qui le borde.
func localContrast(z, used []float32, w, h int) []float32 {
	out := make([]float32, len(z))
	for i := range out {
		out[i] = 1
	}
	for k, r := range contrastRadii {
		blur := weightedBlur(z, used, w, h, r)
		for i, v := range z {
			if used[i] == 0 {
				continue
			}
			// Seul ce qui est plus sombre que son voisinage creuse :
			// un point plus clair ne remonte pas la surface, sans
			// quoi la gravure fabriquerait des bosses, donc des
			// surplombs.
			if d := (blur[i] - v) * contrastGain * contrastWeights[k]; d > 0 {
				out[i] -= d
			}
		}
	}
	for i, v := range out {
		switch {
		case v < 0:
			out[i] = 0
		case v > 1:
			out[i] = 1
		}
	}
	return stretch(out)
}

// stretch redistribue les creux d'une carte pour qu'ils occupent toute la
// plage, en égalisant leur histogramme.
//
// Une carte brute ne creuse en moyenne que d'un cinquième de l'amplitude, soit
// un huitième de millimètre quand on grave à 0,6 : deux fois et demie moins
// qu'une cellule de la grille, donc le relief se perd dans l'interpolation du
// champ de distance au lieu d'y entrer. Il faut donc remonter les creux.
//
// Mais pas en forçant une pente : une courbe raide sature, la carte devient
// noire et blanche, et la gravure ne fait plus que des marches — de grandes
// régions reculent en bloc, ce qui rogne la silhouette sans rien modeler. Le
// relief vient de l'écart d'un point au suivant, jamais de la profondeur
// moyenne.
//
// L'égalisation répond aux deux : elle étale la masse de la distribution au
// lieu de ses extrêmes, donc elle remonte le creux moyen tout en gardant ses
// dégradés, et chaque carte occupe sa plage entière quelle que soit la pièce.
// C'est ce qui remet à niveau les textures ternes — un bracelet ne lisait que
// six centièmes de creux là où un torse en lisait six dixièmes.
//
// Le dernier huitième est écarté du compte : il ne porte que les quelques
// pixels les plus sombres, et les laisser fixer l'échelle rendrait la carte
// dépendante d'un accident de la texture.
func stretch(z []float32) []float32 {
	hist := make([]int, bins)
	for _, v := range z {
		hist[bin(v)]++
	}
	// Le compte part après la première classe, et c'est ce qui garde une
	// pièce unie intacte : les points sans creux y pèsent souvent la moitié
	// de la carte, et les inclure porterait un aplat entier au fond de la
	// plage — la pièce maigrirait de toute l'amplitude sans gagner un seul
	// motif.
	flat := float32(hist[0])
	total := float32(len(z)) - flat
	if total <= 0 {
		return z
	}
	cdf := make([]float32, bins)
	var seen float32
	for i := 1; i < bins; i++ {
		seen += float32(hist[i])
		cdf[i] = seen / total
	}
	for i, v := range z {
		z[i] = 1 - cdf[bin(v)]
	}
	return z
}

// bins est le nombre de classes de l'histogramme d'égalisation.
//
// Deux cent cinquante-six, soit la résolution d'une texture en huit bits :
// davantage découperait une précision que l'image n'a pas.
const bins = 256

// bin range une hauteur dans sa classe de creux, de la surface au fond.
func bin(v float32) int {
	return min(max(int((1-v)*(bins-1)), 0), bins-1)
}

// weightedBlur moyenne chaque point sur un carré de côté 2r+1, en ne comptant
// que les points de poids non nul.
func weightedBlur(z, used []float32, w, h, r int) []float32 {
	num, den := boxBlur(mul(z, used), w, h, r), boxBlur(used, w, h, r)
	out := make([]float32, len(z))
	for i := range out {
		if den[i] > 0 {
			out[i] = num[i] / den[i]
		}
	}
	return out
}

// mul rend le produit terme à terme de deux cartes.
func mul(a, b []float32) []float32 {
	out := make([]float32, len(a))
	for i := range a {
		out[i] = a[i] * b[i]
	}
	return out
}

// shrinkBoth réduit une carte et son masque du même facteur.
//
// Le masque se moyenne comme le reste : un pixel du bord vaut alors la part de
// surface qu'il recouvre, ce qui pondère le voisinage au lieu de trancher.
func shrinkBoth(z, used []float32, w, h, k int) ([]float32, []float32, int, int) {
	nz, nw, nh := shrink(z, w, h, k)
	nu, _, _ := shrink(used, w, h, k)
	return nz, nu, nw, nh
}

// boxBlur somme chaque point sur un carré de côté 2r+1 puis divise par le
// nombre de points, en deux passes.
//
// Séparer les deux axes change un coût en r² par point en un coût en r : sur
// une toile de personnage, la différence se compte en secondes.
func boxBlur(z []float32, w, h, r int) []float32 {
	tmp := make([]float32, len(z))
	for y := range h {
		for x := range w {
			var sum float32
			n := 0
			for d := -r; d <= r; d++ {
				if i := x + d; i >= 0 && i < w {
					sum += z[y*w+i]
					n++
				}
			}
			tmp[y*w+x] = sum / float32(n)
		}
	}
	out := make([]float32, len(z))
	for y := range h {
		for x := range w {
			var sum float32
			n := 0
			for d := -r; d <= r; d++ {
				if j := y + d; j >= 0 && j < h {
					sum += tmp[j*w+x]
					n++
				}
			}
			out[y*w+x] = sum / float32(n)
		}
	}
	return out
}

// luminance rend la clarté perçue d'un pixel, de 0 à 1.
//
// Les coefficients sont ceux de la recommandation UIT-R BT.601, que l'œil suit
// de près : le vert pèse six fois le bleu. Prendre une moyenne simple
// creuserait un aplat bleu autant qu'un noir.
func luminance(r, g, b uint8) float32 {
	return float32(299*int(r)+587*int(g)+114*int(b)) / 255000
}
