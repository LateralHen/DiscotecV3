// Package db gestisce il connection pool PostgreSQL condiviso dell'applicazione.
// Usa pgxpool per supportare accessi concorrenti da più goroutine (es. richieste
// UI parallele, job Discogs in background).
package db

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Pool è il connection pool globale, inizializzato da Open() e
// chiuso da Close(). Open/Close vanno chiamati una sola volta dal goroutine principale.
var Pool *pgxpool.Pool

// Open apre e verifica il connection pool verso PostgreSQL.
// La URL di connessione viene letta dalla variabile d'ambiente DB_URL,
// che deve essere già stata caricata (es. tramite godotenv) prima della chiamata.
//
// Parametri di pool predefiniti:
//   - MaxConns: 10  (sufficiente per 4 client LAN + job background)
//   - MinConns: 2   (tienine 2 calde per evitare latenza al primo uso)
//   - HealthCheckPeriod: 30s
//   - MaxConnIdleTime: 5 min (libera connessioni inattive)
func Open(ctx context.Context) error {
	dsn := os.Getenv("DB_URL")
	if dsn == "" {
		return fmt.Errorf("db: variabile d'ambiente DB_URL non impostata")
	}

	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return fmt.Errorf("db: parsing config DSN: %w", err)
	}

	// Tuning del pool — valori conservativi per max 4 client LAN.
	cfg.MaxConns = 10
	cfg.MinConns = 2
	cfg.HealthCheckPeriod = 30 * time.Second
	cfg.MaxConnIdleTime = 5 * time.Minute

	// Hook di log: registra ogni nuova connessione fisica aperta.
	cfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		log.Printf("[db] nuova connessione fisica aperta")
		return nil
	}

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return fmt.Errorf("db: creazione pool: %w", err)
	}

	// Verifica subito che il server sia raggiungibile.
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return fmt.Errorf("db: ping fallito (%s): %w", dsn, err)
	}

	Pool = pool
	log.Printf("[db] connesso a PostgreSQL — pool pronto (min=%d, max=%d)", cfg.MinConns, cfg.MaxConns)
	return nil
}

// Close chiude ordinatamente il connection pool.
// Deve essere chiamato in defer nel main, dopo lo shutdown del server HTTP.
func Close() {
	if Pool != nil {
		Pool.Close()
		log.Println("[db] pool chiuso")
	}
}

// Ping esegue un controllo di salute rapido sul pool (usato dall'endpoint GET /health).
// Ritorna nil se il DB è raggiungibile, un errore descrittivo altrimenti.
func Ping(ctx context.Context) error {
	if Pool == nil {
		return fmt.Errorf("db: pool non inizializzato")
	}
	pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := Pool.Ping(pingCtx); err != nil {
		return fmt.Errorf("db: ping: %w", err)
	}
	return nil
}

// Stats restituisce una snapshot leggibile delle statistiche del pool,
// utile per debug/monitoring.
type Stats struct {
	TotalConns     int32 `json:"total_conns"`
	IdleConns      int32 `json:"idle_conns"`
	AcquiredConns  int32 `json:"acquired_conns"`
	MaxConns       int32 `json:"max_conns"`
}

func GetStats() Stats {
	if Pool == nil {
		return Stats{}
	}
	s := Pool.Stat()
	return Stats{
		TotalConns:    s.TotalConns(),
		IdleConns:     s.IdleConns(),
		AcquiredConns: s.AcquiredConns(),
		MaxConns:      s.MaxConns(),
	}
}
