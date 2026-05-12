package api

import (
	"net/http"
	"os"
	"path/filepath"

	"discotec/server/internal/db"
)

func handleHealth(backupDir, backupFallback string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := db.Ping(r.Context()); err != nil {
			writeError(w, http.StatusServiceUnavailable, err.Error())
			return
		}

		type response struct {
			DB           db.Stats `json:"db"`
			BackupStatus string   `json:"backup_status"`
			LastBackup   string   `json:"last_backup,omitempty"`
			FallbackSize int      `json:"fallback_size"`
		}

		status := "unknown"
		var lastBackup string
		fallbackSize := 0

		if backupDir != "" {
			if data, err := os.ReadFile(filepath.Join(backupDir, "last-backup.txt")); err == nil {
				lastBackup = string(data)
				status = "ok"
			}
		}

		if backupFallback != "" {
			if entries, err := os.ReadDir(backupFallback); err == nil {
				for _, e := range entries {
					if !e.IsDir() {
						fallbackSize++
					}
				}
				if fallbackSize > 0 {
					status = "degraded"
				}
			}
		}

		writeJSON(w, http.StatusOK, response{
			DB:           db.GetStats(),
			BackupStatus: status,
			LastBackup:   lastBackup,
			FallbackSize: fallbackSize,
		})
	}
}
