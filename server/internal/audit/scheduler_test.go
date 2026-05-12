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
	// 20:00 → prossimo slot è 13:00 giorno dopo
	now := time.Date(2026, 1, 1, 20, 0, 0, 0, time.UTC)
	got := audit.NextSlot(now)
	want := time.Date(2026, 1, 2, 13, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Errorf("NextSlot(%v) = %v, want %v", now, got, want)
	}
}

func TestNextSlot_BeforeFirstSlot(t *testing.T) {
	// 10:00 → prossimo slot è 13:00 stesso giorno
	now := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	got := audit.NextSlot(now)
	want := time.Date(2026, 1, 1, 13, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Errorf("NextSlot(%v) = %v, want %v", now, got, want)
	}
}

func TestNextSlot_ExactlyAtSlot(t *testing.T) {
	// esattamente alle 13:00 → prossimo slot è 19:00
	now := time.Date(2026, 1, 1, 13, 0, 0, 0, time.UTC)
	got := audit.NextSlot(now)
	want := time.Date(2026, 1, 1, 19, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Errorf("NextSlot(%v) = %v, want %v", now, got, want)
	}
}

func TestMissedSlots_NoneIfBackupRecent(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 1, 1, 14, 0, 0, 0, time.UTC)
	// last backup alle 13:05, dopo lo slot delle 13:00
	lastBackup := time.Date(2026, 1, 1, 13, 5, 0, 0, time.UTC)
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
