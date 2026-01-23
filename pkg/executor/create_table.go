// pkg/executor/create_table.go
package executor

import (
	"fmt"

	"github.com/pgmeta/pgddl/pkg/catalog"
	"github.com/pgmeta/pgddl/pkg/parser"
)

// ExecuteCreateTable executes a CREATE TABLE statement.
// It follows PostgreSQL's DefineRelation() pattern:
// 1. Resolve namespace
// 2. Check if relation exists (handle IF NOT EXISTS)
// 3. Allocate OIDs (relOid, typeOid, arrayOid)
// 4. Create row type (TypeTypeComposite, Typcategory='C')
// 5. Create array type (Typname="_"+tablename, Typcategory='A')
// 6. Determine persistence (p=permanent, t=temp, u=unlogged)
// 7. Create pg_class entry
// 8. Add columns with type resolution, dependencies
// 9. Handle column constraints (PK, UNIQUE, FK, CHECK)
// 10. Handle table constraints
// 11. Record namespace dependency
func (e *Executor) ExecuteCreateTable(stmt *parser.CreateTableStmt) error {
	// 1. Resolve namespace
	nsOid, err := e.resolveNamespace(stmt.SchemaName)
	if err != nil {
		return fmt.Errorf("CREATE TABLE: %w", err)
	}

	// 2. Check if relation exists
	if _, found := e.catalog.GetClassByName(nsOid, stmt.TableName); found {
		if stmt.IfNotExists {
			// IF NOT EXISTS - silently succeed
			return nil
		}
		return fmt.Errorf("relation %q already exists", stmt.TableName)
	}

	// 3. Allocate OIDs (relOid, typeOid, arrayOid)
	relOid := e.catalog.AllocateOid()
	typeOid := e.catalog.AllocateOid()
	arrayOid := e.catalog.AllocateOid()

	// 4. Create row type (composite type)
	rowType := &catalog.PgType{
		Oid:          typeOid,
		Typname:      stmt.TableName,
		Typnamespace: nsOid,
		Typlen:       -1, // composite types have variable length
		Typbyval:     false,
		Typtype:      catalog.TypeTypeComposite,
		Typcategory:  'C', // Composite
		Typisdefined: true,
		Typdelim:     ',',
		Typrelid:     relOid,   // Points to the relation
		Typarray:     arrayOid, // Points to the array type
		Typalign:     'd',      // double alignment
		Typstorage:   'x',      // extended storage
	}
	e.catalog.InsertType(rowType)

	// 5. Create array type for the row type
	arrayType := &catalog.PgType{
		Oid:          arrayOid,
		Typname:      "_" + stmt.TableName,
		Typnamespace: nsOid,
		Typlen:       -1,
		Typbyval:     false,
		Typtype:      catalog.TypeTypeBase,
		Typcategory:  'A', // Array
		Typisdefined: true,
		Typdelim:     ',',
		Typelem:      typeOid,  // Element type is the row type
		Typarray:     arrayOid, // Self-referential for arrays
		Typalign:     'd',
		Typstorage:   'x',
	}
	e.catalog.InsertType(arrayType)

	// 6. Determine persistence
	var persistence byte = 'p' // permanent (default)
	if stmt.Temporary {
		persistence = 't'
	} else if stmt.Unlogged {
		persistence = 'u'
	}

	// 7. Create pg_class entry
	cls := &catalog.PgClass{
		Oid:            relOid,
		Relname:        stmt.TableName,
		Relnamespace:   nsOid,
		Reltype:        typeOid,
		Relpersistence: persistence,
		Relkind:        catalog.RelKindRelation,
		Relnatts:       int16(len(stmt.Columns)),
		Relispopulated: true, // tables are always populated
		Relispartition: false,
	}
	e.catalog.InsertClass(cls)

	// 8. Add columns
	for i, colDef := range stmt.Columns {
		if err := e.addColumn(relOid, nsOid, int16(i+1), colDef); err != nil {
			return fmt.Errorf("CREATE TABLE: column %q: %w", colDef.Name, err)
		}
	}

	// 9. Handle column constraints
	for i, colDef := range stmt.Columns {
		attnum := int16(i + 1)
		for _, constraint := range colDef.Constraints {
			if err := e.handleColumnConstraint(relOid, nsOid, attnum, colDef.Name, constraint); err != nil {
				return fmt.Errorf("CREATE TABLE: column %q constraint: %w", colDef.Name, err)
			}
		}
	}

	// 10. Handle table constraints
	for _, constraint := range stmt.Constraints {
		if err := e.handleTableConstraint(relOid, nsOid, constraint); err != nil {
			return fmt.Errorf("CREATE TABLE: constraint %q: %w", constraint.Name, err)
		}
	}

	// 11. Record namespace dependency
	e.catalog.InsertDepend(&catalog.PgDepend{
		Classid:    catalog.PgClassOid,
		Objid:      relOid,
		Objsubid:   0,
		Refclassid: catalog.PgNamespaceOid,
		Refobjid:   nsOid,
		Deptype:    catalog.DepNormal,
	})

	return nil
}

