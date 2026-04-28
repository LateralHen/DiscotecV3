#!/usr/bin/env python3
"""
Migra il database SQLite di DiscotecV2 verso PostgreSQL di DiscotecV3.

Prerequisiti:
    pip install psycopg2-binary

Uso:
    python migrate_sqlite_to_postgres.py <percorso_sqlite> <postgres_dsn>

Esempio:
    python migrate_sqlite_to_postgres.py discotec_v2.db "postgresql://user:pass@localhost/discotec"

Note:
    - Il database PostgreSQL deve già esistere e avere lo schema applicato (schema_postgres.sql).
    - La migrazione è idempotente: rilanciare il comando non duplica i dati (ON CONFLICT DO NOTHING).
    - Il campo data_carico viene convertito da TEXT a DATE; formati non riconoscibili diventano NULL.
    - Richiede che l'utente PostgreSQL abbia il privilegio di impostare session_replication_role
      (necessario per disabilitare temporaneamente i FK durante il caricamento).
      In alternativa, eseguire come superuser o applicare GRANT per il ruolo replication.
"""

import sqlite3
import sys
from datetime import datetime

try:
    import psycopg2
    import psycopg2.extras
except ImportError:
    print("Errore: psycopg2 non trovato. Esegui: pip install psycopg2-binary", file=sys.stderr)
    sys.exit(1)

# Formati data riconosciuti per data_carico (SQLite la salvava come TEXT)
_DATE_FORMATS = ["%Y-%m-%d", "%d/%m/%Y", "%d-%m-%Y", "%Y/%m/%d"]


def _parse_date(value: str | None):
    if not value:
        return None
    s = value.strip()
    for fmt in _DATE_FORMATS:
        try:
            return datetime.strptime(s, fmt).date()
        except ValueError:
            continue
    return None  # formato non riconoscibile → NULL


def _bulk_insert(dst_cur, table: str, query: str, rows: list, label: str):
    if not rows:
        print(f"  {label}: nessun dato, salto.")
        return
    psycopg2.extras.execute_values(dst_cur, query, rows, page_size=500)
    print(f"  {label}: {len(rows)} righe inserite.")


def _reset_identity(dst_cur, table: str, column: str):
    """Allinea la sequenza IDENTITY al MAX attuale dopo inserimento bulk con ID espliciti."""
    dst_cur.execute(f"""
        SELECT setval(
            pg_get_serial_sequence('{table}', '{column}'),
            COALESCE(MAX({column}), 1)
        )
        FROM {table}
    """)


