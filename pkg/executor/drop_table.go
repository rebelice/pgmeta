// pkg/executor/drop_table.go
package executor

import (
	"fmt"

	"github.com/pgmeta/pgddl/pkg/catalog"
	"github.com/pgmeta/pgddl/pkg/parser"
)

// ExecuteDropTable executes a DROP TABLE statement.
// It follows PostgreSQL's RemoveRelations() pattern:
// 1. Resolve each table reference
// 2. Handle IF EXISTS for missing tables
// 3. For each table, call dropRelation to handle cascade drops
func (e *Executor) ExecuteDropTable(stmt *parser.DropTableStmt) error {
	for _, tableRef := range stmt.Tables {
		// Resolve namespace
		nsOid, err := e.resolveNamespace(tableRef.SchemaName)
		if err != nil {
			if stmt.IfExists {
				continue // IF EXISTS - silently skip tables in missing schemas
			}
			return fmt.Errorf("DROP TABLE: %w", err)
		}

		// Look up the relation
		cls, found := e.catalog.GetClassByName(nsOid, tableRef.TableName)
		if !found {
			if stmt.IfExists {
				continue // IF EXISTS - silently skip missing tables
			}
			return fmt.Errorf("table %q does not exist", tableRef.TableName)
		}

		// Drop the relation
		if err := e.dropRelation(cls, stmt.Cascade); err != nil {
			return fmt.Errorf("DROP TABLE %q: %w", tableRef.TableName, err)
		}
	}

	return nil
}

// dropRelation drops a relation and all its dependent objects.
// It implements PostgreSQL's cascade drop logic:
// 1. Get all dependents of this relation
// 2. For DepInternal/DepAuto: auto-drop the dependent
// 3. For DepNormal: cascade or error
// 4. Delete indexes
// 5. Delete attributes
// 6. Delete constraints
// 7. Delete row type and array type
// 8. Delete the relation
func (e *Executor) dropRelation(rel *catalog.PgClass, cascade bool) error {
	relOid := rel.Oid

	// 1. Get all objects that depend on this relation
	dependents := e.catalog.GetDependents(catalog.PgClassOid, relOid)

	for _, dep := range dependents {
		switch dep.Deptype {
		case catalog.DepInternal, catalog.DepAuto:
			// Auto-drop: these are automatically dropped with the relation
			if err := e.dropObjectByClassOid(dep.Classid, dep.Objid); err != nil {
				return fmt.Errorf("dropping dependent object: %w", err)
			}
		case catalog.DepNormal:
			// Normal dependency: requires CASCADE or error
			if !cascade {
				return fmt.Errorf("cannot drop table because other objects depend on it (use CASCADE)")
			}
			if err := e.dropObjectByClassOid(dep.Classid, dep.Objid); err != nil {
				return fmt.Errorf("dropping dependent object: %w", err)
			}
		case catalog.DepPin:
			// Pinned objects cannot be dropped
			return fmt.Errorf("cannot drop pinned object")
		}
	}

	// 2. Delete indexes for this relation
	indexes := e.catalog.GetIndexesByRelid(relOid)
	for _, idx := range indexes {
		// Delete the index class entry
		e.catalog.DeleteClass(idx.Indexrelid)
		// Delete the pg_index entry
		e.catalog.DeleteIndex(idx.Indexrelid)
		// Delete dependencies of the index
		e.catalog.DeleteDependsByDepender(catalog.PgClassOid, idx.Indexrelid)
	}

	// 3. Delete attributes
	e.catalog.DeleteAttributesByRelid(relOid)

	// 4. Delete constraints on this relation
	// We need to find constraints by looking at dependents or iterating
	// For now, we rely on the dependency system to have recorded constraint deps
	// Constraints that reference this table should be dropped via dependents above

	// 5. Delete row type and array type
	if rel.Reltype != catalog.InvalidOid {
		// Get the row type to find the array type
		rowType, found := e.catalog.GetTypeByOid(rel.Reltype)
		if found && rowType.Typarray != catalog.InvalidOid {
			// Delete array type first
			e.catalog.DeleteType(rowType.Typarray)
		}
		// Delete row type
		e.catalog.DeleteType(rel.Reltype)
	}

	// 6. Delete dependencies of this relation (what it depends on)
	e.catalog.DeleteDependsByDepender(catalog.PgClassOid, relOid)

	// 7. Delete the relation itself
	e.catalog.DeleteClass(relOid)

	return nil
}

// dropObjectByClassOid dispatches drop by the catalog class OID.
// This handles dropping different types of objects based on which
// system catalog they belong to.
func (e *Executor) dropObjectByClassOid(classOid, objOid catalog.Oid) error {
	switch classOid {
	case catalog.PgClassOid:
		// It's a relation (table, index, view, etc.)
		cls, found := e.catalog.GetClassByOid(objOid)
		if !found {
			return nil // Already dropped
		}
		// For indexes, just delete the class entry
		if cls.Relkind == catalog.RelKindIndex {
			e.catalog.DeleteClass(objOid)
			e.catalog.DeleteIndex(objOid)
			e.catalog.DeleteDependsByDepender(catalog.PgClassOid, objOid)
			return nil
		}
		// For other relations, do full drop
		return e.dropRelation(cls, true) // cascade within cascade

	case catalog.PgConstraintOid:
		// It's a constraint
		e.catalog.DeleteConstraint(objOid)
		e.catalog.DeleteDependsByDepender(catalog.PgConstraintOid, objOid)
		return nil

	case catalog.PgTypeOid:
		// It's a type
		e.catalog.DeleteType(objOid)
		e.catalog.DeleteDependsByDepender(catalog.PgTypeOid, objOid)
		return nil

	case catalog.PgAttrdefOid:
		// It's an attribute default
		e.catalog.DeleteAttrdef(objOid)
		e.catalog.DeleteDependsByDepender(catalog.PgAttrdefOid, objOid)
		return nil

	default:
		// Unknown class - just delete dependencies
		e.catalog.DeleteDependsByDepender(classOid, objOid)
		return nil
	}
}
