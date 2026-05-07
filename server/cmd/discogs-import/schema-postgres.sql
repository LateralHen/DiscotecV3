-- ========================================================================
-- SCHEMA POSTGRES — convertito da SQLite
-- ========================================================================
-- Per usare uno schema dedicato, decommentare le righe seguenti:
-- CREATE SCHEMA IF NOT EXISTS discogs;
-- SET search_path TO discogs, public;

-- ========================================================================
-- TABELLE MASTER GLOBALI
-- ========================================================================

-- ARTISTS ----------------------------------------------------------------
CREATE TABLE artists (
    artist_id BIGINT PRIMARY KEY,
    name      TEXT NOT NULL,
    realname  TEXT,
    profile   TEXT,
    data_quality TEXT
);

CREATE TABLE artist_urls (
    artist_id BIGINT      NOT NULL REFERENCES artists(artist_id),
    url       TEXT        NOT NULL,
    seq_no    INTEGER     NOT NULL,
    PRIMARY KEY (artist_id, seq_no)
);

CREATE TABLE artist_name_variations (
    artist_id      BIGINT  NOT NULL REFERENCES artists(artist_id),
    name_variation TEXT    NOT NULL,
    seq_no         INTEGER NOT NULL,
    PRIMARY KEY (artist_id, seq_no)
);

CREATE TABLE artist_aliases (
    artist_id       BIGINT  NOT NULL REFERENCES artists(artist_id),
    alias_artist_id BIGINT,          -- Riferimento debole a un altro artist_id
    alias_name      TEXT    NOT NULL,
    seq_no          INTEGER NOT NULL,
    PRIMARY KEY (artist_id, seq_no)
);

CREATE TABLE artist_memberships (
    artist_id            BIGINT       NOT NULL REFERENCES artists(artist_id),
    related_artist_id    BIGINT,
    related_artist_name  TEXT         NOT NULL,
    relation_type        VARCHAR(50)  NOT NULL, -- 'member_of_group' o 'group_has_member'
    seq_no               INTEGER      NOT NULL,
    PRIMARY KEY (artist_id, seq_no)
);

-- LABELS -----------------------------------------------------------------
CREATE TABLE labels (
    label_id        BIGINT PRIMARY KEY,
    name            TEXT NOT NULL,
    contactinfo     TEXT,
    profile         TEXT,
    data_quality    TEXT,
    parent_label_id BIGINT  -- weak reference, no FK (ordinamento import)
);

CREATE INDEX idx_labels_parent ON labels(parent_label_id);

CREATE TABLE label_urls (
    label_id BIGINT  NOT NULL REFERENCES labels(label_id),
    url      TEXT    NOT NULL,
    seq_no   INTEGER NOT NULL,
    PRIMARY KEY (label_id, seq_no)
);

CREATE TABLE label_sublabels (
    label_id       BIGINT  NOT NULL REFERENCES labels(label_id),
    sub_label_id   BIGINT,  -- weak reference, no FK (ordinamento import)
    sub_label_name TEXT    NOT NULL,
    seq_no         INTEGER NOT NULL,
    PRIMARY KEY (label_id, seq_no)
);

-- ========================================================================
-- ENTITÀ CORE: MASTERS & RELEASES
-- ========================================================================

-- MASTERS ----------------------------------------------------------------
CREATE TABLE masters (
    master_id       BIGINT PRIMARY KEY,
    main_release_id BIGINT,  -- FK debole: le release potrebbero essere caricate dopo
    title           TEXT    NOT NULL,
    year            INTEGER,
    data_quality    TEXT
);

CREATE TABLE master_genres (
    master_id BIGINT  NOT NULL REFERENCES masters(master_id),
    genre     TEXT    NOT NULL,
    seq_no    INTEGER NOT NULL,
    PRIMARY KEY (master_id, seq_no)
);

CREATE TABLE master_styles (
    master_id BIGINT  NOT NULL REFERENCES masters(master_id),
    style     TEXT    NOT NULL,
    seq_no    INTEGER NOT NULL,
    PRIMARY KEY (master_id, seq_no)
);

CREATE TABLE master_artist_credits (
    master_id   BIGINT  NOT NULL REFERENCES masters(master_id),
    artist_id   BIGINT,
    artist_name TEXT    NOT NULL,
    anv         TEXT,
    join_phrase TEXT,
    seq_no      INTEGER NOT NULL,
    PRIMARY KEY (master_id, seq_no)
);

CREATE INDEX idx_master_artist_credits_artist ON master_artist_credits(artist_id);

CREATE TABLE master_videos (
    master_id        BIGINT  NOT NULL REFERENCES masters(master_id),
    src              TEXT    NOT NULL,
    duration_seconds INTEGER,
    title            TEXT,
    description      TEXT,
    embed            BOOLEAN,
    seq_no           INTEGER NOT NULL,
    PRIMARY KEY (master_id, seq_no)
);

-- RELEASES ---------------------------------------------------------------
CREATE TABLE releases (
    release_id             BIGINT PRIMARY KEY,
    master_id              BIGINT  REFERENCES masters(master_id),
    master_is_main_release BOOLEAN,
    title                  TEXT    NOT NULL,
    country                TEXT,
    released_raw           TEXT,
    released_date          DATE,    -- Opzionale, parsato dal raw se possibile
    notes                  TEXT,
    data_quality           TEXT
);

CREATE INDEX idx_releases_master ON releases(master_id);

CREATE TABLE release_genres (
    release_id BIGINT  NOT NULL REFERENCES releases(release_id),
    genre      TEXT    NOT NULL,
    seq_no     INTEGER NOT NULL,
    PRIMARY KEY (release_id, seq_no)
);

