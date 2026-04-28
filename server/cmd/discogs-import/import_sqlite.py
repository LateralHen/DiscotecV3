import sqlite3
import xml.etree.ElementTree as ET
import os
import gzip
import sys
import json
import time
from multiprocessing import Process, Queue

DB_FILE = 'test_discogs.db'
SCHEMA_FILE = 'script/schema.sql'
CHECKPOINT_FILE = 'checkpoint.json'

def init_db():
    is_new = not os.path.exists(DB_FILE)
    conn = sqlite3.connect(DB_FILE)
    conn.execute("PRAGMA journal_mode = WAL")
    conn.execute("PRAGMA synchronous = NORMAL")
    
    if is_new:
        with open(SCHEMA_FILE, 'r') as f:
            schema = f.read()
        conn.executescript(schema)
    conn.close()

def load_checkpoints():
    if os.path.exists(CHECKPOINT_FILE):
        try:
            with open(CHECKPOINT_FILE, 'r') as f:
                return json.load(f)
        except:
            return {}
    return {}

def save_checkpoints(checkpoints):
    with open(CHECKPOINT_FILE, 'w') as f:
        json.dump(checkpoints, f)

# --- HELPERS ---

def get_text(elem, tag, default=None):
    if elem is None: return default
    child = elem.find(tag)
    return child.text if child is not None and child.text is not None else default

# --- GENERIC PARSER WRAPPER ---
def worker_loop(filepath, tag_name, parser_logic, prog_q, start_offset):
    conn = sqlite3.connect(DB_FILE, timeout=120.0)
    curr = conn.cursor()
    count = 0
    passed_checkpoint = False

    if not os.path.exists(filepath):
        prog_q.put((tag_name, count, True))
        return

    try:
        with gzip.open(filepath, 'rb') as f_in:
            context = ET.iterparse(f_in, events=("end",))
            for event, elem in context:
                if elem.tag == tag_name:
                    count += 1
                    
                    if count <= start_offset:
                        elem.clear()
                        if count % 10000 == 0:
                            prog_q.put((tag_name, count, False))
                        continue

                    if not passed_checkpoint:
                        passed_checkpoint = True

                    try:
                        parser_logic(curr, elem)
                    except Exception as e:
                        pass # Ignore parsing issues for single corrupted records

                    if count % 1000 == 0:
                        prog_q.put((tag_name, count, False))
                    if count % 15000 == 0:
                        conn.commit()

                    elem.clear()
        conn.commit()
    except Exception as e:
        conn.commit()
    finally:
        prog_q.put((tag_name, count, True))
        conn.close()

# --- PARSING LOGICS ---

def logic_labels(curr, elem):
    id_node = elem.find('id')
    if id_node is None or not id_node.text: return
    label_id = int(id_node.text)
    name = get_text(elem, 'name')
    contactinfo = get_text(elem, 'contactinfo')
    profile = get_text(elem, 'profile')
    data_quality = get_text(elem, 'data_quality')
    
    parent_label_id = None
    parent_node = elem.find('parentLabel')
    if parent_node is not None and 'id' in parent_node.attrib:
        try: parent_label_id = int(parent_node.attrib['id'])
        except: pass

    curr.execute("""
        INSERT OR IGNORE INTO labels (label_id, name, contactinfo, profile, data_quality, parent_label_id)
        VALUES (?, ?, ?, ?, ?, ?)
    """, (label_id, name, contactinfo, profile, data_quality, parent_label_id))

    urls_node = elem.find('urls')
    if urls_node is not None:
        for i, url_node in enumerate(urls_node.findall('url')):
            if url_node.text:
                curr.execute("INSERT OR IGNORE INTO label_urls (label_id, url, seq_no) VALUES (?, ?, ?)", 
                            (label_id, url_node.text, i))

    sublabels_node = elem.find('sublabels')
    if sublabels_node is not None:
        for i, sub_node in enumerate(sublabels_node.findall('label')):
            if 'id' in sub_node.attrib and sub_node.text:
                try:
                    sub_id = int(sub_node.attrib['id'])
                    curr.execute("INSERT OR IGNORE INTO label_sublabels (label_id, sub_label_id, sub_label_name, seq_no) VALUES (?, ?, ?, ?)", 
                                (label_id, sub_id, sub_node.text, i))
                except: pass

