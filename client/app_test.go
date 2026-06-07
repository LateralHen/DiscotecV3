package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestReadConfigFromFile(t *testing.T) {
	dir := t.TempDir()
	data := map[string]string{
		"station":    "Cassa",
		"server_url": "http://192.168.1.10:8080",
		"ws_token":   "segreto",
	}
	b, _ := json.Marshal(data)
	os.WriteFile(filepath.Join(dir, "config.json"), b, 0644)

	cfg := readConfigFrom(filepath.Join(dir, "config.json"))

	if !cfg.Valid {
		t.Fatal("expected Valid=true")
	}
	if cfg.Station != "Cassa" {
		t.Errorf("Station: got %q, want %q", cfg.Station, "Cassa")
	}
	if cfg.ServerURL != "http://192.168.1.10:8080" {
		t.Errorf("ServerURL: got %q", cfg.ServerURL)
	}
}

func TestReadConfigMissingFile(t *testing.T) {
	cfg := readConfigFrom("/nonexistent/config.json")
	if cfg.Valid {
		t.Fatal("expected Valid=false for missing file")
	}
	if cfg.Station != "Dev" {
		t.Errorf("expected Dev fallback, got %q", cfg.Station)
	}
}
