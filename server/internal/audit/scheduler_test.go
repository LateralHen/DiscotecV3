package audit_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"discotec/server/internal/audit"
)

func TestNextSlot_AfterFirstSlot(t *testing.T) {
	// 14:30 → prossimo slot è 19:00 stesso giorno
	now := time.Date(2026, 1, 1, 14, 30, 0, 0, time.UTC)
	got := audit.NextSlot(now)
	want := time.Date(2026, 1, 1, 19, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Errorf("NextSlot(%v) = %v, want %v", now, got, want)
	}
}

func TestNextSlot_AfterSecondSlot(t *testing.T) {
	// 20:00 → prossimo slot è 14:00 giorno dopo
	now := time.Date(2026, 1, 1, 20, 0, 0, 0, time.UTC)
	got := audit.NextSlot(now)
	want := time.Date(2026, 1, 2, 14, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Errorf("NextSlot(%v) = %v, want %v", now, got, want)
	}
}

func TestNextSlot_BeforeFirstSlot(t *testing.T) {
	// 10:00 → prossimo slot è 14:00 stesso giorno
	now := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	got := audit.NextSlot(now)
	want := time.Date(2026, 1, 1, 14, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Errorf("NextSlot(%v) = %v, want %v", now, got, want)
	}
}

func TestNextSlot_ExactlyAtSlot(t *testing.T) {
	// esattamente alle 14:00 → prossimo slot è 19:00
	now := time.Date(2026, 1, 1, 14, 0, 0, 0, time.UTC)
	got := audit.NextSlot(now)
	want := time.Date(2026, 1, 1, 19, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Errorf("NextSlot(%v) = %v, want %v", now, got, want)
	}
}

func TestMissedSlots_NoneIfBackupRecent(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 1, 1, 15, 0, 0, 0, time.UTC)
	// last backup alle 14:05, dopo lo slot delle 14:00
	lastBackup := time.Date(2026, 1, 1, 14, 5, 0, 0, time.UTC)
	writeLastBackup(t, dir, lastBackup)

	missed := audit.MissedSlots(dir, now)
	if missed {
		t.Error("non dovrebbero esserci slot mancati")
	}
}

func TestMissedSlots_TrueIfBackupMissed(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 1, 1, 20, 0, 0, 0, time.UTC)
	// last backup prima dello slot delle 19:00
	lastBackup := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	writeLastBackup(t, dir, lastBackup)

	missed := audit.MissedSlots(dir, now)
	if !missed {
		t.Error("dovrebbe rilevare slot mancato")
	}
}

func TestMissedSlots_TrueIfNoLastBackupFile(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 1, 1, 20, 0, 0, 0, time.UTC)

	missed := audit.MissedSlots(dir, now)
	if !missed {
		t.Error("senza last-backup.txt dovrebbe considerare slot mancato")
	}
}

func writeLastBackup(t *testing.T, dir string, ts time.Time) {
	t.Helper()
	path := filepath.Join(dir, "last-backup.txt")
	os.WriteFile(path, []byte(ts.UTC().Format(time.RFC3339)), 0644)
}

// Gli slot sono in ora locale: con un fuso UTC+1 il backup delle 19
// deve cadere alle 19:00 locali (18:00 UTC), non alle 19:00 UTC.
func TestNextSlot_OraLocale(t *testing.T) {
	cet := time.FixedZone("CET", 3600)
	now := time.Date(2026, 12, 4, 15, 0, 0, 0, cet)
	got := audit.NextSlot(now)
	want := time.Date(2026, 12, 4, 19, 0, 0, 0, cet)
	if !got.Equal(want) {
		t.Errorf("NextSlot = %v, want %v", got, want)
	}
	if got.UTC().Hour() != 18 {
		t.Errorf("in UTC lo slot dovrebbe essere alle 18, got %d", got.UTC().Hour())
	}
}

// last-backup.txt è scritto in UTC: il confronto con l'ora locale deve
// funzionare lo stesso (backup delle 19:00 locali = 18:00Z).
func TestMissedSlots_LastBackupUTC_NowLocale(t *testing.T) {
	cet := time.FixedZone("CET", 3600)
	dir := t.TempDir()
	last := time.Date(2026, 12, 4, 18, 0, 30, 0, time.UTC) // 19:00:30 CET
	os.WriteFile(filepath.Join(dir, "last-backup.txt"), []byte(last.Format(time.RFC3339)), 0644)
	now := time.Date(2026, 12, 4, 19, 10, 0, 0, cet)
	if audit.MissedSlots(dir, now) {
		t.Error("nessuno slot dovrebbe risultare mancato")
	}
}