def logic_artists(curr, elem):
    artist_id_str = get_text(elem, 'id')
    if not artist_id_str: return
    artist_id = int(artist_id_str)
    name = get_text(elem, 'name')
    realname = get_text(elem, 'realname')
    profile = get_text(elem, 'profile')
    data_quality = get_text(elem, 'data_quality')

    curr.execute("""
        INSERT OR IGNORE INTO artists (artist_id, name, realname, profile, data_quality)
        VALUES (?, ?, ?, ?, ?)
    """, (artist_id, name, realname, profile, data_quality))

    urls_node = elem.find('urls')
    if urls_node is not None:
        for i, url_node in enumerate(urls_node.findall('url')):
            if url_node.text:
                curr.execute("INSERT OR IGNORE INTO artist_urls (artist_id, url, seq_no) VALUES (?, ?, ?)", 
                            (artist_id, url_node.text, i))
                            
    nv_node = elem.find('namevariations')
    if nv_node is not None:
        for i, n_node in enumerate(nv_node.findall('name')):
            if n_node.text:
                curr.execute("INSERT OR IGNORE INTO artist_name_variations (artist_id, name_variation, seq_no) VALUES (?, ?, ?)", 
                            (artist_id, n_node.text, i))

    aliases_node = elem.find('aliases')
    if aliases_node is not None:
        for i, a_node in enumerate(aliases_node.findall('name')):
            if 'id' in a_node.attrib and a_node.text:
                try:
                    a_id = int(a_node.attrib['id'])
                    curr.execute("INSERT OR IGNORE INTO artist_aliases (artist_id, alias_artist_id, alias_name, seq_no) VALUES (?, ?, ?, ?)", 
                                (artist_id, a_id, a_node.text, i))
                except: pass

    m_node = elem.find('members')
    if m_node is not None:
        for i, n in enumerate(m_node.findall('name')):
            if 'id' in n.attrib and n.text:
                try:
                    r_id = int(n.attrib['id'])
                    curr.execute("INSERT OR IGNORE INTO artist_memberships (artist_id, related_artist_id, related_artist_name, relation_type, seq_no) VALUES (?, ?, ?, ?, ?)", 
                                (artist_id, r_id, n.text, 'group_has_member', i))
                except: pass
                
    g_node = elem.find('groups')
    if g_node is not None:
        for i, n in enumerate(g_node.findall('name')):
            if 'id' in n.attrib and n.text:
                try:
                    r_id = int(n.attrib['id'])
                    curr.execute("INSERT OR IGNORE INTO artist_memberships (artist_id, related_artist_id, related_artist_name, relation_type, seq_no) VALUES (?, ?, ?, ?, ?)", 
                                (artist_id, r_id, n.text, 'member_of_group', i))
                except: pass

