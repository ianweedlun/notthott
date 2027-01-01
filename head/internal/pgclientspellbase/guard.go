package pgclientspellbase

import "fmt"

// AllowIngestWrite enforces the prod interlock for Vault ingest applies.
func AllowIngestWrite(dbname string, apply bool, allowProd bool, confirmDB string) error {
	if !apply {
		return nil
	}
	if dbname == ProdDBName {
		if !allowProd {
			return fmt.Errorf("refusing to write to database %q: prod writes require --allow-prod-vault-ingest", dbname)
		}
		if confirmDB != ProdDBName {
			return fmt.Errorf("refusing to write to database %q: prod writes require --confirm-db=%s", dbname, ProdDBName)
		}
	}
	return nil
}

// AllowRunWrite enforces the prod interlock for Ledger run applies.
func AllowRunWrite(dbname string, apply bool, allowProd bool, confirmDB string) error {
	if !apply {
		return nil
	}
	if dbname == ProdDBName {
		if !allowProd {
			return fmt.Errorf("refusing to write to database %q: prod writes require --allow-prod-ledger-run", dbname)
		}
		if confirmDB != ProdDBName {
			return fmt.Errorf("refusing to write to database %q: prod writes require --confirm-db=%s", dbname, ProdDBName)
		}
	}
	return nil
}