// addColumn adds a column to a relation.
func (e *Executor) addColumn(relOid, nsOid catalog.Oid, attnum int16, colDef *parser.ColumnDef) error {
	// Resolve the type
	typeOid, err := e.resolveTypeName(colDef.TypeName)
	if err != nil {
		return err
	}

	// Get type info for attribute properties
	typ, found := e.catalog.GetTypeByOid(typeOid)
	if !found {
		return fmt.Errorf("type OID %d not found", typeOid)
	}

	// Create attribute
	attr := &catalog.PgAttribute{
		Attrelid:   relOid,
		Attname:    colDef.Name,
		Atttypid:   typeOid,
		Attlen:     typ.Typlen,
		Attnum:     attnum,
		Atttypmod:  -1, // No type modifier by default
		Attbyval:   typ.Typbyval,
		Attalign:   typ.Typalign,
		Attstorage: typ.Typstorage,
		Attnotnull: colDef.NotNull,
		Attislocal: true,
	}

	// Handle array dimensions
	if colDef.TypeName != nil && colDef.TypeName.IsArray {
		attr.Attndims = int16(colDef.TypeName.ArrayDim)
		if attr.Attndims == 0 {
			attr.Attndims = 1
		}
	}

	e.catalog.InsertAttribute(attr)

	// Record type dependency
	e.catalog.InsertDepend(&catalog.PgDepend{
		Classid:     catalog.PgAttributeOid,
		Objid:       relOid,
		Objsubid:    int32(attnum),
		Refclassid:  catalog.PgTypeOid,
		Refobjid:    typeOid,
		Refobjsubid: 0,
		Deptype:     catalog.DepNormal,
	})

	// Handle default value
	if colDef.Default != nil {
		defOid := e.catalog.AllocateOid()
		rawExpr, ok := colDef.Default.(*parser.RawExpr)
		var exprText string
		if ok {
			exprText = rawExpr.Text
		}
		e.catalog.InsertAttrdef(&catalog.PgAttrdef{
			Oid:     defOid,
			Adrelid: relOid,
			Adnum:   attnum,
			Adbin:   exprText,
		})
		attr.Atthasdef = true
	}

	return nil
}

// handleColumnConstraint handles a constraint on a column definition.
func (e *Executor) handleColumnConstraint(relOid, nsOid catalog.Oid, attnum int16, colName string, constraint *parser.ColumnConstraint) error {
	switch constraint.Type {
	case parser.ConstraintPrimaryKey:
		return e.createPrimaryKeyConstraint(relOid, nsOid, constraint.Name, []string{colName}, []int16{attnum})
	case parser.ConstraintUnique:
		return e.createUniqueConstraint(relOid, nsOid, constraint.Name, []string{colName}, []int16{attnum})
	case parser.ConstraintForeignKey:
		return e.createForeignKeyConstraint(relOid, nsOid, constraint.Name, []string{colName}, []int16{attnum}, constraint)
	case parser.ConstraintCheck:
		return e.createCheckConstraint(relOid, nsOid, constraint.Name, constraint.Expr)
	case parser.ConstraintNotNull:
		// NOT NULL is handled during column creation
		return nil
	default:
		return nil // Unknown constraint type, skip
	}
}

