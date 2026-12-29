// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

// Package blizzard interroge l'API Profile de Battle.net.
package blizzard

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"
)

// Game décrit une édition du jeu : son espace de noms côté API et son nom de
// produit côté fichiers.
type Game struct {
	Infix     string
	Product   string
	Realmless bool
}

// Games liste les éditions prises en charge, par nom d'option.
var Games = map[string]Game{
	"retail":      {Infix: "", Product: "wow"},
	"classic":     {Infix: "classic-", Product: "wow_classic"},
	"era":         {Infix: "classic1x-", Product: "wow_classic_era"},
	"anniversary": {Infix: "classicann-", Product: "wow_anniversary"},
	"forever":     {Infix: "forever-", Product: "wowf", Realmless: true},
}

// ErrNotFound couvre un personnage inconnu comme une route que l'édition ne
// publie pas : l'API ne les distingue pas.
var ErrNotFound = errors.New("personnage introuvable")

// Client interroge l'API d'une région. APIURL et TokenURL ne changent que dans
// les tests.
type Client struct {
	HTTP     *http.Client
	ID       string
	Secret   string
	Region   string
	APIURL   string
	TokenURL string

	token string
}

// NewClient prépare un client ; le jeton n'est demandé qu'au premier appel.
func NewClient(id, secret, region string) *Client {
	// #nosec G101 -- adresse publique du service, aucun secret ici.
	return &Client{
		HTTP:     &http.Client{Timeout: 30 * time.Second},
		ID:       id,
		Secret:   secret,
		Region:   region,
		APIURL:   "https://" + region + ".api.blizzard.com",
		TokenURL: "https://oauth.battle.net/token",
	}
}

// named est la forme que l'API donne à presque toutes ses références.
type named struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// typed est une énumération de l'API, dont seul le code est stable d'une langue
// à l'autre.
type typed struct {
	Type string `json:"type"`
}

// appearance est la réponse de la route /appearance, réduite à ce qui a une
// forme.
type appearance struct {
	Race           named `json:"playable_race"`
	Class          named `json:"playable_class"`
	Gender         typed `json:"gender"`
	Customizations []struct {
		Option named `json:"option"`
		Choice named `json:"choice"`
	} `json:"customizations"`
	Items []struct {
		ID                int `json:"id"`
		Slot              int `json:"internal_slot_id"`
		Modifier          int `json:"item_appearance_modifier_id"`
		SecondaryID       int `json:"secondary_id"`
		SecondaryModifier int `json:"secondary_item_appearance_modifier_id"`
	} `json:"items"`
}

// profile est la réponse de la route du personnage.
type profile struct {
	Race   named `json:"race"`
	Class  named `json:"character_class"`
	Gender typed `json:"gender"`
}

// equipment est la réponse de la route /equipment.
type equipment struct {
	Items []struct {
		Item       named `json:"item"`
		Slot       typed `json:"slot"`
		Appearance int   `json:"modified_appearance_id"`
		Transmog   *struct {
			Item       named `json:"item"`
			Appearance int   `json:"item_modified_appearance_id"`
		} `json:"transmog"`
	} `json:"equipped_items"`
}

// ClassHunter est la seule classe à avoir un familier de combat ; les autres
// n'ont pas la route.
const ClassHunter = 3

// hunterPets est la réponse de la route /hunter-pets. Les deux drapeaux sont
// absents du JSON quand ils sont faux.
type hunterPets struct {
	Pets []struct {
		Creature named  `json:"creature"`
		Display  named  `json:"creature_display"`
		Summoned bool   `json:"is_summoned"`
		Name     string `json:"name"`
	} `json:"hunter_pets"`
}

