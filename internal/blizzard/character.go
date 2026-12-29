// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

package blizzard

import "strconv"

// Emplacements d'équipement, numérotés comme dans le client du jeu.
const (
	SlotHead     = 1
	SlotNeck     = 2
	SlotShoulder = 3
	SlotShirt    = 4
	SlotChest    = 5
	SlotWaist    = 6
	SlotLegs     = 7
	SlotFeet     = 8
	SlotWrist    = 9
	SlotHands    = 10
	SlotFinger1  = 11
	SlotFinger2  = 12
	SlotTrinket1 = 13
	SlotTrinket2 = 14
	SlotBack     = 15
	SlotMainHand = 16
	SlotOffHand  = 17
	// SlotRanged n'existe que dans les éditions Classic, où l'arc, l'arme à
	// feu et l'arbalète ont leur emplacement propre. Retail l'a fondu dans la
	// main droite.
	SlotRanged = 18
	SlotTabard = 19
)

// slotNames nomme les emplacements pour ce qui s'affiche. Un numéro seul
// n'apprend rien à qui compare la figurine à son écran.
var slotNames = map[int]string{
	SlotHead:     "casque",
	SlotShoulder: "épaulières",
	SlotShirt:    "chemise",
	SlotChest:    "plastron",
	SlotWaist:    "ceinture",
	SlotLegs:     "pantalon",
	SlotFeet:     "bottes",
	SlotWrist:    "bracelets",
	SlotHands:    "gants",
	SlotBack:     "cape",
	SlotMainHand: "main droite",
	SlotOffHand:  "main gauche",
	SlotRanged:   "arme à distance",
	SlotTabard:   "tabard",
}

// SlotName nomme un emplacement, ou rend son numéro s'il est inconnu : une
// édition peut en servir un que cette table ignore, et le taire vaudrait moins
// que de l'afficher brut.
func SlotName(slot int) string {
	if name, ok := slotNames[slot]; ok {
		return name
	}
	return "emplacement " + strconv.Itoa(slot)
}

// Character est la fiche d'un personnage, telle qu'elle s'enregistre et se
// relit.
type Character struct {
	Name    string   `json:"nom"`
	Realm   string   `json:"royaume,omitempty"`
	Game    string   `json:"jeu"`
	Region  string   `json:"region"`
	Race    int      `json:"race"`
	Class   int      `json:"classe"`
	Female  bool     `json:"feminin"`
	Partial bool     `json:"partiel,omitempty"`
	Choices []Choice `json:"personnalisation"`
	Items   []Item   `json:"equipement"`
	Pet     *Pet     `json:"familier,omitempty"`

	// Les trois champs de silhouette ne viennent pas de l'API, qui ne publie
	// nulle part qu'un joueur masque son casque ou sa cape : le réglage est
	// local au client, et la pièce masquée figure dans l'apparence comme les
	// autres. Vérifié sur les trois routes du profil — la racine, l'apparence
	// et l'équipement —, où seule la transmogrification se lit.
	//
	// Ils sont donc dans la fiche pour que la réponse ne se redonne qu'une
	// fois : un drapeau se retape à chaque lancement, une clé de la fiche se
	// relit avec elle.
	NoHelmet  bool `json:"sans_casque,omitempty"`
	NoCloak   bool `json:"sans_cape,omitempty"`
	NoWeapons bool `json:"sans_armes,omitempty"`

	// FallbackRace désigne la race dont le personnage emprunte les modèles
	// d'objet quand la sienne n'en a pas.
	//
	// Une édition qui ajoute une race lui donne son propre corps, sans dire de
	// laquelle elle s'inspire : ni colonne parente dans ChrRaces, ni repli dans
	// ChrModel, ni fichier de corps partagé. Les objets, eux, ne portent de
	// modèle que pour les races d'origine, si bien qu'un casque disparaît faute
	// de déclinaison. La ressemblance se voit à l'écran et nulle part dans les
	// tables : c'est donc au joueur de la déclarer, une fois.
	FallbackRace int `json:"race_de_repli,omitempty"`
}

// Pet est le familier qu'un chasseur a de sortie. Display suffit à retrouver le
// modèle ; Name et Species ne servent qu'à relire la fiche, et à en changer.
type Pet struct {
	Display int    `json:"affichage"`
	Name    string `json:"nom,omitempty"`
	Species string `json:"espece,omitempty"`
}

// Choice est un réglage de l'écran de création : une option et la valeur
// retenue.
type Choice struct {
	Option int    `json:"option"`
	Choice int    `json:"choix"`
	Label  string `json:"libelle,omitempty"`
}

// Item est un objet porté, apparence transmogrifiée comprise.
type Item struct {
	Slot     int `json:"emplacement"`
	ID       int `json:"objet"`
	Modifier int `json:"variante,omitempty"`
	// Appearance désigne directement une ligne d'ItemModifiedAppearance.
	Appearance int `json:"apparence,omitempty"`
	// Épaulière gauche, quand elle diffère de la droite.
	LeftID       int `json:"objet_gauche,omitempty"`
	LeftModifier int `json:"variante_gauche,omitempty"`
}
