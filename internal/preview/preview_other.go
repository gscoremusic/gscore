//go:build !unix && !windows

/*
 * preview_other.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package preview

import "os/exec"

// detach leaves the editor as it is started, where there is no session to
// put it in.
func detach(cmd *exec.Cmd) {}
