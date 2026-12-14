//go:build !js && !windows

/*
 * autosave_unix.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package app

import (
	"errors"
	"syscall"
)

// processRunning says a process is there: signal 0 is sent to nothing and
// only asks. Not allowed to signal it is still there, someone else's.
func processRunning(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}