def migrate(sqlite_path: str, pg_dsn: str):
    src = sqlite3.connect(sqlite_path)
    src.row_factory = sqlite3.Row
    dst = psycopg2.connect(pg_dsn)

    try:
        with dst:
            sc = src.cursor()
            dc = dst.cursor()

            # Disabilita temporaneamente i vincoli FK per libertà nell'ordine di caricamento.
            # Richiede privilegi di superuser o ruolo replication su PostgreSQL.
            dc.execute("SET session_replication_role = replica;")

            print("=== Migrazione DiscotecV2 (SQLite) → DiscotecV3 (PostgreSQL) ===\n")

            # ------------------------------------------------------------------
            # Anagrafica_Artisti
            # ------------------------------------------------------------------
            rows = [
                (r["artist_id"], r["nome"], r["nome_reale"], r["profilo"])
                for r in sc.execute("SELECT artist_id, nome, nome_reale, profilo FROM Anagrafica_Artisti")
            ]
            _bulk_insert(dc, "Anagrafica_Artisti",
                "INSERT INTO Anagrafica_Artisti(artist_id, nome, nome_reale, profilo) VALUES %s"
                " ON CONFLICT DO NOTHING",
                rows, "Anagrafica_Artisti")

            # ------------------------------------------------------------------
            # Anagrafica_Etichette
            # ------------------------------------------------------------------
            rows = [
                (r["label_id"], r["nome"], r["info_contatto"], r["profilo"])
                for r in sc.execute("SELECT label_id, nome, info_contatto, profilo FROM Anagrafica_Etichette")
            ]
            _bulk_insert(dc, "Anagrafica_Etichette",
                "INSERT INTO Anagrafica_Etichette(label_id, nome, info_contatto, profilo) VALUES %s"
                " ON CONFLICT DO NOTHING",
                rows, "Anagrafica_Etichette")

            # ------------------------------------------------------------------
            # Album_Dettagli
            # ------------------------------------------------------------------
            rows = [
                (r["release_id"], r["master_id"], r["titolo"], r["paese"], r["data_uscita"], r["note"])
                for r in sc.execute(
                    "SELECT release_id, master_id, titolo, paese, data_uscita, note FROM Album_Dettagli"
                )
            ]
            _bulk_insert(dc, "Album_Dettagli",
                "INSERT INTO Album_Dettagli(release_id, master_id, titolo, paese, data_uscita, note) VALUES %s"
                " ON CONFLICT DO NOTHING",
                rows, "Album_Dettagli")

            # ------------------------------------------------------------------
            # Album_Generi
            # ------------------------------------------------------------------
            rows = [
                (r["release_id"], r["genere"], r["seq_no"])
                for r in sc.execute("SELECT release_id, genere, seq_no FROM Album_Generi")
            ]
            _bulk_insert(dc, "Album_Generi",
                "INSERT INTO Album_Generi(release_id, genere, seq_no) VALUES %s"
                " ON CONFLICT DO NOTHING",
                rows, "Album_Generi")

            # ------------------------------------------------------------------
            # Album_Stili
            # ------------------------------------------------------------------
            rows = [
                (r["release_id"], r["stile"], r["seq_no"])
                for r in sc.execute("SELECT release_id, stile, seq_no FROM Album_Stili")
            ]
            _bulk_insert(dc, "Album_Stili",
                "INSERT INTO Album_Stili(release_id, stile, seq_no) VALUES %s"
                " ON CONFLICT DO NOTHING",
                rows, "Album_Stili")

            # ------------------------------------------------------------------
            # Album_Supporti (PK surrogata: preservo l'ordine ma non l'ID originale)
            # ------------------------------------------------------------------
            rows = [
                (r["release_id"], r["formato"], r["qta"], r["desc_extra"])
                for r in sc.execute("SELECT release_id, formato, qta, desc_extra FROM Album_Supporti")
            ]
            _bulk_insert(dc, "Album_Supporti",
                "INSERT INTO Album_Supporti(release_id, formato, qta, desc_extra) VALUES %s",
                rows, "Album_Supporti")
            _reset_identity(dc, "Album_Supporti", "supporto_id")

            # ------------------------------------------------------------------
            # Album_Codici
            # ------------------------------------------------------------------
            rows = [
                (r["release_id"], r["tipo"], r["valore"])
                for r in sc.execute("SELECT release_id, tipo, valore FROM Album_Codici")
                if r["tipo"] and r["valore"]  # scarta righe con campi PK nulli
            ]
            _bulk_insert(dc, "Album_Codici",
                "INSERT INTO Album_Codici(release_id, tipo, valore) VALUES %s"
                " ON CONFLICT DO NOTHING",
                rows, "Album_Codici")

            # ------------------------------------------------------------------
            # Album_Etichette
            # ------------------------------------------------------------------
            rows = [
                (r["release_id"], r["label_name"] or "", r["catno"] or "")
                for r in sc.execute("SELECT release_id, label_name, catno FROM Album_Etichette")
                if r["label_name"]  # label_name è parte della PK, non può essere NULL
            ]
            _bulk_insert(dc, "Album_Etichette",
                "INSERT INTO Album_Etichette(release_id, label_name, catno) VALUES %s"
                " ON CONFLICT DO NOTHING",
                rows, "Album_Etichette")

            # ------------------------------------------------------------------
            # Album_Tracce (preservo track_id originale per compatibilità)
            # ------------------------------------------------------------------
            rows = [
                (r["track_id"], r["release_id"], r["posizione"], r["titolo"], r["durata"], r["seq_no"])
                for r in sc.execute(
                    "SELECT track_id, release_id, posizione, titolo, durata, seq_no FROM Album_Tracce"
                )
            ]
            _bulk_insert(dc, "Album_Tracce",
                "INSERT INTO Album_Tracce(track_id, release_id, posizione, titolo, durata, seq_no) VALUES %s"
                " ON CONFLICT DO NOTHING",
                rows, "Album_Tracce")
            _reset_identity(dc, "Album_Tracce", "track_id")

            # ------------------------------------------------------------------
            # Link_Album_Artisti
            # ------------------------------------------------------------------
            rows = [
                (r["release_id"], r["artist_id"], r["artist_name"], r["join_phrase"], r["seq_no"])
                for r in sc.execute(
                    "SELECT release_id, artist_id, artist_name, join_phrase, seq_no FROM Link_Album_Artisti"
                )
            ]
            _bulk_insert(dc, "Link_Album_Artisti",
                "INSERT INTO Link_Album_Artisti(release_id, artist_id, artist_name, join_phrase, seq_no) VALUES %s"
                " ON CONFLICT DO NOTHING",
                rows, "Link_Album_Artisti")

            # ------------------------------------------------------------------
            # Mappa_Inventario
            # tmp_id in SQLite era INTEGER senza AUTOINCREMENT: potrebbe essere NULL.
            # Assegno IDs sequenziali ai record senza tmp_id per non perdere righe.
            # ------------------------------------------------------------------
            raw = sc.execute(
                "SELECT tmp_id, release_id, prezzo_acquisto, iva, prezzo_vendita, giacenza,"
                " data_carico, cliente, autore_originale, esecutore_originale,"
                " genere_originale, distribuzione"
                " FROM Mappa_Inventario ORDER BY tmp_id"
            ).fetchall()

            # Calcolo il massimo tmp_id esistente per assegnare nuovi ID ai record NULL
            max_id = max((r["tmp_id"] for r in raw if r["tmp_id"] is not None), default=0)
            counter = max_id
            rows = []
            for r in raw:
                tid = r["tmp_id"]
                if tid is None:
                    counter += 1
                    tid = counter
                rows.append((
                    tid,
                    r["release_id"],
                    r["prezzo_acquisto"],
                    r["iva"],
                    r["prezzo_vendita"],
                    r["giacenza"] if r["giacenza"] is not None else 0,
                    _parse_date(r["data_carico"]),
                    r["cliente"],
                    r["autore_originale"],
                    r["esecutore_originale"],
                    r["genere_originale"],
                    r["distribuzione"],
                ))

            _bulk_insert(dc, "Mappa_Inventario",
                "INSERT INTO Mappa_Inventario("
                "  tmp_id, release_id, prezzo_acquisto, iva, prezzo_vendita, giacenza,"
                "  data_carico, cliente, autore_originale, esecutore_originale,"
                "  genere_originale, distribuzione"
                ") VALUES %s ON CONFLICT DO NOTHING",
                rows, "Mappa_Inventario")
            _reset_identity(dc, "Mappa_Inventario", "tmp_id")

            # Riabilita i vincoli FK
            dc.execute("SET session_replication_role = DEFAULT;")

            print("\n✓ Migrazione completata con successo.")

    except Exception as exc:
        dst.rollback()
        print(f"\n✗ Errore durante la migrazione: {exc}", file=sys.stderr)
        sys.exit(1)
    finally:
        src.close()
        dst.close()


if __name__ == "__main__":
    if len(sys.argv) != 3:
        print(__doc__)
        sys.exit(1)
    migrate(sys.argv[1], sys.argv[2])
