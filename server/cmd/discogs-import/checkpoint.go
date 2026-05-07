package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

type EntityProgress struct {
	Done      bool  `json:"done"`
	Processed int64 `json:"processed"`
}

type Checkpoint struct {
	DumpDate string         `json:"dump_date"`
	Labels   EntityProgress `json:"labels"`
	Artists  EntityProgress `json:"artists"`
	Masters  EntityProgress `json:"masters"`
	Releases EntityProgress `json:"releases"`
}

func loadCheckpoint(path string) (*Checkpoint, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return &Checkpoint{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("leggi checkpoint: %w", err)
	}
	var cp Checkpoint
	if err := json.Unmarshal(data, &cp); err != nil {
		return nil, fmt.Errorf("parse checkpoint: %w", err)
	}
	return &cp, nil
}

func saveCheckpoint(path string, cp *Checkpoint) error {
	data, _ := json.MarshalIndent(cp, "", "  ")
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0644); err != nil {
		return fmt.Errorf("scrivi checkpoint: %w", err)
	}
	return os.Rename(tmp, path)
}

func archiveCheckpoint(cpPath string) error {
	cp, err := loadCheckpoint(cpPath)
	if err != nil || cp.DumpDate == "" {
		return nil
	}
	dir := filepath.Dir(cpPath)
	dst := filepath.Join(dir, "checkpoint_"+cp.DumpDate+".json")
	return os.Rename(cpPath, dst)
}

func entityProgress(cp *Checkpoint, entity string) EntityProgress {
	switch entity {
	case "labels":
		return cp.Labels
	case "artists":
		return cp.Artists
	case "masters":
		return cp.Masters
	case "releases":
		return cp.Releases
	}
	return EntityProgress{}
}

func setEntityProgress(cp *Checkpoint, entity string, n int64) {
	switch entity {
	case "labels":
		cp.Labels.Processed = n
	case "artists":
		cp.Artists.Processed = n
	case "masters":
		cp.Masters.Processed = n
	case "releases":
		cp.Releases.Processed = n
	}
}

func setEntityDone(cp *Checkpoint, entity string) {
	switch entity {
	case "labels":
		cp.Labels.Done = true
	case "artists":
		cp.Artists.Done = true
	case "masters":
		cp.Masters.Done = true
	case "releases":
		cp.Releases.Done = true
	}
}
