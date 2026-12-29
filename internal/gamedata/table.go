// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

package gamedata

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"
)

// Row est une ligne de table, limitée aux colonnes demandées et dans le même
// ordre.
type Row []int

// Decimal est une ligne dont les colonnes sont lues avec leur partie
// fractionnaire. Table refuse une virgule et c'est voulu : un identifiant qui
// en porte une signale une colonne mal nommée. Une échelle, elle, en a une.
type Decimal []float64

// Table parcourt une table du jeu et transmet à visit les colonnes demandées.
// La tranche est réutilisée d'une ligne à l'autre.
func (s *Source) Table(ctx context.Context, name string, columns []string, visit func(Row)) error {
	row := make(Row, len(columns))
	return s.scan(ctx, name, columns, func(fields []string) error {
		for i, f := range fields {
			n, err := strconv.Atoi(f)
			if err != nil {
				return fmt.Errorf("%s : %q n'est pas un entier", columns[i], f)
			}
			row[i] = n
		}
		visit(row)
		return nil
	})
}

// Decimals lit les mêmes tables que Table, en gardant la partie fractionnaire :
// c'est ce qu'il faut pour une échelle, et pour l'identifiant qui l'accompagne
// dans la même ligne.
func (s *Source) Decimals(ctx context.Context, name string, columns []string, visit func(Decimal)) error {
	row := make(Decimal, len(columns))
	return s.scan(ctx, name, columns, func(fields []string) error {
		for i, f := range fields {
			n, err := strconv.ParseFloat(f, 64)
			if err != nil {
				return fmt.Errorf("%s : %q n'est pas un nombre", columns[i], f)
			}
			row[i] = n
		}
		visit(row)
		return nil
	})
}

// OptionalTable ignore une table que l'édition du jeu ne contient pas.
func (s *Source) OptionalTable(ctx context.Context, name string, columns []string, visit func(Row)) error {
	err := s.Table(ctx, name, columns, visit)
	if errors.Is(err, errAbsent) {
		s.Log("table %s absente de la version %s", name, s.Version)
		return nil
	}
	return err
}

// scan télécharge une table et transmet à visit les colonnes demandées, encore
// brutes. La tranche est réutilisée d'une ligne à l'autre ; seule la conversion
// distingue Table de Decimals.
func (s *Source) scan(ctx context.Context, name string, columns []string, visit func([]string) error) error {
	data, err := s.cached(ctx, name+".csv", "/db2/"+name+"/csv?build="+s.Version)
	if err != nil {
		return fmt.Errorf("table %s : %w", name, err)
	}
	if err := readTable(data, columns, visit); err != nil {
		return fmt.Errorf("table %s : %w", name, err)
	}
	return nil
}

// readTable lit un CSV dont seules quelques colonnes intéressent l'appelant.
func readTable(data []byte, columns []string, visit func([]string) error) error {
	r := csv.NewReader(bytes.NewReader(data))
	r.ReuseRecord = true
	r.LazyQuotes = true
	header, err := r.Read()
	if err != nil {
		return err
	}
	at := make([]int, len(columns))
	for i, c := range columns {
		at[i] = -1
		for j, h := range header {
			if h == c {
				at[i] = j
			}
		}
		if at[i] < 0 {
			return fmt.Errorf("colonne %s introuvable", c)
		}
	}
	fields := make([]string, len(columns))
	for {
		rec, err := r.Read()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		for i, j := range at {
			fields[i] = rec[j]
		}
		if err := visit(fields); err != nil {
			return err
		}
	}
}
