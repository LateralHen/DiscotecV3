//go:build !windows

package main

import (
	"os"
	"syscall"
)

// requestStop chiede all'importer di chiudersi con SIGTERM.
func requestStop(p *os.Process) error {
	return p.Signal(syscall.SIGTERM)
}