def logic_masters(curr, elem):
    try: master_id = int(elem.attrib['id'])
    except: return
    main_release = get_text(elem, 'main_release')
    main_release_id = int(main_release) if main_release else None
    title = get_text(elem, 'title', '')
    year_str = get_text(elem, 'year')
    year = int(year_str) if year_str and year_str.isdigit() else None
    data_quality = get_text(elem, 'data_quality')

    curr.execute("""
        INSERT OR IGNORE INTO masters (master_id, main_release_id, title, year, data_quality)
        VALUES (?, ?, ?, ?, ?)
    """, (master_id, main_release_id, title, year, data_quality))

    genres_node = elem.find('genres')
    if genres_node is not None:
        for i, g_node in enumerate(genres_node.findall('genre')):
            if g_node.text:
                curr.execute("INSERT OR IGNORE INTO master_genres (master_id, genre, seq_no) VALUES (?, ?, ?)", 
                            (master_id, g_node.text, i))

    styles_node = elem.find('styles')
    if styles_node is not None:
        for i, s_node in enumerate(styles_node.findall('style')):
            if s_node.text:
                curr.execute("INSERT OR IGNORE INTO master_styles (master_id, style, seq_no) VALUES (?, ?, ?)", 
                            (master_id, s_node.text, i))
                            
    artists_node = elem.find('artists')
    if artists_node is not None:
        for i, a_node in enumerate(artists_node.findall('artist')):
            a_id_str = get_text(a_node, 'id')
            try:
                a_id = int(a_id_str) if a_id_str else None
                a_name = get_text(a_node, 'name', '')
                anv = get_text(a_node, 'anv')
                join_p = get_text(a_node, 'join')
                curr.execute("INSERT OR IGNORE INTO master_artist_credits (master_id, artist_id, artist_name, anv, join_phrase, seq_no) VALUES (?, ?, ?, ?, ?, ?)", 
                            (master_id, a_id, a_name, anv, join_p, i))
            except: pass
            
    videos_node = elem.find('videos')
    if videos_node is not None:
        for i, v_node in enumerate(videos_node.findall('video')):
            src = v_node.attrib.get('src', '')
            duration_str = v_node.attrib.get('duration')
            duration = int(duration_str) if duration_str and duration_str.isdigit() else None
            embed_str = v_node.attrib.get('embed')
            embed = 1 if embed_str and embed_str.lower() == 'true' else 0
            v_title = get_text(v_node, 'title')
            v_desc = get_text(v_node, 'description')
            
            curr.execute("INSERT OR IGNORE INTO master_videos (master_id, src, duration_seconds, title, description, embed, seq_no) VALUES (?, ?, ?, ?, ?, ?, ?)", 
                        (master_id, src, duration, v_title, v_desc, embed, i))