CREATE TABLE release_styles (
    release_id BIGINT  NOT NULL REFERENCES releases(release_id),
    style      TEXT    NOT NULL,
    seq_no     INTEGER NOT NULL,
    PRIMARY KEY (release_id, seq_no)
);

-- ========================================================================
-- TABELLE PONTE DELLA RELEASE
-- ========================================================================

CREATE TABLE release_artist_credits (
    release_id  BIGINT  NOT NULL REFERENCES releases(release_id),
    artist_id   BIGINT,
    artist_name TEXT    NOT NULL,
    anv         TEXT,
    join_phrase TEXT,
    seq_no      INTEGER NOT NULL,
    PRIMARY KEY (release_id, seq_no)
);

CREATE INDEX idx_release_artist_credits_artist ON release_artist_credits(artist_id);

CREATE TABLE release_extraartist_credits (
    release_credit_id BIGINT      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    release_id        BIGINT      NOT NULL REFERENCES releases(release_id),
    artist_id         BIGINT,
    artist_name       TEXT        NOT NULL,
    anv               TEXT,
    role_raw          TEXT        NOT NULL,
    tracks_raw        TEXT,
    seq_no            INTEGER     NOT NULL
);

CREATE INDEX idx_release_extraartist_release ON release_extraartist_credits(release_id);
CREATE INDEX idx_release_extraartist_artist  ON release_extraartist_credits(artist_id);

CREATE TABLE release_labels (
    release_id  BIGINT  NOT NULL REFERENCES releases(release_id),
    label_id    BIGINT,
    label_name  TEXT    NOT NULL,
    catno       TEXT,
    seq_no      INTEGER NOT NULL,
    PRIMARY KEY (release_id, seq_no)
);

CREATE INDEX idx_release_labels_label ON release_labels(label_id);

CREATE TABLE release_formats (
    release_format_id BIGINT  GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    release_id        BIGINT  NOT NULL REFERENCES releases(release_id),
    name              TEXT    NOT NULL,
    qty               INTEGER,
    text_desc         TEXT,
    seq_no            INTEGER NOT NULL
);

CREATE INDEX idx_release_formats_release ON release_formats(release_id);

CREATE TABLE release_format_descriptions (
    release_format_id BIGINT  NOT NULL REFERENCES release_formats(release_format_id),
    description       TEXT    NOT NULL,
    seq_no            INTEGER NOT NULL,
    PRIMARY KEY (release_format_id, seq_no)
);

CREATE TABLE release_identifiers (
    release_id      BIGINT  NOT NULL REFERENCES releases(release_id),
    identifier_type TEXT    NOT NULL,
    description     TEXT,
    value           TEXT    NOT NULL,
    seq_no          INTEGER NOT NULL,
    PRIMARY KEY (release_id, seq_no)
);

CREATE TABLE release_companies (
    release_id       BIGINT  NOT NULL REFERENCES releases(release_id),
    company_id       BIGINT,
    company_name     TEXT    NOT NULL,
    entity_type_code INTEGER,
    entity_type_name TEXT    NOT NULL,
    catno            TEXT,
    seq_no           INTEGER NOT NULL,
    PRIMARY KEY (release_id, seq_no)
);

CREATE TABLE release_videos (
    release_id       BIGINT  NOT NULL REFERENCES releases(release_id),
    src              TEXT    NOT NULL,
    duration_seconds INTEGER,
    title            TEXT,
    description      TEXT,
    embed            BOOLEAN,
    seq_no           INTEGER NOT NULL,
    PRIMARY KEY (release_id, seq_no)
);

-- ========================================================================
-- TRACCE (TRACKLIST)
-- ========================================================================

CREATE TABLE tracks (
    track_id        BIGINT  GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    release_id      BIGINT  NOT NULL REFERENCES releases(release_id),
    parent_track_id BIGINT  REFERENCES tracks(track_id),  -- Per sub-tracks
    position_raw    TEXT,
    title           TEXT    NOT NULL,
    duration_raw    TEXT,
    track_type      TEXT,   -- es. 'track', 'heading', 'index'
    seq_no          INTEGER NOT NULL
);

CREATE INDEX idx_tracks_release       ON tracks(release_id);
CREATE INDEX idx_tracks_parent_track  ON tracks(parent_track_id);

CREATE TABLE track_artist_credits (
    track_id    BIGINT  NOT NULL REFERENCES tracks(track_id),
    artist_id   BIGINT,
    artist_name TEXT    NOT NULL,
    anv         TEXT,
    join_phrase TEXT,
    seq_no      INTEGER NOT NULL,
    PRIMARY KEY (track_id, seq_no)
);

CREATE INDEX idx_track_artist_credits_artist ON track_artist_credits(artist_id);

CREATE TABLE track_extraartist_credits (
    track_credit_id BIGINT  GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    track_id        BIGINT  NOT NULL REFERENCES tracks(track_id),
    artist_id       BIGINT,
    artist_name     TEXT    NOT NULL,
    anv             TEXT,
    role_raw        TEXT    NOT NULL,
    seq_no          INTEGER NOT NULL
);

CREATE INDEX idx_track_extraartist_track  ON track_extraartist_credits(track_id);
CREATE INDEX idx_track_extraartist_artist ON track_extraartist_credits(artist_id);

-- ========================================================================
-- INDICI PER LOOKUP FREQUENTI
-- ========================================================================

CREATE INDEX idx_rel_identifiers_value ON release_identifiers(value);  -- barcode
CREATE INDEX idx_rel_title             ON releases(title);
CREATE INDEX idx_art_name              ON artists(name);

-- ========================================================================
-- STATO IMPORT (per notifiche server)
-- ========================================================================

CREATE TABLE discogs_import_status (
    id         INTEGER     GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY,
    dump_date  DATE        NOT NULL,
    event      TEXT        NOT NULL,
    message    TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);