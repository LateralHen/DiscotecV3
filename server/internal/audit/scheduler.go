package audit

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// slots sono le ore dei backup in ORA LOCALE del PC (time.Local).
// last-backup.txt resta in UTC RFC3339: i confronti tra istanti funzionano comunque.
var slots = []int{14, 19}

// NextSlot returns the next backup slot time after now.
func NextSlot(now time.Time) time.Time {
	for _, h := range slots {
		candidate := time.Date(now.Year(), now.Month(), now.Day(), h, 0, 0, 0, now.Location())
		if candidate.After(now) {
			return candidate
		}
	}
	// next day, first slot
	tomorrow := now.AddDate(0, 0, 1)
	return time.Date(tomorrow.Year(), tomorrow.Month(), tomorrow.Day(), slots[0], 0, 0, 0, now.Location())
}

// MissedSlots returns true if a backup slot was missed since the last recorded backup.
func MissedSlots(backupDir string, now time.Time) bool {
	path := filepath.Join(backupDir, "last-backup.txt")
	data, err := os.ReadFile(path)
	if err != nil {
		return true
	}
	last, err := time.Parse(time.RFC3339, string(data))
	if err != nil {
		return true
	}
	// check if any slot between last and now was missed
	for _, h := range slots {
		slot := time.Date(now.Year(), now.Month(), now.Day(), h, 0, 0, 0, now.Location())
		if slot.After(last) && !slot.After(now) {
			return true
		}
	}
	// also check yesterday's slots
	yesterday := now.AddDate(0, 0, -1)
	for _, h := range slots {
		slot := time.Date(yesterday.Year(), yesterday.Month(), yesterday.Day(), h, 0, 0, 0, now.Location())
		if slot.After(last) && !slot.After(now) {
			return true
		}
	}
	return false
}

// BackupConfig holds configuration for the backup scheduler.
type BackupConfig struct {
	Auditor        *Auditor
	BackupDir      string
	BackupFallback string
	PgDumpBin      string
	PgDumpConn     string
}

// RunScheduler starts the backup goroutine. It runs until ctx is cancelled.
func RunScheduler(ctx context.Context, cfg BackupConfig) {
	if MissedSlots(cfg.BackupDir, time.Now()) {
		log.Println("[backup] slot mancato rilevato, eseguo backup immediato")
		runBackup(ctx, cfg)
	}

	for {
		next := NextSlot(time.Now())
		delay := time.Until(next)
		log.Printf("[backup] prossimo backup alle %s (tra %v)", next.Format("15:04"), delay.Round(time.Minute))

		select {
		case <-time.After(delay):
			runBackup(ctx, cfg)
		case <-ctx.Done():
			return
		}
	}
}

func runBackup(ctx context.Context, cfg BackupConfig) {
	destDir, degraded := resolveDestDir(cfg.BackupDir, cfg.BackupFallback)
	if degraded {
		log.Printf("[backup] DEGRADED: uso fallback %s", destDir)
	}

	if err := cfg.Auditor.Flush(ctx); err != nil {
		log.Printf("[backup] Flush fallito: %v — backup annullato", err)
		return
	}

	if cfg.PgDumpConn == "" {
		log.Printf("[backup] nessuna connessione per pg_dump (PG_DUMP_CONN e DB_URL vuote) — backup annullato")
		return
	}

	dumpPath := filepath.Join(destDir, fmt.Sprintf("backup-%s.sql", time.Now().Format("20060102-15")))
	bin := cfg.PgDumpBin
	if bin == "" {
		bin = "pg_dump"
	}
	cmd := exec.CommandContext(ctx, bin, "-f", dumpPath, "-d", cfg.PgDumpConn)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		log.Printf("[backup] pg_dump fallito: %v — Clear saltato", err)
		return
	}

	if degraded {
		log.Printf("[backup] pg_dump in fallback, Clear saltato")
		return
	}

	if err := cfg.Auditor.Clear(ctx); err != nil {
		log.Printf("[backup] Clear fallito: %v", err)
	}
	writeLastBackup(cfg.BackupDir)

	// recover: se ora BACKUP_DIR è tornato accessibile e ci sono file in fallback
	recoverFallback(cfg.BackupDir, cfg.BackupFallback)
}

func resolveDestDir(primary, fallback string) (string, bool) {
	if err := os.MkdirAll(primary, 0755); err == nil {
		if f, err := os.CreateTemp(primary, ".probe"); err == nil {
			f.Close()
			os.Remove(f.Name())
			return primary, false
		}
	}
	os.MkdirAll(fallback, 0755)
	return fallback, true
}

func writeLastBackup(backupDir string) {
	path := filepath.Join(backupDir, "last-backup.txt")
	ts := time.Now().UTC().Format(time.RFC3339)
	if err := os.WriteFile(path, []byte(ts), 0644); err != nil {
		log.Printf("[backup] write last-backup.txt: %v", err)
	}
}

func recoverFallback(primary, fallback string) {
	entries, err := os.ReadDir(fallback)
	if err != nil || len(entries) == 0 {
		return
	}
	for _, e := range entries {
		src := filepath.Join(fallback, e.Name())
		dst := filepath.Join(primary, e.Name())
		if err := os.Rename(src, dst); err != nil {
			log.Printf("[backup] recover %s → %s: %v", src, dst, err)
			return
		}
	}
	writeLastBackup(primary)
	log.Printf("[backup] fallback recuperato su disco primario")
}