// handleTableConstraint handles a table-level constraint.
func (e *Executor) handleTableConstraint(relOid, nsOid catalog.Oid, constraint *parser.TableConstraint) error {
	// Resolve column names to attnums
	attnums := make([]int16, len(constraint.Columns))
	for i, colName := range constraint.Columns {
		attr, found := e.catalog.GetAttributeByName(relOid, colName)
		if !found {
			return fmt.Errorf("column %q does not exist", colName)
		}
		attnums[i] = attr.Attnum
	}

	switch constraint.Type {
	case parser.ConstraintPrimaryKey:
		return e.createPrimaryKeyConstraint(relOid, nsOid, constraint.Name, constraint.Columns, attnums)
	case parser.ConstraintUnique:
		return e.createUniqueConstraint(relOid, nsOid, constraint.Name, constraint.Columns, attnums)
	case parser.ConstraintForeignKey:
		return e.createForeignKeyConstraintFromTable(relOid, nsOid, constraint, attnums)
	case parser.ConstraintCheck:
		return e.createCheckConstraint(relOid, nsOid, constraint.Name, constraint.Expr)
	default:
		return nil // Unknown constraint type, skip
	}
}

// createPrimaryKeyConstraint creates a primary key constraint.
func (e *Executor) createPrimaryKeyConstraint(relOid, nsOid catalog.Oid, name string, colNames []string, attnums []int16) error {
	// Generate constraint name if not provided
	if name == "" {
		cls, _ := e.catalog.GetClassByOid(relOid)
		if cls != nil {
			name = cls.Relname + "_pkey"
		}
	}

	// Create the index for the primary key
	indexOid, err := e.createConstraintIndex(relOid, nsOid, name, colNames, attnums, true, true)
	if err != nil {
		return err
	}

	// Create the constraint entry
	conOid := e.catalog.AllocateOid()
	con := &catalog.PgConstraint{
		Oid:          conOid,
		Conname:      name,
		Connamespace: nsOid,
		Contype:      catalog.ConstraintPrimaryKey,
		Conrelid:     relOid,
		Conindid:     indexOid,
		Convalidated: true,
		Conislocal:   true,
		Conkey:       attnums,
	}
	e.catalog.InsertConstraint(con)

	// Set Attnotnull for all PK columns
	for _, attnum := range attnums {
		attr, found := e.catalog.GetAttributeByNum(relOid, attnum)
		if found {
			attr.Attnotnull = true
		}
	}

	// Update table to indicate it has an index
	cls, _ := e.catalog.GetClassByOid(relOid)
	if cls != nil {
		cls.Relhasindex = true
	}

	return nil
}

// createUniqueConstraint creates a unique constraint.
func (e *Executor) createUniqueConstraint(relOid, nsOid catalog.Oid, name string, colNames []string, attnums []int16) error {
	// Generate constraint name if not provided
	if name == "" {
		cls, _ := e.catalog.GetClassByOid(relOid)
		if cls != nil {
			name = fmt.Sprintf("%s_%s_key", cls.Relname, colNames[0])
		}
	}

	// Create the index for the unique constraint
	indexOid, err := e.createConstraintIndex(relOid, nsOid, name, colNames, attnums, true, false)
	if err != nil {
		return err
	}

	// Create the constraint entry
	conOid := e.catalog.AllocateOid()
	con := &catalog.PgConstraint{
		Oid:          conOid,
		Conname:      name,
		Connamespace: nsOid,
		Contype:      catalog.ConstraintUnique,
		Conrelid:     relOid,
		Conindid:     indexOid,
		Convalidated: true,
		Conislocal:   true,
		Conkey:       attnums,
	}
	e.catalog.InsertConstraint(con)

	// Update table to indicate it has an index
	cls, _ := e.catalog.GetClassByOid(relOid)
	if cls != nil {
		cls.Relhasindex = true
	}

	return nil
}

