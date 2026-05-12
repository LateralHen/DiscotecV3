package audit

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type rawEntry struct {
	LogID        string          `json:"log_id"`
	TS           string          `json:"ts"`
	Postazione   string          `json:"postazione"`
	Action       string          `json:"action"`
	ResourceType string          `json:"resource_type"`
	ResourceID   string          `json:"resource_id"`
	Payload      json.RawMessage `json:"payload"`
}

// Flush reads all JSONL files in logDir and inserts entries into audit_log.
// Idempotent: uses INSERT ON CONFLICT (log_id) DO NOTHING.
func (a *Auditor) Flush(ctx context.Context) error {
	if a.pool == nil {
		return errors.New("audit: pool DB non configurato")
	}

	files, err := filepath.Glob(filepath.Join(a.logDir, "audit-*.log"))
	if err != nil {
		return fmt.Errorf("audit: glob: %w", err)
	}

	for _, path := range files {
		if err := a.flushFile(ctx, path); err != nil {
			return err
		}
	}
	return nil
}

func (a *Auditor) flushFile(ctx context.Context, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("audit: open %s: %w", path, err)
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var e rawEntry
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			return fmt.Errorf("audit: parse %s: %w", path, err)
		}
		ts, err := time.Parse(time.RFC3339, e.TS)
		if err != nil {
			return fmt.Errorf("audit: ts non valido in %s: %w", path, err)
		}

		_, err = a.pool.Exec(ctx, `
			INSERT INTO audit_log (log_id, ts, postazione, action, resource_type, resource_id, payload)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (log_id) DO NOTHING`,
			e.LogID, ts, e.Postazione, e.Action, e.ResourceType, e.ResourceID, []byte(e.Payload),
		)
		if err != nil {
			return fmt.Errorf("audit: insert %s: %w", e.LogID, err)
		}
	}
	return sc.Err()
}

// Clear deletes all audit-*.log files from logDir.
func (a *Auditor) Clear(ctx context.Context) error {
	files, err := filepath.Glob(filepath.Join(a.logDir, "audit-*.log"))
	if err != nil {
		return fmt.Errorf("audit: glob: %w", err)
	}
	for _, path := range files {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("audit: remove %s: %w", path, err)
		}
	}
	return nil
}