def logic_releases(curr, elem):
    try: release_id = int(elem.attrib['id'])
    except: return
    
    master_id = None
    master_is_main = 0
    master_node = elem.find('master_id')
    if master_node is not None:
        try: master_id = int(master_node.text)
        except: pass
        master_is_main = 1 if master_node.attrib.get('is_main_release') == 'true' else 0
        
    title = get_text(elem, 'title', '')
    country = get_text(elem, 'country')
    released_raw = get_text(elem, 'released')
    notes = get_text(elem, 'notes')
    data_quality = get_text(elem, 'data_quality')

    curr.execute("""
        INSERT OR IGNORE INTO releases (release_id, master_id, master_is_main_release, title, country, released_raw, notes, data_quality)
        VALUES (?, ?, ?, ?, ?, ?, ?, ?)
    """, (release_id, master_id, master_is_main, title, country, released_raw, notes, data_quality))

    genres_node = elem.find('genres')
    if genres_node is not None:
        for i, n in enumerate(genres_node.findall('genre')):
            if n.text:
                curr.execute("INSERT OR IGNORE INTO release_genres (release_id, genre, seq_no) VALUES (?, ?, ?)", (release_id, n.text, i))

    styles_node = elem.find('styles')
    if styles_node is not None:
        for i, n in enumerate(styles_node.findall('style')):
            if n.text:
                curr.execute("INSERT OR IGNORE INTO release_styles (release_id, style, seq_no) VALUES (?, ?, ?)", (release_id, n.text, i))

    labels_node = elem.find('labels')
    if labels_node is not None:
        for i, n in enumerate(labels_node.findall('label')):
            l_id_str = n.attrib.get('id')
            l_id = int(l_id_str) if l_id_str and l_id_str.isdigit() else None
            l_name = n.attrib.get('name', '')
            catno = n.attrib.get('catno')
            curr.execute("INSERT OR IGNORE INTO release_labels (release_id, label_id, label_name, catno, seq_no) VALUES (?, ?, ?, ?, ?)", 
                        (release_id, l_id, l_name, catno, i))

    artists_node = elem.find('artists')
    if artists_node is not None:
        for i, a in enumerate(artists_node.findall('artist')):
            a_id_str = get_text(a, 'id')
            a_id = int(a_id_str) if a_id_str and a_id_str.isdigit() else None
            curr.execute("INSERT OR IGNORE INTO release_artist_credits (release_id, artist_id, artist_name, anv, join_phrase, seq_no) VALUES (?, ?, ?, ?, ?, ?)", 
                        (release_id, a_id, get_text(a, 'name', ''), get_text(a, 'anv'), get_text(a, 'join'), i))

    eartists_node = elem.find('extraartists')
    if eartists_node is not None:
        for i, a in enumerate(eartists_node.findall('artist')):
            a_id_str = get_text(a, 'id')
            a_id = int(a_id_str) if a_id_str and a_id_str.isdigit() else None
            curr.execute("INSERT OR IGNORE INTO release_extraartist_credits (release_id, artist_id, artist_name, anv, role_raw, tracks_raw, seq_no) VALUES (?, ?, ?, ?, ?, ?, ?)", 
                        (release_id, a_id, get_text(a, 'name', ''), get_text(a, 'anv'), get_text(a, 'role', ''), get_text(a, 'tracks'), i))

    formats_node = elem.find('formats')
    if formats_node is not None:
        for i, f in enumerate(formats_node.findall('format')):
            f_name = f.attrib.get('name', '')
            qty_str = f.attrib.get('qty')
            qty = int(qty_str) if qty_str and qty_str.isdigit() else None
            t_desc = f.attrib.get('text')
            
            curr.execute("INSERT INTO release_formats (release_id, name, qty, text_desc, seq_no) VALUES (?, ?, ?, ?, ?)", 
                        (release_id, f_name, qty, t_desc, i))
            f_id = curr.lastrowid
            
            descs_node = f.find('descriptions')
            if descs_node is not None:
                for j, d in enumerate(descs_node.findall('description')):
                    if d.text:
                        curr.execute("INSERT OR IGNORE INTO release_format_descriptions (release_format_id, description, seq_no) VALUES (?, ?, ?)", 
                                    (f_id, d.text, j))

    identifiers_node = elem.find('identifiers')
    if identifiers_node is not None:
        for i, idt in enumerate(identifiers_node.findall('identifier')):
            itype = idt.attrib.get('type', '')
            value = idt.attrib.get('value', '')
            desc = idt.attrib.get('description')
            curr.execute("INSERT OR IGNORE INTO release_identifiers (release_id, identifier_type, description, value, seq_no) VALUES (?, ?, ?, ?, ?)", 
                        (release_id, itype, desc, value, i))

    companies_node = elem.find('companies')
    if companies_node is not None:
        for i, comp in enumerate(companies_node.findall('company')):
            c_id_str = get_text(comp, 'id')
            c_id = int(c_id_str) if c_id_str and c_id_str.isdigit() else None
            curr.execute("INSERT OR IGNORE INTO release_companies (release_id, company_id, company_name, entity_type_code, entity_type_name, catno, seq_no) VALUES (?, ?, ?, ?, ?, ?, ?)", 
                        (release_id, c_id, get_text(comp, 'name', ''), get_text(comp, 'entity_type'), get_text(comp, 'entity_type_name', ''), get_text(comp, 'catno'), i))

    videos_node = elem.find('videos')
    if videos_node is not None:
        for i, v_node in enumerate(videos_node.findall('video')):
            src = v_node.attrib.get('src', '')
            duration_str = v_node.attrib.get('duration')
            duration = int(duration_str) if duration_str and duration_str.isdigit() else None
            embed_str = v_node.attrib.get('embed')
            embed = 1 if embed_str and embed_str.lower() == 'true' else 0
            v_title = get_text(v_node, 'title')
            v_desc = get_text(v_node, 'description')
            curr.execute("INSERT OR IGNORE INTO release_videos (release_id, src, duration_seconds, title, description, embed, seq_no) VALUES (?, ?, ?, ?, ?, ?, ?)", 
                        (release_id, src, duration, v_title, v_desc, embed, i))

    tracklist_node = elem.find('tracklist')
    if tracklist_node is not None:
        for i, t in enumerate(tracklist_node.findall('track')):
            curr.execute("INSERT INTO tracks (release_id, parent_track_id, position_raw, title, duration_raw, track_type, seq_no) VALUES (?, NULL, ?, ?, ?, NULL, ?)", 
                        (release_id, get_text(t, 'position'), get_text(t, 'title', ''), get_text(t, 'duration'), i))
            t_id = curr.lastrowid
            
            t_artists = t.find('artists')
            if t_artists is not None:
                for j, a in enumerate(t_artists.findall('artist')):
                    a_id_str = get_text(a, 'id')
                    a_id = int(a_id_str) if a_id_str and a_id_str.isdigit() else None
                    curr.execute("INSERT OR IGNORE INTO track_artist_credits (track_id, artist_id, artist_name, anv, join_phrase, seq_no) VALUES (?, ?, ?, ?, ?, ?)", 
                                (t_id, a_id, get_text(a, 'name', ''), get_text(a, 'anv'), get_text(a, 'join'), j))

            t_eartists = t.find('extraartists')
            if t_eartists is not None:
                for j, a in enumerate(t_eartists.findall('artist')):
                    a_id_str = get_text(a, 'id')
                    a_id = int(a_id_str) if a_id_str and a_id_str.isdigit() else None
                    curr.execute("INSERT OR IGNORE INTO track_extraartist_credits (track_id, artist_id, artist_name, anv, role_raw, seq_no) VALUES (?, ?, ?, ?, ?, ?)", 
                                (t_id, a_id, get_text(a, 'name', ''), get_text(a, 'anv'), get_text(a, 'role', ''), j))


