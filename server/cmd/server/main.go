package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"discotec/server/internal/api"
	"discotec/server/internal/audit"
	"discotec/server/internal/db"
	"discotec/server/internal/discogs"
	"discotec/server/internal/services"
	"discotec/server/internal/ws"

	"github.com/joho/godotenv"
)

func main() {
	_ = godotenv.Load()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := db.Open(ctx); err != nil {
		log.Fatalf("[main] DB: %v", err)
	}
	defer db.Close()

	if err := db.OpenDiscogs(ctx); err != nil {
		log.Printf("[main] discogs DB: %v", err)
	}

	var discogsDBStore services.ReleaseSearcher
	if db.DiscogsPool != nil {
		discogsDBStore = services.DiscogsDBStore{}
	}
	var discogsAPIStore services.ReleaseSearcher
	if apiClient := discogs.New(); apiClient != nil {
		discogsAPIStore = apiClient
	}
	lookupSvc := services.NewLookupService(
		services.GestionaleStore{},
		discogsDBStore,
		discogsAPIStore,
	)

	wsToken := os.Getenv("WS_TOKEN")
	if wsToken == "" {
		log.Println("[ws] WS_TOKEN non impostato: connessioni WS rifiutate")
	}
	hub := ws.New()

	auditLogDir := os.Getenv("AUDIT_LOG_DIR")
	if auditLogDir == "" {
		auditLogDir = "/tmp/discotec-audit"
		log.Printf("[audit] AUDIT_LOG_DIR non impostato: uso %s", auditLogDir)
	}
	if err := os.MkdirAll(auditLogDir, 0755); err != nil {
		log.Fatalf("[audit] MkdirAll %s: %v", auditLogDir, err)
	}

	backupDir := os.Getenv("BACKUP_DIR")
	backupFallback := os.Getenv("BACKUP_DIR_FALLBACK")
	if backupFallback == "" {
		backupFallback = "/var/discotec/backup-fallback"
	}

	auditor := audit.New(auditLogDir, db.GestionalePool)

	addr := os.Getenv("SERVER_ADDR")
	if addr == "" {
		addr = ":8080"
	}

	srv := &http.Server{
		Addr:         addr,
		Handler:      api.NewRouter(lookupSvc, hub, wsToken, auditor, backupDir, backupFallback),
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		log.Printf("[main] in ascolto su %s", addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("[main] ListenAndServe: %v", err)
		}
	}()

	go spawnImporter(ctx)

	if backupDir != "" {
		go audit.RunScheduler(ctx, audit.BackupConfig{
			Auditor:        auditor,
			BackupDir:      backupDir,
			BackupFallback: backupFallback,
			PgDumpBin:      os.Getenv("PG_DUMP_BIN"),
			PgDumpConn:     os.Getenv("PG_DUMP_CONN"),
		})
	} else {
		log.Println("[backup] BACKUP_DIR non impostato: scheduler backup disabilitato")
	}

	<-ctx.Done()
	log.Println("[main] shutdown in corso...")
	shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutCtx); err != nil {
		log.Printf("[main] shutdown: %v", err)
	}
}

func findImportBin() string {
	if bin := os.Getenv("DISCOGS_IMPORT_BIN"); bin != "" {
		return bin
	}
	if exe, err := os.Executable(); err == nil {
		candidate := filepath.Join(filepath.Dir(exe), "discogs-import")
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return "discogs-import"
}

func spawnImporter(ctx context.Context) {
	bin := findImportBin()
	backoffs := []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute}
	attempt := 0

	for ctx.Err() == nil {
		cmd := exec.Command(bin)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr

		if err := cmd.Start(); err != nil {
			log.Printf("[importer] avvio fallito: %v", err)
		} else {
			log.Printf("[importer] avviato (pid %d)", cmd.Process.Pid)
			done := make(chan error, 1)
			go func() { done <- cmd.Wait() }()

			select {
			case err := <-done:
				if ctx.Err() != nil {
					return
				}
				log.Printf("[importer] uscito: %v", err)
			case <-ctx.Done():
				cmd.Process.Signal(syscall.SIGTERM)
				<-done
				return
			}
		}

		backoff := backoffs[min(attempt, len(backoffs)-1)]
		attempt++
		log.Printf("[importer] riavvio in %v", backoff)

		select {
		case <-time.After(backoff):
		case <-ctx.Done():
			return
		}
	}
}
