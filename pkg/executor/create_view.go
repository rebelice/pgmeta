// pkg/executor/create_view.go
package executor

import (
	"fmt"

	"github.com/pgmeta/pgddl/pkg/catalog"
	"github.com/pgmeta/pgddl/pkg/parser"
)

// ExecuteCreateView executes a CREATE VIEW statement.
// It follows PostgreSQL's DefineView() pattern:
// 1. Resolve namespace
// 2. Check if view exists (handle IF NOT EXISTS, OR REPLACE)
// 3. If REPLACE and exists, drop old view first
// 4. Allocate OID
// 5. Create pg_class entry (Relkind='v')
// 6. Store the query (simplified - just store raw query text)
// 7. Record dependency on namespace
func (e *Executor) ExecuteCreateView(stmt *parser.CreateViewStmt) error {
	// 1. Resolve namespace
	nsOid, err := e.resolveNamespace(stmt.SchemaName)
	if err != nil {
		return fmt.Errorf("CREATE VIEW: %w", err)
	}

	// 2. Check if view/relation exists
	existingCls, exists := e.catalog.GetClassByName(nsOid, stmt.ViewName)
	if exists {
		// 3. Handle OR REPLACE
		if stmt.Replace {
			// Verify it's actually a view (can't replace a table with a view)
			if existingCls.Relkind != catalog.RelKindView {
				return fmt.Errorf("cannot replace relation %q with a view because it is not a view", stmt.ViewName)
			}
			// Drop the old view first
			if err := e.dropView(existingCls); err != nil {
				return fmt.Errorf("CREATE VIEW: dropping existing view: %w", err)
			}
		} else if stmt.IfNotExists {
			// IF NOT EXISTS - silently succeed
			return nil
		} else {
			return fmt.Errorf("relation %q already exists", stmt.ViewName)
		}
	}

	// 4. Allocate OID for the view
	viewOid := e.catalog.AllocateOid()

	// 5. Create pg_class entry for the view
	cls := &catalog.PgClass{
		Oid:            viewOid,
		Relname:        stmt.ViewName,
		Relnamespace:   nsOid,
		Reltype:        catalog.InvalidOid, // Views don't have a row type in simplified model
		Relpersistence: 'p',                // Views are permanent
		Relkind:        catalog.RelKindView,
		Relnatts:       int16(len(stmt.Columns)), // Number of columns (may be 0 if not explicitly specified)
		Relispopulated: true,                     // Views are considered populated
		Relispartition: false,
	}
	e.catalog.InsertClass(cls)

	// 6. Store the query
	// In a full implementation, we would store this in pg_rewrite as a rule.
	// For this simplified version, we can store it in Reloptions or a separate structure.
	// For now, we rely on the fact that the query was parsed and can be retrieved from the statement.
	// The query text is in stmt.Query.

	// 7. Record namespace dependency
	e.catalog.InsertDepend(&catalog.PgDepend{
		Classid:    catalog.PgClassOid,
		Objid:      viewOid,
		Objsubid:   0,
		Refclassid: catalog.PgNamespaceOid,
		Refobjid:   nsOid,
		Deptype:    catalog.DepNormal,
	})

	return nil
}

// dropView drops a view and its dependencies.
// This is a simplified version that just removes the view from pg_class.
func (e *Executor) dropView(view *catalog.PgClass) error {
	viewOid := view.Oid

	// Delete dependencies of this view (what it depends on)
	e.catalog.DeleteDependsByDepender(catalog.PgClassOid, viewOid)

	// Delete the view itself
	e.catalog.DeleteClass(viewOid)

	return nil
}
