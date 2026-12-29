// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

package blizzard

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestRealmSlug vérifie que les accents sont conservés, les espaces changés en
// tirets et la ponctuation retirée.
//
// La version précédente dépliait les accents et ce test l'affirmait : les deux
// étaient faux, et aucune entrée fabriquée ne pouvait le dire. L'index des
// royaumes donne « La Croisade écarlate », id 1086, slug « la-croisade-écarlate » ;
// la forme dépliée rend 404 jusque sur la route du royaume.
func TestRealmSlug(t *testing.T) {
	for in, want := range map[string]string{
		"La Croisade écarlate": "la-croisade-écarlate",
		"Kirin Tor":            "kirin-tor",
		"Kael'thas":            "kaelthas",
		"Chants éternels":      "chants-éternels",
	} {
		if got := RealmSlug(in); got != want {
			t.Errorf("%s : %s, attendu %s", in, got, want)
		}
	}
}

// client branche un Client sur un serveur qui ne connaît que les routes données
// et répond 403 au reste, comme l'API réelle.
func client(t *testing.T, routes map[string]string) *Client {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			if id, secret, _ := r.BasicAuth(); id != "id" || secret != "secret" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Write([]byte(`{"access_token":"jeton"}`))
			return
		}
		body, ok := routes[r.Header.Get("Battlenet-Namespace")+" "+r.URL.EscapedPath()]
		if !ok || r.Header.Get("Authorization") != "Bearer jeton" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Write([]byte(body))
	}))
	t.Cleanup(s.Close)
	c := NewClient("id", "secret", "eu")
	c.APIURL, c.TokenURL = s.URL, s.URL+"/token"
	return c
}

// TestForeverAppearance vérifie l'adresse sans royaume de Forever et la
// numérotation des emplacements.
func TestForeverAppearance(t *testing.T) {
	c := client(t, map[string]string{
		"profile-forever-eu /profile/wow/character/orl%C3%A9me-givrelune/appearance": `{
			"playable_race":{"id":2},"playable_class":{"id":3},"gender":{"type":"FEMALE"},
			"customizations":[{"option":{"id":19,"name":"Visage"},"choice":{"id":400}}],
			"items":[{"id":12,"internal_slot_id":2,"item_appearance_modifier_id":1,"secondary_id":13}]}`,
	})
	ch, err := c.Character(context.Background(), "forever", "Orléme Givrelune", "")
	if err != nil {
		t.Fatal(err)
	}
	if ch.Race != 2 || !ch.Female || ch.Partial || len(ch.Choices) != 1 {
		t.Errorf("personnage %+v", ch)
	}
	if want := (Item{Slot: SlotShoulder, ID: 12, Modifier: 1, LeftID: 13}); ch.Items[0] != want {
		t.Errorf("objet %+v", ch.Items[0])
	}
}

// TestRealmlessHint vérifie qu'un personnage introuvable sur une édition sans
// royaume oriente vers la région, et que la piste ne s'ajoute pas ailleurs : là
// où un royaume existe, c'est lui qu'on relit d'abord, et l'URL le montre.
func TestRealmlessHint(t *testing.T) {
	c := client(t, nil)
	_, err := c.Character(context.Background(), "forever", "Prénom Nom", "")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("erreur %v", err)
	}
	if !strings.Contains(err.Error(), "-region eu") {
		t.Errorf("la piste de la région manque : %v", err)
	}
	_, err = c.Character(context.Background(), "era", "Prénom", "Royaume")
	if strings.Contains(err.Error(), "-region") {
		t.Errorf("piste hors propos là où un royaume se relit : %v", err)
	}
}

