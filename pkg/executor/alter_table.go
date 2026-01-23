// pkg/executor/alter_table.go
package executor

import (
	"fmt"

	"github.com/pgmeta/pgddl/pkg/catalog"
	"github.com/pgmeta/pgddl/pkg/parser"
)

// ExecuteAlterTable executes an ALTER TABLE statement.
// It follows PostgreSQL's ATExecCmd() pattern, dispatching each command
// to the appropriate handler based on command type.
func (e *Executor) ExecuteAlterTable(stmt *parser.AlterTableStmt) error {
	// 1. Resolve namespace
	nsOid, err := e.resolveNamespace(stmt.SchemaName)
	if err != nil {
		return fmt.Errorf("ALTER TABLE: %w", err)
	}

	// 2. Look up the relation
	cls, found := e.catalog.GetClassByName(nsOid, stmt.TableName)
	if !found {
		return fmt.Errorf("relation %q does not exist", stmt.TableName)
	}

	// 3. Execute each command
	for _, cmd := range stmt.Commands {
		if err := e.executeAlterTableCmd(cls, nsOid, cmd); err != nil {
			return fmt.Errorf("ALTER TABLE %q: %w", stmt.TableName, err)
		}
	}

	return nil
}

// executeAlterTableCmd dispatches an ALTER TABLE command to the appropriate handler.
func (e *Executor) executeAlterTableCmd(cls *catalog.PgClass, nsOid catalog.Oid, cmd *parser.AlterTableCmd) error {
	switch cmd.Type {
	case parser.ATAddColumn:
		return e.alterTableAddColumn(cls, nsOid, cmd)
	case parser.ATDropColumn:
		return e.alterTableDropColumn(cls, cmd)
	case parser.ATSetNotNull:
		return e.alterTableSetNotNull(cls, cmd)
	case parser.ATDropNotNull:
		return e.alterTableDropNotNull(cls, cmd)
	case parser.ATAlterColumnType:
		return fmt.Errorf("ALTER COLUMN TYPE not yet implemented")
	case parser.ATSetDefault:
		return fmt.Errorf("SET DEFAULT not yet implemented")
	case parser.ATDropDefault:
		return fmt.Errorf("DROP DEFAULT not yet implemented")
	case parser.ATAddConstraint:
		return fmt.Errorf("ADD CONSTRAINT not yet implemented")
	case parser.ATDropConstraint:
		return fmt.Errorf("DROP CONSTRAINT not yet implemented")
	case parser.ATRenameColumn:
		return fmt.Errorf("RENAME COLUMN not yet implemented")
	case parser.ATRenameTable:
		return fmt.Errorf("RENAME TABLE not yet implemented")
	default:
		return fmt.Errorf("unknown ALTER TABLE command type: %d", cmd.Type)
	}
}

// alterTableAddColumn adds a new column to a table.
// It follows PostgreSQL's ATExecAddColumn() pattern:
// 1. Determine the new attnum (current Relnatts + 1)
// 2. Add the attribute using the same logic as CREATE TABLE
// 3. Increment Relnatts
func (e *Executor) alterTableAddColumn(cls *catalog.PgClass, nsOid catalog.Oid, cmd *parser.AlterTableCmd) error {
	if cmd.NewColumn == nil {
		return fmt.Errorf("ADD COLUMN: column definition is required")
	}

	colDef := cmd.NewColumn

	// Check if column already exists
	if _, found := e.catalog.GetAttributeByName(cls.Oid, colDef.Name); found {
		return fmt.Errorf("column %q of relation %q already exists", colDef.Name, cls.Relname)
	}

	// Determine new attnum: Relnatts + 1
	// Note: Relnatts counts all columns including dropped ones
	newAttnum := cls.Relnatts + 1

	// Add the column using the same helper as CREATE TABLE
	if err := e.addColumn(cls.Oid, nsOid, newAttnum, colDef); err != nil {
		return fmt.Errorf("ADD COLUMN %q: %w", colDef.Name, err)
	}

	// Increment Relnatts
	cls.Relnatts = newAttnum

	// Handle column constraints (e.g., NOT NULL constraint)
	for _, constraint := range colDef.Constraints {
		if err := e.handleColumnConstraint(cls.Oid, nsOid, newAttnum, colDef.Name, constraint); err != nil {
			return fmt.Errorf("ADD COLUMN %q constraint: %w", colDef.Name, err)
		}
	}

	return nil
}

// alterTableDropColumn marks a column as dropped.
// In PostgreSQL, dropped columns are not physically removed but marked as dropped.
// This follows PostgreSQL's ATExecDropColumn() pattern:
// 1. Find the column by name
// 2. Mark it as dropped (Attisdropped=true)
// 3. Rename it to a placeholder name
// Note: Relnatts is NOT decremented (matches PostgreSQL behavior)
func (e *Executor) alterTableDropColumn(cls *catalog.PgClass, cmd *parser.AlterTableCmd) error {
	colName := cmd.ColumnName

	// Find the column
	attr, found := e.catalog.GetAttributeByName(cls.Oid, colName)
	if !found {
		if cmd.IfExists {
			return nil // IF EXISTS - silently succeed
		}
		return fmt.Errorf("column %q of relation %q does not exist", colName, cls.Relname)
	}

	// Check if already dropped
	if attr.Attisdropped {
		if cmd.IfExists {
			return nil
		}
		return fmt.Errorf("column %q of relation %q does not exist", colName, cls.Relname)
	}

	// Mark as dropped
	attr.Attisdropped = true

	// Rename to a placeholder (PostgreSQL does this to free up the name)
	// The format is "........pg.dropped.N........" where N is attnum
	// This also updates the name index so the old name is no longer findable
	newName := fmt.Sprintf("........pg.dropped.%d........", attr.Attnum)
	e.catalog.UpdateAttributeName(cls.Oid, attr.Attnum, colName, newName)

	// Clear NOT NULL since dropped columns don't need it
	attr.Attnotnull = false

	// Note: We should also handle CASCADE to drop dependent objects
	// (constraints, indexes that include this column, etc.)
	// For now, this is a basic implementation

	return nil
}

// alterTableSetNotNull sets the NOT NULL constraint on a column.
// This follows PostgreSQL's ATExecSetNotNull() pattern.
func (e *Executor) alterTableSetNotNull(cls *catalog.PgClass, cmd *parser.AlterTableCmd) error {
	colName := cmd.ColumnName

	// Find the column
	attr, found := e.catalog.GetAttributeByName(cls.Oid, colName)
	if !found {
		return fmt.Errorf("column %q of relation %q does not exist", colName, cls.Relname)
	}

	// Check if already NOT NULL
	if attr.Attnotnull {
		// Already NOT NULL - this is a no-op in PostgreSQL
		return nil
	}

	// Set NOT NULL
	attr.Attnotnull = true

	return nil
}

// alterTableDropNotNull removes the NOT NULL constraint from a column.
// This follows PostgreSQL's ATExecDropNotNull() pattern.
func (e *Executor) alterTableDropNotNull(cls *catalog.PgClass, cmd *parser.AlterTableCmd) error {
	colName := cmd.ColumnName

	// Find the column
	attr, found := e.catalog.GetAttributeByName(cls.Oid, colName)
	if !found {
		return fmt.Errorf("column %q of relation %q does not exist", colName, cls.Relname)
	}

	// Note: PostgreSQL would check if column is part of a primary key
	// and refuse to drop NOT NULL in that case. For now, we skip that check.

	// Drop NOT NULL
	attr.Attnotnull = false

	return nil
}