if __name__ == '__main__':
    print("Inizializzando database test_discogs.db (GZ, Multi-Core PRAGMA WAL, Checkpoints)...")
    init_db()
    
    checkpoints = load_checkpoints()
    print(f"Checkpoints iniziali trovati: {checkpoints}")
    
    if checkpoints:
        print("ATTENZIONE: Esecuzione ripresa. Fast-forwarding in corso nei processi (impiegherà qualche secondo se il numero è alto)...")
    
    prog_q = Queue()
    
    configs = [
        ('discogs_20260301_labels.xml.gz', 'label', logic_labels, checkpoints.get('label', 0)),
        ('discogs_20260301_artists.xml.gz', 'artist', logic_artists, checkpoints.get('artist', 0)),
        ('discogs_20260301_masters.xml.gz', 'master', logic_masters, checkpoints.get('master', 0)),
        ('discogs_20260301_releases.xml.gz', 'release', logic_releases, checkpoints.get('release', 0)),
    ]
    
    processes = []
    for filepath, tag, logic_func, offset in configs:
        p = Process(target=worker_loop, args=(filepath, tag, logic_func, prog_q, offset))
        p.start()
        processes.append(p)
    
    counts = { 'label': checkpoints.get('label', 0), 'artist': checkpoints.get('artist', 0), 'master': checkpoints.get('master', 0), 'release': checkpoints.get('release', 0) }
    done = { 'label': False, 'artist': False, 'master': False, 'release': False }
    
    last_save_time = time.time()
    
    try:
        while not all(done.values()):
            # Lettura non bloccante con timeout per stampare e salvare costantemente
            try:
                msg = prog_q.get(timeout=0.5)
                tag, count, is_done = msg
                counts[tag] = count
                if is_done:
                    done[tag] = True
            except:
                pass
            
            sys.stdout.write(f"\r[LBL] {counts['label']:<7} | [ART] {counts['artist']:<7} | [MST] {counts['master']:<7} | [REL] {counts['release']:<7}")
            sys.stdout.flush()
            
            # Salva checkpoint ogni 5 secondi
            if time.time() - last_save_time > 5.0:
                save_checkpoints(counts)
                last_save_time = time.time()
                
    except KeyboardInterrupt:
        print("\n\nInterruzione manuale (Ctrl+C). Attendo terminazione sicura dei worker e salvo i checkpoint...")
        for p in processes:
            p.terminate()
            
    for p in processes:
        p.join()
        
    # Salvataggio finale
    save_checkpoints(counts)
    print("\n\nImportazione terminata o interrotta regolarmente. Checkpoint salvato.")
