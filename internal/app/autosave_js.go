//go:build js

/*
 * autosave_js.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package app

import (
	"net/http"
	"time"
)

// As a web page there is no disk to keep copies on: see autosave.go for the
// gscore that has one.
type autosaver struct{}

func (s *Server) startAutosave() {}

func (s *Server) forgetCopies() {}

func (s *Server) keepTimedCopies(time.Time) {}

func (s *Server) handleRecovery(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{"scores": []any{}})
}
