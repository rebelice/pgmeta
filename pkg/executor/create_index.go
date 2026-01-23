// pkg/executor/create_index.go
package executor

import (
	"fmt"

	"github.com/pgmeta/pgddl/pkg/catalog"
	"github.com/pgmeta/pgddl/pkg/parser"
)

// ExecuteCreateIndex executes a CREATE INDEX statement.
// It follows PostgreSQL's DefineIndex() pattern:
// 1. Resolve namespace (default public)
// 2. Resolve table
// 3. Check if index exists (handle IF NOT EXISTS)
// 4. Allocate OID for index
// 5. Create pg_class entry (Relkind='i')
// 6. Resolve column names to attnums
// 7. Create pg_index entry
// 8. Update table's Relhasindex=true
// 9. Record dependency on table
func (e *Executor) ExecuteCreateIndex(stmt *parser.CreateIndexStmt) error {
	// 1. Resolve namespace (default to public)
	nsOid, err := e.resolveNamespace(stmt.SchemaName)
	if err != nil {
		return fmt.Errorf("CREATE INDEX: %w", err)
	}

	// 2. Resolve table
	tableOid, err := e.resolveTableName(nsOid, "", stmt.TableName)
	if err != nil {
		return fmt.Errorf("CREATE INDEX: table %q: %w", stmt.TableName, err)
	}

	// 3. Check if index already exists
	if _, found := e.catalog.GetClassByName(nsOid, stmt.IndexName); found {
		if stmt.IfNotExists {
			// IF NOT EXISTS - silently succeed
			return nil
		}
		return fmt.Errorf("relation %q already exists", stmt.IndexName)
	}

	// 6. Resolve column names to attnums (do this before allocating OID in case of error)
	attnums := make([]int16, 0, len(stmt.Columns))
	for _, col := range stmt.Columns {
		if col.Name != "" {
			// Column reference
			attr, found := e.catalog.GetAttributeByName(tableOid, col.Name)
			if !found {
				return fmt.Errorf("CREATE INDEX: column %q does not exist in table %q", col.Name, stmt.TableName)
			}
			attnums = append(attnums, attr.Attnum)
		} else if col.Expr != nil {
			// Expression index - use attnum 0 as PostgreSQL does
			attnums = append(attnums, 0)
		}
	}

	// 4. Allocate OID for index
	indexOid := e.catalog.AllocateOid()

	// 5. Create pg_class entry for the index
	indexClass := &catalog.PgClass{
		Oid:            indexOid,
		Relname:        stmt.IndexName,
		Relnamespace:   nsOid,
		Relkind:        catalog.RelKindIndex,
		Relnatts:       int16(len(stmt.Columns)),
		Relpersistence: 'p', // permanent (inherit from table in real PostgreSQL)
		Relispartition: false,
	}
	e.catalog.InsertClass(indexClass)

	// 7. Create pg_index entry
	idx := &catalog.PgIndex{
		Indexrelid:   indexOid,
		Indrelid:     tableOid,
		Indnatts:     int16(len(stmt.Columns)),
		Indnkeyatts:  int16(len(stmt.Columns) - len(stmt.Include)), // key columns (before INCLUDE)
		Indisunique:  stmt.Unique,
		Indisprimary: false, // CREATE INDEX doesn't create primary keys
		Indimmediate: true,
		Indisvalid:   true,
		Indisready:   true,
		Indislive:    true,
		Indkey:       attnums,
	}

	// Handle INCLUDE columns - they are added to Indkey but don't count as key columns
	if len(stmt.Include) > 0 {
		for _, colName := range stmt.Include {
			attr, found := e.catalog.GetAttributeByName(tableOid, colName)
			if !found {
				// Rollback the pg_class entry
				e.catalog.DeleteClass(indexOid)
				return fmt.Errorf("CREATE INDEX: INCLUDE column %q does not exist in table %q", colName, stmt.TableName)
			}
			idx.Indkey = append(idx.Indkey, attr.Attnum)
		}
		idx.Indnatts = int16(len(stmt.Columns) + len(stmt.Include))
		indexClass.Relnatts = int16(len(stmt.Columns) + len(stmt.Include))
	}

	// Handle WHERE clause (partial index)
	if stmt.Where != nil {
		if rawExpr, ok := stmt.Where.(*parser.RawExpr); ok {
			idx.Indpred = rawExpr.Text
		}
	}

	e.catalog.InsertIndex(idx)

	// 8. Update table's Relhasindex=true
	tableCls, _ := e.catalog.GetClassByOid(tableOid)
	if tableCls != nil {
		tableCls.Relhasindex = true
	}

	// 9. Record dependency: index depends on table (auto dependency)
	e.catalog.InsertDepend(&catalog.PgDepend{
		Classid:    catalog.PgClassOid,
		Objid:      indexOid,
		Objsubid:   0,
		Refclassid: catalog.PgClassOid,
		Refobjid:   tableOid,
		Deptype:    catalog.DepAuto, // auto dependency - drop with table
	})

	return nil
}
