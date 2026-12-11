//go:build windows

package main

import "os"

// requestStop su Windows termina il processo: os.Process.Signal(SIGTERM)
// non è supportato e fallirebbe lasciando discogs-import.exe in esecuzione.
func requestStop(p *os.Process) error {
	return p.Kill()
}
