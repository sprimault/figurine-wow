// Copyright 2026 Stéphane Primault <sprimault@users.noreply.github.com>
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"time"

	"github.com/sprimault/figurine-wow/internal/viewer"
)

// serve ouvre la page sur une adresse locale et attend l'interruption.
//
// L'écoute est sur 127.0.0.1 et non sur toutes les interfaces : la page montre
// le personnage de quelqu'un, et rien n'oblige à l'offrir au réseau du logement
// ou de l'entreprise. Le port est laissé au système — un port fixe se heurterait
// à ce qui tourne déjà, et l'adresse est de toute façon à lire dans le terminal.
func serve(ctx context.Context, fig viewer.Figure) error {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	srv := &http.Server{
		Handler:           viewer.Handler(fig),
		ReadHeaderTimeout: 5 * time.Second,
	}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()

	logf("page : http://%s — Ctrl+C pour fermer", ln.Addr())
	select {
	case err := <-done:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
	}

	stop, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	return srv.Shutdown(stop)
}