// createForeignKeyConstraint creates a foreign key constraint from a column constraint.
func (e *Executor) createForeignKeyConstraint(relOid, nsOid catalog.Oid, name string, colNames []string, attnums []int16, constraint *parser.ColumnConstraint) error {
	// Resolve referenced table
	refRelOid, err := e.resolveTableName(nsOid, "", constraint.RefTable)
	if err != nil {
		return fmt.Errorf("foreign key: %w", err)
	}

	// Resolve referenced column
	var refAttnums []int16
	if constraint.RefColumn != "" {
		refAttr, found := e.catalog.GetAttributeByName(refRelOid, constraint.RefColumn)
		if !found {
			return fmt.Errorf("column %q does not exist in referenced table", constraint.RefColumn)
		}
		refAttnums = []int16{refAttr.Attnum}
	}

	// Generate constraint name if not provided
	if name == "" {
		cls, _ := e.catalog.GetClassByOid(relOid)
		if cls != nil {
			name = fmt.Sprintf("%s_%s_fkey", cls.Relname, colNames[0])
		}
	}

	// Create the constraint entry
	conOid := e.catalog.AllocateOid()
	con := &catalog.PgConstraint{
		Oid:           conOid,
		Conname:       name,
		Connamespace:  nsOid,
		Contype:       catalog.ConstraintForeignKey,
		Conrelid:      relOid,
		Confrelid:     refRelOid,
		Confupdtype:   fkActionToByte(constraint.OnUpdate),
		Confdeltype:   fkActionToByte(constraint.OnDelete),
		Confmatchtype: 's', // SIMPLE match by default
		Convalidated:  true,
		Conislocal:    true,
		Conkey:        attnums,
		Confkey:       refAttnums,
	}
	e.catalog.InsertConstraint(con)

	return nil
}

// createForeignKeyConstraintFromTable creates a foreign key constraint from a table constraint.
func (e *Executor) createForeignKeyConstraintFromTable(relOid, nsOid catalog.Oid, constraint *parser.TableConstraint, attnums []int16) error {
	// Resolve referenced table
	refRelOid, err := e.resolveTableName(nsOid, "", constraint.RefTable)
	if err != nil {
		return fmt.Errorf("foreign key: %w", err)
	}

	// Resolve referenced columns
	refAttnums := make([]int16, len(constraint.RefColumns))
	for i, colName := range constraint.RefColumns {
		refAttr, found := e.catalog.GetAttributeByName(refRelOid, colName)
		if !found {
			return fmt.Errorf("column %q does not exist in referenced table", colName)
		}
		refAttnums[i] = refAttr.Attnum
	}

	// Generate constraint name if not provided
	name := constraint.Name
	if name == "" {
		cls, _ := e.catalog.GetClassByOid(relOid)
		if cls != nil && len(constraint.Columns) > 0 {
			name = fmt.Sprintf("%s_%s_fkey", cls.Relname, constraint.Columns[0])
		}
	}

	// Create the constraint entry
	conOid := e.catalog.AllocateOid()
	con := &catalog.PgConstraint{
		Oid:           conOid,
		Conname:       name,
		Connamespace:  nsOid,
		Contype:       catalog.ConstraintForeignKey,
		Conrelid:      relOid,
		Confrelid:     refRelOid,
		Confupdtype:   fkActionToByte(constraint.OnUpdate),
		Confdeltype:   fkActionToByte(constraint.OnDelete),
		Confmatchtype: 's', // SIMPLE match by default
		Convalidated:  true,
		Conislocal:    true,
		Conkey:        attnums,
		Confkey:       refAttnums,
	}
	e.catalog.InsertConstraint(con)

	return nil
}

