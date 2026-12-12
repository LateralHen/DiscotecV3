package db

import _ "embed"

// SchemaGestionale contiene le tabelle del gestionale V3 (catalogo e negozio).
// È rilanciabile: ogni oggetto usa IF NOT EXISTS.
//
//go:embed schema_gestionale.sql
var SchemaGestionale string
