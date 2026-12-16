/*
 * preview_windows.go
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

// detach starts a score's editor without the preview's console, so that
// Ctrl-C on the preview, or closing its console, does not close the score
// too: DETACHED_PROCESS and CREATE_NEW_PROCESS_GROUP.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x00000008 | 0x00000200}
}