// createCheckConstraint creates a check constraint.
func (e *Executor) createCheckConstraint(relOid, nsOid catalog.Oid, name string, expr parser.Expr) error {
	// Generate constraint name if not provided
	if name == "" {
		cls, _ := e.catalog.GetClassByOid(relOid)
		if cls != nil {
			// Count existing check constraints to generate unique name
			name = fmt.Sprintf("%s_check", cls.Relname)
		}
	}

	// Extract expression text
	var exprText string
	if rawExpr, ok := expr.(*parser.RawExpr); ok {
		exprText = rawExpr.Text
	}

	// Create the constraint entry
	conOid := e.catalog.AllocateOid()
	con := &catalog.PgConstraint{
		Oid:          conOid,
		Conname:      name,
		Connamespace: nsOid,
		Contype:      catalog.ConstraintCheck,
		Conrelid:     relOid,
		Convalidated: true,
		Conislocal:   true,
		Conbin:       exprText,
	}
	e.catalog.InsertConstraint(con)

	// Update check count
	cls, _ := e.catalog.GetClassByOid(relOid)
	if cls != nil {
		cls.Relchecks++
	}

	return nil
}

// createConstraintIndex creates a pg_class and pg_index entry for a constraint index.
func (e *Executor) createConstraintIndex(relOid, nsOid catalog.Oid, name string, colNames []string, attnums []int16, isUnique, isPrimary bool) (catalog.Oid, error) {
	indexOid := e.catalog.AllocateOid()

	// Create pg_class entry for the index
	indexClass := &catalog.PgClass{
		Oid:            indexOid,
		Relname:        name,
		Relnamespace:   nsOid,
		Relkind:        catalog.RelKindIndex,
		Relnatts:       int16(len(attnums)),
		Relpersistence: 'p', // permanent
		Relispartition: false,
	}
	e.catalog.InsertClass(indexClass)

	// Create pg_index entry
	idx := &catalog.PgIndex{
		Indexrelid:   indexOid,
		Indrelid:     relOid,
		Indnatts:     int16(len(attnums)),
		Indnkeyatts:  int16(len(attnums)),
		Indisunique:  isUnique,
		Indisprimary: isPrimary,
		Indimmediate: true,
		Indisvalid:   true,
		Indisready:   true,
		Indislive:    true,
		Indkey:       attnums,
	}
	e.catalog.InsertIndex(idx)

	// Record dependency: index depends on table
	e.catalog.InsertDepend(&catalog.PgDepend{
		Classid:    catalog.PgClassOid,
		Objid:      indexOid,
		Objsubid:   0,
		Refclassid: catalog.PgClassOid,
		Refobjid:   relOid,
		Deptype:    catalog.DepAuto, // auto dependency - drop with table
	})

	return indexOid, nil
}

// resolveTableName resolves a table name to its OID.
func (e *Executor) resolveTableName(defaultNs catalog.Oid, schemaName, tableName string) (catalog.Oid, error) {
	var nsOid catalog.Oid
	if schemaName != "" {
		ns, found := e.catalog.GetNamespaceByName(schemaName)
		if !found {
			return catalog.InvalidOid, fmt.Errorf("schema %q does not exist", schemaName)
		}
		nsOid = ns.Oid
	} else {
		nsOid = defaultNs
	}

	cls, found := e.catalog.GetClassByName(nsOid, tableName)
	if !found {
		return catalog.InvalidOid, fmt.Errorf("relation %q does not exist", tableName)
	}

	return cls.Oid, nil
}

// fkActionToByte converts a parser.FKAction to the byte used in pg_constraint.
func fkActionToByte(action parser.FKAction) byte {
	switch action {
	case parser.FKActionNoAction:
		return 'a' // NO ACTION
	case parser.FKActionRestrict:
		return 'r' // RESTRICT
	case parser.FKActionCascade:
		return 'c' // CASCADE
	case parser.FKActionSetNull:
		return 'n' // SET NULL
	case parser.FKActionSetDefault:
		return 'd' // SET DEFAULT
	default:
		return 'a' // NO ACTION (default)
	}
}
