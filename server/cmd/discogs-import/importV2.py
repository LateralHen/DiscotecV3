import sqlite3
import xml.etree.ElementTree as ET
import os
import gzip
import time
from multiprocessing import Process, Queue, cpu_count

DB_FILE = 'test_discogsV2.db'

# --- 1. PRODUCER (Lettore Sequenziale) ---
def xml_reader(filepath, tag_name, raw_xml_queue):
    """Legge il GZ sequenzialmente e invia blocchi XML grezzi ai worker."""
    print(f"Lettore avviato su {filepath}...")
    try:
        with gzip.open(filepath, 'rt', encoding='utf-8') as f:
            # Estrazione testuale molto grezza per essere veloci
            buffer = []
            in_tag = False
            start_tag = f"<{tag_name} "
            start_tag_exact = f"<{tag_name}>"
            end_tag = f"</{tag_name}>"
            
            for line in f:
                if start_tag in line or start_tag_exact in line:
                    in_tag = True
                    buffer.append(line)
                elif end_tag in line:
                    buffer.append(line)
                    raw_xml_queue.put("".join(buffer))
                    buffer = []
                    in_tag = False
                elif in_tag:
                    buffer.append(line)
    except Exception as e:
        print(f"Errore lettura: {e}")
    finally:
        raw_xml_queue.put("DONE") # Segnale di fine

# --- 2. WORKERS (Parsing CPU-intensive) ---
def xml_parser(worker_id, raw_xml_queue, db_queue, logic_func):
    """Prende le stringhe XML, fa il parsing e crea i dati per il DB."""
    while True:
        xml_str = raw_xml_queue.get()
        if xml_str == "DONE":
            # Rimette il DONE nella coda per gli altri worker
            raw_xml_queue.put("DONE") 
            break
            
        try:
            elem = ET.fromstring(xml_str)
            # La tua logic_func ora non scriverà su 'curr', 
            # ma restituirà tuple/dizionari da mandare alla db_queue
            parsed_data = logic_func(elem) 
            if parsed_data:
                db_queue.put(parsed_data)
        except Exception:
            pass # Ignora record corrotti

    db_queue.put("WORKER_DONE")

# --- 3. CONSUMER (Scrittore DB Singolo) ---
def db_writer(db_queue, active_workers: int):
    """Esegue gli inserimenti in batch in SQLite."""
    conn = sqlite3.connect(DB_FILE)
    curr = conn.cursor()
    conn.execute("PRAGMA journal_mode = WAL")
    
    batch = []
    finished_workers: int = 0
    
    while finished_workers < active_workers:
        item = db_queue.get()
        if item == "WORKER_DONE":
            finished_workers += 1  # type: ignore
            continue
            
        batch.append(item)
        
        # Scrive ogni 5000 record per ottimizzare la RAM e la velocità
        if len(batch) >= 5000:
            # Esempio: assumiamo che 'item' sia (query_sql, tuple_di_dati)
            # Qui dovrai adattare per gestire le tue query multiple
            for query, params in batch:
                curr.execute(query, params)
            conn.commit()
            batch = []
            
    # Scrive i rimanenti
    if batch:
        for query, params in batch:
            curr.execute(query, params)
        conn.commit()
        
    conn.close()
    print("Scrittura su DB completata.")

# --- MAIN ---
if __name__ == '__main__':
    # Esempio di avvio per un solo file sfruttando tutti i core
    filepath = 'discogs_20260301_releases.xml.gz'
    tag_name = 'release'
    num_workers = cpu_count() - 3 # Lasciamo 1 core al lettore e 1 allo scrittore
    
    raw_xml_q = Queue(maxsize=10000) # Evitiamo che la RAM esploda
    db_q = Queue(maxsize=10000)
    
    # Avvia Scrittore
    writer_p = Process(target=db_writer, args=(db_q, num_workers))
    writer_p.start()
    
    # Avvia Workers
    worker_processes = []
    for i in range(num_workers):
        p = Process(target=xml_parser, args=(i, raw_xml_q, db_q, logic_releases_adapted)) # Dovrai adattare le tue logiche
        p.start()
        worker_processes.append(p)
        
    # Avvia Lettore (nel processo principale per semplicità)
    xml_reader(filepath, tag_name, raw_xml_q)
    
    # Attendiamo la fine
    for p in worker_processes:
        p.join()
    writer_p.join()