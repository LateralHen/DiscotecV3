package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

func main() {
	_ = godotenv.Load()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	dbURL := os.Getenv("DISCOGS_DB_URL")
	if dbURL == "" {
		log.Fatal("[main] DISCOGS_DB_URL non impostata")
	}

	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		log.Fatalf("[main] DB: %v", err)
	}
	defer pool.Close()

	dataDir := os.Getenv("IMPORT_DATA_DIR")
	if dataDir == "" {
		dataDir = "./data/discogs-dumps"
	}
	serverURL := os.Getenv("SERVER_INTERNAL_URL")
	if serverURL == "" {
		serverURL = "http://localhost:8080"
	}

	notifier := NewNotifier(serverURL)

	// Esegui subito al primo avvio
	checkAndImport(ctx, pool, dataDir, notifier)

	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			checkAndImport(ctx, pool, dataDir, notifier)
		case <-ctx.Done():
			log.Println("[main] shutdown")
			return
		}
	}
}

func checkAndImport(ctx context.Context, pool *pgxpool.Pool, dataDir string, n *Notifier) {
	cpPath := filepath.Join(dataDir, "checkpoint.json")

	cp, err := loadCheckpoint(cpPath)
	if err != nil {
		log.Printf("[main] checkpoint: %v", err)
		cp = &Checkpoint{}
	}

	dump := dumpFilesFor(time.Now())

	// Già completato per questo dump
	if cp.DumpDate == dump.Date &&
		cp.Labels.Done && cp.Artists.Done && cp.Masters.Done && cp.Releases.Done {
		log.Printf("[main] dump %s già completato", dump.Date)
		return
	}

	// Controlla disponibilità
	if !checkAvailable(dump) {
		log.Printf("[main] dump %s non disponibile su S3", dump.Date)
		return
	}

	// Nuovo dump: azzera checkpoint
	if cp.DumpDate != dump.Date {
		log.Printf("[main] nuovo dump: %s", dump.Date)
		cp = &Checkpoint{DumpDate: dump.Date}
		if err := saveCheckpoint(cpPath, cp); err != nil {
			log.Printf("[main] salva checkpoint: %v", err)
		}
	}

	n.Notify("download_started", dump.Date, "Scarico dump Discogs "+dump.Date)

	if err := downloadDump(dump, dataDir); err != nil {
		log.Printf("[main] download: %v", err)
		n.Notify("import_failed", dump.Date, "Errore download: "+err.Error())
		return
	}

	// Import sequenziale: labels → artists → masters → releases
	importFns := map[string]func(context.Context, *pgxpool.Pool, string, int64, func(int64)) error{
		"labels":   ImportLabels,
		"artists":  ImportArtists,
		"masters":  ImportMasters,
		"releases": ImportReleases,
	}

	for _, entity := range entityOrder {
		prog := entityProgress(cp, entity)
		if prog.Done {
			log.Printf("[main] %s già completato, skip", entity)
			continue
		}

		gzPath := dump.LocalPath(dataDir, entity)
		log.Printf("[main] import %s (da record %d)", entity, prog.Processed)

		fn := importFns[entity]
		importErr := fn(ctx, pool, gzPath, prog.Processed, func(total int64) {
			setEntityProgress(cp, entity, total)
			saveCheckpoint(cpPath, cp)
		})

		if importErr != nil {
			log.Printf("[main] import %s: %v", entity, importErr)
			n.Notify("import_failed", dump.Date, "Errore import "+entity+": "+importErr.Error())
			return
		}

		setEntityDone(cp, entity)
		if err := saveCheckpoint(cpPath, cp); err != nil {
			log.Printf("[main] salva checkpoint: %v", err)
		}
		log.Printf("[main] %s completato", entity)
	}

	n.Notify("import_completed", dump.Date, "Import completato: "+dump.Date)
	if err := archiveCheckpoint(cpPath); err != nil {
		log.Printf("[main] archivio checkpoint: %v", err)
	}
	log.Printf("[main] import %s completato", dump.Date)
}
