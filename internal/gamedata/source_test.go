// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

package gamedata

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// service imite wago.tools et compte les demandes, pour voir le cache agir.
type service struct {
	*httptest.Server
	calls map[string]int
}

// newService ne connaît qu'une version, une table et un fichier.
func newService(t *testing.T) *service {
	t.Helper()
	s := &service{calls: map[string]int{}}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.calls[r.URL.Path]++
		switch r.URL.Path {
		case "/api/builds/wow/latest":
			_, _ = fmt.Fprint(w, `{"version":"12.1.0.70000"}`)
		case "/db2/Item/csv":
			_, _ = fmt.Fprint(w, "ID,Name_lang,InventoryType\n10,\"Heaume, dit \"\"le vieux\"\"\",1\n11,,20\n")
		case "/api/casc/42":
			_, _ = fmt.Fprint(w, "modèle")
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(s.Close)
	return s
}

// TestTable lit des colonnes dans un ordre différent de celui du fichier, à côté
// d'un texte à guillemets et virgules.
func TestTable(t *testing.T) {
	src, err := Open(context.Background(), "wow", "", t.TempDir(), newService(t).URL, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	err = src.Table(context.Background(), "Item", []string{"InventoryType", "ID"}, func(r Row) {
		got = append(got, fmt.Sprint(r))
	})
	if err != nil {
		t.Fatal(err)
	}
	if s := strings.Join(got, " "); s != "[1 10] [20 11]" {
		t.Errorf("lignes %s", s)
	}
}

// TestMissingTable sépare la table facultative absente de la table exigée.
func TestMissingTable(t *testing.T) {
	src, err := Open(context.Background(), "wow", "", t.TempDir(), newService(t).URL, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	visit := func(Row) { t.Error("aucune ligne n'était attendue") }
	if err := src.OptionalTable(context.Background(), "Absente", nil, visit); err != nil {
		t.Errorf("table facultative : %v", err)
	}
	if err := src.Table(context.Background(), "Absente", nil, visit); err == nil {
		t.Error("une table exigée et absente doit échouer")
	}
	if err := src.Table(context.Background(), "Item", []string{"Inconnue"}, visit); err == nil {
		t.Error("une colonne absente doit échouer")
	}
}

// TestCache vérifie qu'un fichier n'est demandé qu'une fois par version.
func TestCache(t *testing.T) {
	s, dir := newService(t), t.TempDir()
	for range 2 {
		src, err := Open(context.Background(), "wow", "", dir, s.URL, t.Logf)
		if err != nil {
			t.Fatal(err)
		}
		data, err := src.File(context.Background(), 42)
		if err != nil || string(data) != "modèle" {
			t.Fatalf("fichier %q, %v", data, err)
		}
	}
	if n := s.calls["/api/casc/42"]; n != 1 {
		t.Errorf("%d téléchargements", n)
	}
}
