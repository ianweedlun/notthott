package oracle2

import _ "embed"

// SchemaSQL is the canonical PostgreSQL DDL for Oracle v2 (Wikibase statement model).
//
//go:embed schema.sql
var SchemaSQL string