// Les emplacements de l'API, dans la numérotation du client du jeu.
var slotByType = map[string]int{
	"HEAD": SlotHead, "SHOULDER": SlotShoulder, "SHIRT": SlotShirt, "CHEST": SlotChest,
	"WAIST": SlotWaist, "LEGS": SlotLegs, "FEET": SlotFeet, "WRIST": SlotWrist,
	"HANDS": SlotHands, "BACK": SlotBack, "MAIN_HAND": SlotMainHand,
	"OFF_HAND": SlotOffHand, "TABARD": SlotTabard,
	// Les éditions Classic servent l'arme à distance sous deux noms selon
	// qu'elle se tient à gauche ou à droite ; l'emplacement est le même.
	"RANGED": SlotRanged, "RANGED_RIGHT": SlotRanged,
}

// route construit l'adresse d'un personnage. Une édition sans royaume le
// désigne par son prénom et son nom, joints par un tiret.
func route(g Game, name, realm string) string {
	path := "/profile/wow/character/"
	if g.Realmless {
		return path + url.PathEscape(strings.Join(strings.Fields(strings.ToLower(name)), "-"))
	}
	return path + url.PathEscape(RealmSlug(realm)) + "/" + url.PathEscape(strings.ToLower(name))
}

// Character récupère l'apparence d'un personnage. Quand l'édition du jeu ne
// publie pas l'apparence détaillée, le profil et l'équipement prennent le
// relais et Partial vaut true : visage et coiffure restent alors inconnus.
func (c *Client) Character(ctx context.Context, game, name, realm string) (*Character, error) {
	g, ok := Games[game]
	if !ok {
		return nil, fmt.Errorf("jeu inconnu : %s", game)
	}
	path := route(g, name, realm)
	ns := "profile-" + g.Infix + c.Region
	ch := &Character{Name: name, Realm: realm, Game: game, Region: c.Region}

	var a appearance
	err := c.get(ctx, path+"/appearance", ns, &a)
	if err == nil && a.Race.ID != 0 {
		ch.Race, ch.Class, ch.Female = a.Race.ID, a.Class.ID, a.Gender.Type == "FEMALE"
		for _, cu := range a.Customizations {
			ch.Choices = append(ch.Choices, Choice{Option: cu.Option.ID, Choice: cu.Choice.ID, Label: cu.Option.Name})
		}
		for _, it := range a.Items {
			ch.Items = append(ch.Items, Item{
				Slot: it.Slot + 1, ID: it.ID, Modifier: it.Modifier,
				LeftID: it.SecondaryID, LeftModifier: it.SecondaryModifier,
			})
		}
		return ch, nil
	}
	if err != nil && !errors.Is(err, ErrNotFound) {
		return nil, err
	}

	var p profile
	if err := c.get(ctx, path, ns, &p); err != nil {
		return nil, c.hint(err, g)
	}
	var e equipment
	if err := c.get(ctx, path+"/equipment", ns, &e); err != nil {
		return nil, err
	}
	ch.Race, ch.Class, ch.Female, ch.Partial = p.Race.ID, p.Class.ID, p.Gender.Type == "FEMALE", true
	for _, it := range e.Items {
		slot, ok := slotByType[it.Slot.Type]
		if !ok {
			continue
		}
		item := Item{Slot: slot, ID: it.Item.ID, Appearance: it.Appearance}
		if it.Transmog != nil && it.Transmog.Item.ID != 0 {
			item.ID, item.Appearance = it.Transmog.Item.ID, it.Transmog.Appearance
		}
		ch.Items = append(ch.Items, item)
	}
	return ch, nil
}

// Pet cherche le familier de sortie d'un chasseur et l'ajoute à la fiche.
//
// Une autre classe n'a pas la route : rien n'est demandé et rien n'est rendu.
// Un chasseur dont aucun familier n'est de sortie n'est pas une erreur non
// plus — en jeu, il n'a rien à côté de lui, et la figurine le suit. L'appelant
// distingue les deux : erreur rendue d'un côté, Pet laissé nil de l'autre.
//
// L'écurie compte jusqu'à seize bêtes, dont cinq actives ; une seule est
// invoquée, et c'est elle qu'on voit.
func (c *Client) Pet(ctx context.Context, ch *Character) error {
	g, ok := Games[ch.Game]
	if !ok {
		return fmt.Errorf("jeu inconnu : %s", ch.Game)
	}
	if ch.Class != ClassHunter {
		return nil
	}
	var pets hunterPets
	path := route(g, ch.Name, ch.Realm) + "/hunter-pets"
	if err := c.get(ctx, path, "profile-"+g.Infix+c.Region, &pets); err != nil {
		return err
	}
	for _, p := range pets.Pets {
		if p.Summoned && p.Display.ID != 0 {
			ch.Pet = &Pet{Display: p.Display.ID, Name: p.Name, Species: p.Creature.Name}
			return nil
		}
	}
	return nil
}