// TestNotFoundNamesItsCauses garde ce qu'un 404 ne dit pas de lui-même : le
// personnage peut exister, s'afficher dans l'interface du jeu et accepter la
// connexion. Sans ces causes, le joueur relit un nom qui est juste.
func TestNotFoundNamesItsCauses(t *testing.T) {
	c := client(t, nil)
	for _, game := range []string{"forever", "era"} {
		t.Run(game, func(t *testing.T) {
			_, err := c.Character(context.Background(), game, "Prénom", "Royaume")
			if !errors.Is(err, ErrNotFound) {
				t.Fatalf("erreur %v", err)
			}
			for _, cause := range []string{"niveau trop bas", "déconnexion", "nom changé"} {
				if !strings.Contains(err.Error(), cause) {
					t.Errorf("cause « %s » absente : %v", cause, err)
				}
			}
		})
	}
}

// TestHunterPet vérifie qu'une écurie entière se réduit au familier invoqué.
// Les drapeaux sont absents du JSON quand ils sont faux : cinq bêtes actives et
// une seule de sortie, c'est le cas ordinaire d'un chasseur.
func TestHunterPet(t *testing.T) {
	const path = "profile-eu /profile/wow/character/royaume/orladem"
	c := client(t, map[string]string{
		path:                `{"race":{"id":4},"character_class":{"id":3},"gender":{"type":"MALE"}}`,
		path + "/equipment": `{"equipped_items":[]}`,
		path + "/hunter-pets": `{"hunter_pets":[
			{"creature":{"id":1,"name":"Loup"},"creature_display":{"id":11},"is_active":true,"slot":1},
			{"creature":{"id":2,"name":"Chat"},"creature_display":{"id":22},"is_active":true,"is_summoned":true,"slot":0},
			{"creature":{"id":3,"name":"Ours"},"creature_display":{"id":33},"slot":2}]}`,
	})
	ch, err := c.Character(context.Background(), "retail", "Orladem", "Royaume")
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Pet(context.Background(), ch); err != nil {
		t.Fatalf("Pet : %v", err)
	}
	if ch.Pet == nil {
		t.Fatal("aucun familier retenu")
	}
	if ch.Pet.Display != 22 || ch.Pet.Species != "Chat" {
		t.Errorf("familier %+v, attendu celui qui est invoqué", ch.Pet)
	}
}

// TestPetOnlyForHunters vérifie qu'une autre classe n'interroge pas la route :
// le serveur d'essai ne la sert pas, et pourtant rien n'échoue.
func TestPetOnlyForHunters(t *testing.T) {
	const path = "profile-eu /profile/wow/character/royaume/orladem"
	c := client(t, map[string]string{
		path:                `{"race":{"id":4},"character_class":{"id":8},"gender":{"type":"MALE"}}`,
		path + "/equipment": `{"equipped_items":[]}`,
	})
	ch, err := c.Character(context.Background(), "retail", "Orladem", "Royaume")
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Pet(context.Background(), ch); err != nil {
		t.Errorf("une classe sans familier ne devrait rien demander : %v", err)
	}
	if ch.Pet != nil {
		t.Errorf("familier rendu à une autre classe : %+v", ch.Pet)
	}
}

// TestFallbackToEquipment prive l'édition de la route /appearance : l'objet
// transmogrifié prime, les bijoux sont ignorés.
func TestFallbackToEquipment(t *testing.T) {
	const path = "profile-classic1x-eu /profile/wow/character/sulfuron/orladem"
	c := client(t, map[string]string{
		path: `{"race":{"id":8},"character_class":{"id":8},"gender":{"type":"MALE"}}`,
		path + "/equipment": `{"equipped_items":[
			{"item":{"id":5},"slot":{"type":"HEAD"},"transmog":{"item":{"id":6},"item_modified_appearance_id":77}},
			{"item":{"id":9},"slot":{"type":"TRINKET_1"}}]}`,
	})
	ch, err := c.Character(context.Background(), "era", "Orladem", "Sulfuron")
	if err != nil {
		t.Fatal(err)
	}
	if !ch.Partial || len(ch.Items) != 1 || ch.Items[0] != (Item{Slot: SlotHead, ID: 6, Appearance: 77}) {
		t.Errorf("personnage %+v", ch)
	}
	if _, err := c.Character(context.Background(), "era", "Inconnu", "Sulfuron"); !errors.Is(err, ErrNotFound) {
		t.Errorf("personnage inconnu : %v", err)
	}
}
