//go:build unix

/*
 * preview_unix.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package preview

import (
	"os/exec"
	"syscall"
)

// detach starts a score's editor in a session of its own, so that Ctrl-C
// on the preview, or closing its terminal, does not close the score too.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}