// hint nomme les pistes qui restent quand un personnage est introuvable, une
// par ligne : le message est lu dans un terminal, et quatre causes sur une
// seule ligne ne se lisent pas.
//
// Un 404 ne veut pas dire que le personnage n'existe pas. Des personnages
// visibles dans l'interface du jeu, et connectables, en rendent un. L'API ne
// dit pas lequel des cas s'applique, donc ils se disent tous — sans seuil de
// niveau, qu'aucune source officielle ne publie et qu'un chiffre inventé ferait
// passer pour une règle.
//
// La piste de la région ne s'ajoute que sur une édition sans royaume. Ailleurs,
// un nom de royaume mal orthographié est la première cause et l'appelant la
// voit dans l'URL ; là il n'y a rien à relire, et la région est muette : l'API
// en exige une dans son espace de noms et ne sert pas les mêmes données de
// l'une à l'autre.
func (c *Client) hint(err error, g Game) error {
	if !errors.Is(err, ErrNotFound) {
		return err
	}
	err = fmt.Errorf("%w\n  l'API ne publie pas tous les personnages qu'on voit en jeu : niveau trop bas, "+
		"création jamais suivie d'une déconnexion, nom changé depuis peu", err)
	if g.Realmless {
		err = fmt.Errorf("%w\n  cette édition n'a pas de royaume, reste la région : -region %s", err, c.Region)
	}
	return err
}

// get lit une route du profil dans l'espace de noms donné.
func (c *Client) get(ctx context.Context, path, namespace string, out any) error {
	if c.token == "" {
		if err := c.authenticate(ctx); err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.APIURL+path+"?locale=fr_FR", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Battlenet-Namespace", namespace)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusOK:
		return json.NewDecoder(resp.Body).Decode(out)
	case http.StatusNotFound, http.StatusForbidden:
		// L'API répond 403 aussi bien pour un personnage inconnu que pour
		// une route absente de l'édition demandée.
		return fmt.Errorf("%w (%s, %s, HTTP %d)", ErrNotFound, path, namespace, resp.StatusCode)
	}
	return fmt.Errorf("API Blizzard : HTTP %d sur %s", resp.StatusCode, path)
}

// authenticate obtient un jeton d'application, sans compte joueur.
func (c *Client) authenticate(ctx context.Context) error {
	body := strings.NewReader("grant_type=client_credentials")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.TokenURL, body)
	if err != nil {
		return err
	}
	req.SetBasicAuth(c.ID, c.Secret)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("authentification Blizzard refusée (HTTP %d) : vérifier l'identifiant et le secret", resp.StatusCode)
	}
	var t struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&t); err != nil {
		return err
	}
	c.token = t.AccessToken
	return nil
}

// RealmSlug convertit un nom de royaume affiché en jeu vers sa forme d'URL.
//
// Les accents sont conservés. L'API les garde dans ses slugs : « La Croisade
// écarlate » s'y adresse par « la-croisade-écarlate », et la forme dépliée rend
// 404 sur la route du personnage comme sur celle du royaume.
func RealmSlug(realm string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(realm)) {
		switch {
		case unicode.IsLetter(r), unicode.IsDigit(r), r == '-':
			b.WriteRune(r)
		case unicode.IsSpace(r):
			b.WriteByte('-')
		}
	}
	return b.String()
}
