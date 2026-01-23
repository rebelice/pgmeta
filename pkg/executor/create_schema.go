// pkg/executor/create_schema.go
package executor

import (
	"fmt"

	"github.com/pgmeta/pgddl/pkg/catalog"
	"github.com/pgmeta/pgddl/pkg/parser"
)

// ExecuteCreateSchema executes a CREATE SCHEMA statement.
// It follows PostgreSQL's CreateSchemaCommand() pattern:
// 1. Check if schema exists (handle IF NOT EXISTS)
// 2. Allocate OID for new namespace
// 3. Create pg_namespace entry
// 4. Return nil on success
func (e *Executor) ExecuteCreateSchema(stmt *parser.CreateSchemaStmt) error {
	// 1. Check if schema already exists
	if _, found := e.catalog.GetNamespaceByName(stmt.SchemaName); found {
		if stmt.IfNotExists {
			// IF NOT EXISTS - silently succeed
			return nil
		}
		return fmt.Errorf("schema %q already exists", stmt.SchemaName)
	}

	// 2. Allocate OID for new namespace
	nsOid := e.catalog.AllocateOid()

	// 3. Create pg_namespace entry
	ns := &catalog.PgNamespace{
		Oid:     nsOid,
		Nspname: stmt.SchemaName,
		// Nspowner would be set to the current user in a real implementation
		// Nspacl would contain access privileges
	}
	e.catalog.InsertNamespace(ns)

	return nil
}
