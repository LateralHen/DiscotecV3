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

var (
	GestionalePool *pgxpool.Pool
	DiscogsPool    *pgxpool.Pool
)

// Open apre il pool verso gestionale_db (richiede DB_URL).
func Open(ctx context.Context) error {
	dsn := os.Getenv("DB_URL")
	if dsn == "" {
		return fmt.Errorf("db: DB_URL non impostata")
	}
	pool, err := newPool(ctx, dsn, "gestionale")
	if err != nil {
		return err
	}
	GestionalePool = pool
	return nil
}

// OpenDiscogs apre il pool verso discogs_db (richiede DISCOGS_DB_URL).
// Se DISCOGS_DB_URL non è impostata logga un warning e ritorna nil
// (il fallback su discogs_db sarà semplicemente disabilitato).
func OpenDiscogs(ctx context.Context) error {
	dsn := os.Getenv("DISCOGS_DB_URL")
	if dsn == "" {
		log.Println("[db] DISCOGS_DB_URL non impostata — fallback discogs_db disabilitato")
		return nil
	}
	pool, err := newPool(ctx, dsn, "discogs")
	if err != nil {
		return err
	}
	DiscogsPool = pool
	return nil
}

func newPool(ctx context.Context, dsn, name string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("db[%s]: parsing DSN: %w", name, err)
	}

	cfg.MaxConns = 10
	cfg.MinConns = 2
	cfg.HealthCheckPeriod = 30 * time.Second
	cfg.MaxConnIdleTime = 5 * time.Minute
	cfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		log.Printf("[db:%s] nuova connessione fisica aperta", name)
		return nil
	}

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("db[%s]: creazione pool: %w", name, err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("db[%s]: ping fallito: %w", name, err)
	}

	log.Printf("[db:%s] connesso — pool pronto (min=2, max=10)", name)
	return pool, nil
}

// Close chiude entrambi i pool.
func Close() {
	if GestionalePool != nil {
		GestionalePool.Close()
		log.Println("[db:gestionale] pool chiuso")
	}
	if DiscogsPool != nil {
		DiscogsPool.Close()
		log.Println("[db:discogs] pool chiuso")
	}
}

// Ping verifica che gestionale_db sia raggiungibile.
func Ping(ctx context.Context) error {
	if GestionalePool == nil {
		return fmt.Errorf("db: GestionalePool non inizializzato")
	}
	pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := GestionalePool.Ping(pingCtx); err != nil {
		return fmt.Errorf("db: ping gestionale: %w", err)
	}
	return nil
}

type Stats struct {
	TotalConns    int32 `json:"total_conns"`
	IdleConns     int32 `json:"idle_conns"`
	AcquiredConns int32 `json:"acquired_conns"`
	MaxConns      int32 `json:"max_conns"`
}

func GetStats() Stats {
	if GestionalePool == nil {
		return Stats{}
	}
	s := GestionalePool.Stat()
	return Stats{
		TotalConns:    s.TotalConns(),
		IdleConns:     s.IdleConns(),
		AcquiredConns: s.AcquiredConns(),
		MaxConns:      s.MaxConns(),
	}
}
