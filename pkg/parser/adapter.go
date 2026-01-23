package parser

import (
	"fmt"
	"strings"

	"github.com/antlr4-go/antlr/v4"
	pgparser "github.com/bytebase/postgresql-parser"
)

// Parser wraps the bytebase PostgreSQL parser and provides methods
// to parse SQL into internal AST types.
type Parser struct {
	lexer  *pgparser.PostgreSQLLexer
	parser *pgparser.PostgreSQLParser
	tokens *antlr.CommonTokenStream
	input  antlr.CharStream
}

// NewParser creates a new Parser instance.
func NewParser() *Parser {
	p := &Parser{
		input: antlr.NewInputStream(""),
	}
	p.lexer = pgparser.NewPostgreSQLLexer(p.input)
	p.tokens = antlr.NewCommonTokenStream(p.lexer, 0)
	p.parser = pgparser.NewPostgreSQLParser(p.tokens)
	return p
}

// errorListener collects parsing errors.
type errorListener struct {
	*antlr.DefaultErrorListener
	errors []string
}

func newErrorListener() *errorListener {
	return &errorListener{
		DefaultErrorListener: antlr.NewDefaultErrorListener(),
		errors:               nil,
	}
}

func (l *errorListener) SyntaxError(recognizer antlr.Recognizer, offendingSymbol interface{}, line, column int, msg string, e antlr.RecognitionException) {
	l.errors = append(l.errors, fmt.Sprintf("line %d:%d %s", line, column, msg))
}

// Parse parses the given SQL string and returns a slice of Statement.
// It supports multiple statements separated by semicolons.
func (p *Parser) Parse(sql string) ([]Statement, error) {
	p.input = antlr.NewInputStream(sql)
	p.lexer.Reset()
	p.lexer.SetInputStream(p.input)
	p.tokens.SetTokenSource(p.lexer)
	p.parser.SetTokenStream(p.tokens)

	// Set up error listeners
	lexerErrors := newErrorListener()
	p.lexer.RemoveErrorListeners()
	p.lexer.AddErrorListener(lexerErrors)

	parserErrors := newErrorListener()
	p.parser.RemoveErrorListeners()
	p.parser.AddErrorListener(parserErrors)

	p.parser.BuildParseTrees = true

	tree := p.parser.Root()

	// Check for errors
	allErrors := append(lexerErrors.errors, parserErrors.errors...)
	if len(allErrors) > 0 {
		return nil, fmt.Errorf("parse error: %s", strings.Join(allErrors, "; "))
	}

	// Walk the parse tree and convert to our AST
	return p.convertRoot(tree), nil
}

// convertRoot converts the root context to a slice of statements.
func (p *Parser) convertRoot(root pgparser.IRootContext) []Statement {
	var stmts []Statement

	stmtblock := root.Stmtblock()
	if stmtblock == nil {
		return stmts
	}

	stmtmulti := stmtblock.Stmtmulti()
	if stmtmulti == nil {
		return stmts
	}

	for _, stmt := range stmtmulti.AllStmt() {
		if converted := p.convertStatement(stmt); converted != nil {
			stmts = append(stmts, converted)
		}
	}

	return stmts
}

// convertStatement dispatches to the appropriate converter based on statement type.
func (p *Parser) convertStatement(stmt pgparser.IStmtContext) Statement {
	if stmt == nil {
		return nil
	}

	// CREATE TABLE
	if createStmt := stmt.Createstmt(); createStmt != nil {
		return p.convertCreateTable(createStmt)
	}

	// DROP (TABLE, INDEX, etc.)
	if dropStmt := stmt.Dropstmt(); dropStmt != nil {
		return p.convertDropStmt(dropStmt)
	}

	// ALTER TABLE
	if alterStmt := stmt.Altertablestmt(); alterStmt != nil {
		return p.convertAlterTable(alterStmt)
	}

	// CREATE INDEX
	if indexStmt := stmt.Indexstmt(); indexStmt != nil {
		return p.convertCreateIndex(indexStmt)
	}

	// CREATE VIEW
	if viewStmt := stmt.Viewstmt(); viewStmt != nil {
		return p.convertCreateView(viewStmt)
	}

	// CREATE SCHEMA
	if schemaStmt := stmt.Createschemastmt(); schemaStmt != nil {
		return p.convertCreateSchema(schemaStmt)
	}

	return nil
}

// convertCreateTable converts a Createstmt context to CreateTableStmt.
func (p *Parser) convertCreateTable(ctx pgparser.ICreatestmtContext) *CreateTableStmt {
	stmt := &CreateTableStmt{}

	// Check for IF NOT EXISTS
	if ctx.IF_P() != nil && ctx.NOT() != nil && ctx.EXISTS() != nil {
		stmt.IfNotExists = true
	}

	// Check for TEMP/TEMPORARY or UNLOGGED
	if opttemp := ctx.Opttemp(); opttemp != nil {
		text := strings.ToUpper(opttemp.GetText())
		if strings.Contains(text, "UNLOGGED") {
			stmt.Unlogged = true
		}
		if strings.Contains(text, "TEMP") || strings.Contains(text, "TEMPORARY") {
			stmt.Temporary = true
		}
	}

	// Get table name (first qualified_name)
	qualNames := ctx.AllQualified_name()
	if len(qualNames) > 0 {
		stmt.SchemaName, stmt.TableName = p.extractQualifiedName(qualNames[0])
	}

	// Get columns and table constraints
	if optTableElemList := ctx.Opttableelementlist(); optTableElemList != nil {
		if tableElemList := optTableElemList.Tableelementlist(); tableElemList != nil {
			for _, elem := range tableElemList.AllTableelement() {
				if colDef := elem.ColumnDef(); colDef != nil {
					stmt.Columns = append(stmt.Columns, p.convertColumnDef(colDef))
				}
				if tableConstraint := elem.Tableconstraint(); tableConstraint != nil {
					stmt.Constraints = append(stmt.Constraints, p.convertTableConstraint(tableConstraint))
				}
			}
		}
	}

	// Get INHERITS clause
	if optInherit := ctx.Optinherit(); optInherit != nil {
		if qnList := optInherit.Qualified_name_list(); qnList != nil {
			for _, qn := range qnList.AllQualified_name() {
				_, tableName := p.extractQualifiedName(qn)
				stmt.Inherits = append(stmt.Inherits, tableName)
			}
		}
	}

	return stmt
}

// convertColumnDef converts a ColumnDef context to ColumnDef.
func (p *Parser) convertColumnDef(ctx pgparser.IColumnDefContext) *ColumnDef {
	col := &ColumnDef{}

	// Get column name
	if colid := ctx.Colid(); colid != nil {
		col.Name = p.extractIdentifier(colid.GetText())
	}

	// Get type name
	if typename := ctx.Typename(); typename != nil {
		col.TypeName = p.convertTypeName(typename)
	}

	// Get column constraints
	if colquallist := ctx.Colquallist(); colquallist != nil {
		for _, colconstraint := range colquallist.AllColconstraint() {
			if colconstraintelem := colconstraint.Colconstraintelem(); colconstraintelem != nil {
				constraint := p.convertColumnConstraint(colconstraintelem)
				if constraint != nil {
					// Handle NOT NULL specially
					if constraint.Type == ConstraintNotNull {
						col.NotNull = true
					}
					col.Constraints = append(col.Constraints, constraint)
				}
			}
		}
	}

	// Check for DEFAULT
	if colquallist := ctx.Colquallist(); colquallist != nil {
		for _, colconstraint := range colquallist.AllColconstraint() {
			if colconstraintelem := colconstraint.Colconstraintelem(); colconstraintelem != nil {
				if colconstraintelem.DEFAULT() != nil {
					if bexpr := colconstraintelem.B_expr(); bexpr != nil {
						col.Default = &RawExpr{Text: bexpr.GetText()}
					}
				}
			}
		}
	}

	return col
}

// convertColumnConstraint converts a Colconstraintelem context to ColumnConstraint.
func (p *Parser) convertColumnConstraint(ctx pgparser.IColconstraintelemContext) *ColumnConstraint {
	constraint := &ColumnConstraint{}

	// PRIMARY KEY
	if ctx.PRIMARY() != nil && ctx.KEY() != nil {
		constraint.Type = ConstraintPrimaryKey
		return constraint
	}

	// NOT NULL
	if ctx.NOT() != nil && ctx.NULL_P() != nil {
		constraint.Type = ConstraintNotNull
		return constraint
	}

	// NULL (explicit NULL is allowed, just means nullable)
	if ctx.NULL_P() != nil && ctx.NOT() == nil {
		return nil
	}

	// UNIQUE
	if ctx.UNIQUE() != nil {
		constraint.Type = ConstraintUnique
		return constraint
	}

	// CHECK
	if ctx.CHECK() != nil {
		constraint.Type = ConstraintCheck
		if aexpr := ctx.A_expr(); aexpr != nil {
			constraint.Expr = &RawExpr{Text: aexpr.GetText()}
		}
		return constraint
	}

	// REFERENCES (foreign key)
	if ctx.REFERENCES() != nil {
		constraint.Type = ConstraintForeignKey
		if qualName := ctx.Qualified_name(); qualName != nil {
			_, constraint.RefTable = p.extractQualifiedName(qualName)
		}
		if optColList := ctx.Opt_column_list(); optColList != nil {
			if colList := optColList.Columnlist(); colList != nil {
				cols := colList.AllColumnElem()
				if len(cols) > 0 {
					constraint.RefColumn = p.extractIdentifier(cols[0].Colid().GetText())
				}
			}
		}
		// Parse ON DELETE / ON UPDATE actions
		constraint.OnDelete = p.extractFKAction(ctx, "DELETE")
		constraint.OnUpdate = p.extractFKAction(ctx, "UPDATE")
		return constraint
	}

	// DEFAULT is handled separately
	if ctx.DEFAULT() != nil {
		return nil
	}

	return nil
}

// extractFKAction extracts the FK action for DELETE or UPDATE from a constraint context.
func (p *Parser) extractFKAction(ctx pgparser.IColconstraintelemContext, action string) FKAction {
	// The FK action parsing requires looking at key_actions
	if keyActions := ctx.Key_actions(); keyActions != nil {
		text := strings.ToUpper(keyActions.GetText())
		prefix := "ON" + action
		if strings.Contains(text, prefix) {
			if strings.Contains(text, prefix+"CASCADE") {
				return FKActionCascade
			}
			if strings.Contains(text, prefix+"SETNULL") {
				return FKActionSetNull
			}
			if strings.Contains(text, prefix+"SETDEFAULT") {
				return FKActionSetDefault
			}
			if strings.Contains(text, prefix+"RESTRICT") {
				return FKActionRestrict
			}
		}
	}
	return FKActionNoAction
}

// convertTypeName converts a Typename context to TypeName.
func (p *Parser) convertTypeName(ctx pgparser.ITypenameContext) *TypeName {
	tn := &TypeName{}

	// Check for array type
	if ctx.ARRAY() != nil {
		tn.IsArray = true
		tn.ArrayDim = 1
	}

	// Check for array bounds (the [] syntax)
	if optArrayBounds := ctx.Opt_array_bounds(); optArrayBounds != nil {
		// If we have any brackets, it's an array
		if len(optArrayBounds.AllOPEN_BRACKET()) > 0 {
			tn.IsArray = true
			tn.ArrayDim = len(optArrayBounds.AllOPEN_BRACKET())
		}
	}

	// Get the base type name
	if simpletypename := ctx.Simpletypename(); simpletypename != nil {
		tn.Name = p.extractSimpleTypeName(simpletypename)
	}

	// Handle SETOF if present
	if ctx.SETOF() != nil {
		// SETOF types are handled specially, but for now just get the name
	}

	return tn
}

// extractSimpleTypeName extracts the type name from a Simpletypename context.
func (p *Parser) extractSimpleTypeName(ctx pgparser.ISimpletypenameContext) string {
	// Handle generic type
	if genericType := ctx.Generictype(); genericType != nil {
		if typeFuncName := genericType.Type_function_name(); typeFuncName != nil {
			return p.extractIdentifier(typeFuncName.GetText())
		}
	}

	// Handle numeric types
	if numeric := ctx.Numeric(); numeric != nil {
		return p.extractIdentifier(numeric.GetText())
	}

	// Handle bit types
	if bit := ctx.Bit(); bit != nil {
		return "bit"
	}

	// Handle character types
	if character := ctx.Character(); character != nil {
		text := character.GetText()
		return p.extractIdentifier(text)
	}

	// Handle datetime types (timestamp, time, etc.)
	if constDatetime := ctx.Constdatetime(); constDatetime != nil {
		return p.extractIdentifier(constDatetime.GetText())
	}

	// Handle interval type
	if constInterval := ctx.Constinterval(); constInterval != nil {
		return p.extractIdentifier(constInterval.GetText())
	}

	return ctx.GetText()
}

// convertTableConstraint converts a Tableconstraint context to TableConstraint.
func (p *Parser) convertTableConstraint(ctx pgparser.ITableconstraintContext) *TableConstraint {
	tc := &TableConstraint{}

	// Get constraint name if present
	if constraintName := ctx.Name(); constraintName != nil {
		tc.Name = p.extractIdentifier(constraintName.GetText())
	}

	// Get the constraint element
	constraintelem := ctx.Constraintelem()
	if constraintelem == nil {
		return tc
	}

	// PRIMARY KEY
	if constraintelem.PRIMARY() != nil && constraintelem.KEY() != nil {
		tc.Type = ConstraintPrimaryKey
		tc.Columns = p.extractColumnList(constraintelem.Columnlist())
		return tc
	}

	// UNIQUE
	if constraintelem.UNIQUE() != nil {
		tc.Type = ConstraintUnique
		tc.Columns = p.extractColumnList(constraintelem.Columnlist())
		return tc
	}

	// CHECK
	if constraintelem.CHECK() != nil {
		tc.Type = ConstraintCheck
		if aexpr := constraintelem.A_expr(); aexpr != nil {
			tc.Expr = &RawExpr{Text: aexpr.GetText()}
		}
		return tc
	}

	// FOREIGN KEY
	if constraintelem.FOREIGN() != nil && constraintelem.KEY() != nil {
		tc.Type = ConstraintForeignKey
		tc.Columns = p.extractColumnList(constraintelem.Columnlist())
		if qualName := constraintelem.Qualified_name(); qualName != nil {
			_, tc.RefTable = p.extractQualifiedName(qualName)
		}
		if optColList := constraintelem.Opt_column_list(); optColList != nil {
			tc.RefColumns = p.extractColumnListFromOpt(optColList)
		}
		// Parse FK actions
		tc.OnDelete = p.extractTableFKAction(constraintelem, "DELETE")
		tc.OnUpdate = p.extractTableFKAction(constraintelem, "UPDATE")
		return tc
	}

	// EXCLUSION
	if constraintelem.EXCLUDE() != nil {
		tc.Type = ConstraintExclusion
		return tc
	}

	return tc
}

// extractTableFKAction extracts FK action from a Constraintelem context.
func (p *Parser) extractTableFKAction(ctx pgparser.IConstraintelemContext, action string) FKAction {
	if keyActions := ctx.Key_actions(); keyActions != nil {
		text := strings.ToUpper(keyActions.GetText())
		prefix := "ON" + action
		if strings.Contains(text, prefix) {
			if strings.Contains(text, prefix+"CASCADE") {
				return FKActionCascade
			}
			if strings.Contains(text, prefix+"SETNULL") {
				return FKActionSetNull
			}
			if strings.Contains(text, prefix+"SETDEFAULT") {
				return FKActionSetDefault
			}
			if strings.Contains(text, prefix+"RESTRICT") {
				return FKActionRestrict
			}
		}
	}
	return FKActionNoAction
}

// convertDropStmt converts a Dropstmt context to a DropTableStmt (if it's a DROP TABLE).
func (p *Parser) convertDropStmt(ctx pgparser.IDropstmtContext) Statement {
	// Check if this is a DROP TABLE statement
	if objType := ctx.Object_type_any_name(); objType != nil {
		if objType.TABLE() != nil {
			return p.convertDropTable(ctx)
		}
	}
	return nil
}

// convertDropTable converts a Dropstmt context to DropTableStmt.
func (p *Parser) convertDropTable(ctx pgparser.IDropstmtContext) *DropTableStmt {
	stmt := &DropTableStmt{}

	// Check for IF EXISTS
	if ctx.IF_P() != nil && ctx.EXISTS() != nil {
		stmt.IfExists = true
	}

	// Check for CASCADE/RESTRICT
	if dropBehavior := ctx.Opt_drop_behavior(); dropBehavior != nil {
		text := strings.ToUpper(dropBehavior.GetText())
		if strings.Contains(text, "CASCADE") {
			stmt.Cascade = true
		}
	}

	// Get table names
	if anyNameList := ctx.Any_name_list(); anyNameList != nil {
		for _, anyName := range anyNameList.AllAny_name() {
			schemaName, tableName := p.extractAnyName(anyName)
			stmt.Tables = append(stmt.Tables, &TableRef{
				SchemaName: schemaName,
				TableName:  tableName,
			})
		}
	}

	return stmt
}

// convertAlterTable converts an Altertablestmt context to AlterTableStmt.
func (p *Parser) convertAlterTable(ctx pgparser.IAltertablestmtContext) *AlterTableStmt {
	stmt := &AlterTableStmt{}

	// Get table name
	if qualName := ctx.Qualified_name(); qualName != nil {
		stmt.SchemaName, stmt.TableName = p.extractQualifiedName(qualName)
	} else if relationExpr := ctx.Relation_expr(); relationExpr != nil {
		stmt.SchemaName, stmt.TableName = p.extractRelationExpr(relationExpr)
	}

	// Get alter commands
	if alterCmds := ctx.Alter_table_cmds(); alterCmds != nil {
		for _, cmd := range alterCmds.AllAlter_table_cmd() {
			if converted := p.convertAlterTableCmd(cmd); converted != nil {
				stmt.Commands = append(stmt.Commands, converted)
			}
		}
	}

	return stmt
}

// convertAlterTableCmd converts an Alter_table_cmd context to AlterTableCmd.
func (p *Parser) convertAlterTableCmd(ctx pgparser.IAlter_table_cmdContext) *AlterTableCmd {
	cmd := &AlterTableCmd{}

	// Get the column name (first Colid if present)
	colids := ctx.AllColid()
	var colName string
	if len(colids) > 0 {
		colName = p.extractIdentifier(colids[0].GetText())
	}

	// Helper to check if COLUMN keyword is present (either directly or via opt_column)
	hasColumn := func() bool {
		if ctx.COLUMN() != nil {
			return true
		}
		if optCol := ctx.Opt_column(); optCol != nil && optCol.COLUMN() != nil {
			return true
		}
		return false
	}

	// ADD COLUMN
	if ctx.ADD_P() != nil && hasColumn() {
		cmd.Type = ATAddColumn
		if colDef := ctx.ColumnDef(); colDef != nil {
			cmd.NewColumn = p.convertColumnDef(colDef)
		}
		if ctx.IF_P() != nil && ctx.NOT() != nil && ctx.EXISTS() != nil {
			cmd.IfExists = false // This is "IF NOT EXISTS" for ADD
		}
		return cmd
	}

	// ALTER COLUMN ... TYPE
	if ctx.ALTER() != nil && ctx.TYPE_P() != nil {
		cmd.Type = ATAlterColumnType
		cmd.ColumnName = colName
		return cmd
	}

	// Check for ALTER COLUMN ... SET/DROP DEFAULT or SET/DROP NOT NULL
	// Must check ALTER commands BEFORE DROP COLUMN to avoid false matches
	if ctx.ALTER() != nil && colName != "" {
		// Check for SET/DROP DEFAULT via Alter_column_default
		if alterColDefault := ctx.Alter_column_default(); alterColDefault != nil {
			if alterColDefault.SET() != nil {
				cmd.Type = ATSetDefault
				cmd.ColumnName = colName
				return cmd
			}
			if alterColDefault.DROP() != nil {
				cmd.Type = ATDropDefault
				cmd.ColumnName = colName
				return cmd
			}
		}

		// ALTER COLUMN ... SET NOT NULL
		if ctx.SET() != nil && ctx.NOT() != nil && ctx.NULL_P() != nil {
			cmd.Type = ATSetNotNull
			cmd.ColumnName = colName
			return cmd
		}

		// ALTER COLUMN ... DROP NOT NULL
		if ctx.DROP() != nil && ctx.NOT() != nil && ctx.NULL_P() != nil {
			cmd.Type = ATDropNotNull
			cmd.ColumnName = colName
			return cmd
		}
	}

	// DROP COLUMN - must come after ALTER COLUMN checks above
	// This avoids matching "ALTER COLUMN name DROP NOT NULL" as DROP COLUMN
	if ctx.DROP() != nil && hasColumn() && ctx.ALTER() == nil {
		cmd.Type = ATDropColumn
		cmd.ColumnName = colName
		if ctx.IF_P() != nil && ctx.EXISTS() != nil {
			cmd.IfExists = true
		}
		if dropBehavior := ctx.Opt_drop_behavior(); dropBehavior != nil {
			text := strings.ToUpper(dropBehavior.GetText())
			if strings.Contains(text, "CASCADE") {
				cmd.Cascade = true
			}
		}
		return cmd
	}

	// ADD CONSTRAINT
	if ctx.ADD_P() != nil && ctx.Tableconstraint() != nil {
		cmd.Type = ATAddConstraint
		cmd.Constraint = p.convertTableConstraint(ctx.Tableconstraint())
		return cmd
	}

	// DROP CONSTRAINT
	if ctx.DROP() != nil && ctx.CONSTRAINT() != nil {
		cmd.Type = ATDropConstraint
		if name := ctx.Name(); name != nil {
			cmd.NewName = p.extractIdentifier(name.GetText())
		}
		if ctx.IF_P() != nil && ctx.EXISTS() != nil {
			cmd.IfExists = true
		}
		if dropBehavior := ctx.Opt_drop_behavior(); dropBehavior != nil {
			text := strings.ToUpper(dropBehavior.GetText())
			if strings.Contains(text, "CASCADE") {
				cmd.Cascade = true
			}
		}
		return cmd
	}

	// RENAME COLUMN - this is handled by a different context, not alter_table_cmd
	// RENAME TO - same

	return nil
}

// convertCreateIndex converts an Indexstmt context to CreateIndexStmt.
func (p *Parser) convertCreateIndex(ctx pgparser.IIndexstmtContext) *CreateIndexStmt {
	stmt := &CreateIndexStmt{}

	// Check for UNIQUE
	if optUnique := ctx.Opt_unique(); optUnique != nil {
		if optUnique.UNIQUE() != nil {
			stmt.Unique = true
		}
	}

	// Check for IF NOT EXISTS
	if ctx.IF_P() != nil && ctx.NOT() != nil && ctx.EXISTS() != nil {
		stmt.IfNotExists = true
	}

	// Get index name
	if name := ctx.Name(); name != nil {
		stmt.IndexName = p.extractIdentifier(name.GetText())
	}

	// Get table name
	if relationExpr := ctx.Relation_expr(); relationExpr != nil {
		stmt.SchemaName, stmt.TableName = p.extractRelationExpr(relationExpr)
	}

	// Get access method (USING clause)
	if accessMethod := ctx.Access_method_clause(); accessMethod != nil {
		if name := accessMethod.Name(); name != nil {
			stmt.AccessMethod = p.extractIdentifier(name.GetText())
		}
	}

	// Get index columns/expressions
	if indexParams := ctx.Index_params(); indexParams != nil {
		for _, param := range indexParams.AllIndex_elem() {
			idxCol := p.convertIndexColumn(param)
			if idxCol != nil {
				stmt.Columns = append(stmt.Columns, idxCol)
			}
		}
	}

	// Get INCLUDE columns
	if optInclude := ctx.Opt_include(); optInclude != nil {
		if indexIncludingParams := optInclude.Index_including_params(); indexIncludingParams != nil {
			for _, param := range indexIncludingParams.AllIndex_elem() {
				if colid := param.Colid(); colid != nil {
					stmt.Include = append(stmt.Include, p.extractIdentifier(colid.GetText()))
				}
			}
		}
	}

	// Get WHERE clause
	if whereClause := ctx.Where_clause(); whereClause != nil {
		if aexpr := whereClause.A_expr(); aexpr != nil {
			stmt.Where = &RawExpr{Text: aexpr.GetText()}
		}
	}

	return stmt
}

// convertIndexColumn converts an Index_elem context to IndexColumn.
func (p *Parser) convertIndexColumn(ctx pgparser.IIndex_elemContext) *IndexColumn {
	col := &IndexColumn{}

	// Get column name or expression
	if colid := ctx.Colid(); colid != nil {
		col.Name = p.extractIdentifier(colid.GetText())
	} else if funcExprWindowless := ctx.Func_expr_windowless(); funcExprWindowless != nil {
		col.Expr = &RawExpr{Text: funcExprWindowless.GetText()}
	} else if aexpr := ctx.A_expr(); aexpr != nil {
		col.Expr = &RawExpr{Text: aexpr.GetText()}
	}

	// Get index element options
	if indexElemOpts := ctx.Index_elem_options(); indexElemOpts != nil {
		// Get collation
		if optCollate := indexElemOpts.Opt_collate(); optCollate != nil {
			if anyName := optCollate.Any_name(); anyName != nil {
				col.Collation = anyName.GetText()
			}
		}

		// Get operator class
		if optClass := indexElemOpts.Opt_class(); optClass != nil {
			if anyName := optClass.Any_name(); anyName != nil {
				col.OpClass = anyName.GetText()
			}
		}

		// Get sort order and nulls ordering
		if optAscDesc := indexElemOpts.Opt_asc_desc(); optAscDesc != nil {
			text := strings.ToUpper(optAscDesc.GetText())
			if strings.Contains(text, "DESC") {
				col.Descending = true
			}
		}

		if optNullsOrder := indexElemOpts.Opt_nulls_order(); optNullsOrder != nil {
			text := strings.ToUpper(optNullsOrder.GetText())
			if strings.Contains(text, "FIRST") {
				col.NullsFirst = true
			}
		}
	}

	return col
}

// convertCreateView converts a Viewstmt context to CreateViewStmt.
func (p *Parser) convertCreateView(ctx pgparser.IViewstmtContext) *CreateViewStmt {
	stmt := &CreateViewStmt{}

	// Check for OR REPLACE
	if ctx.OR() != nil && ctx.REPLACE() != nil {
		stmt.Replace = true
	}

	// Get view name
	if qualName := ctx.Qualified_name(); qualName != nil {
		stmt.SchemaName, stmt.ViewName = p.extractQualifiedName(qualName)
	}

	// Get column list if present
	if optColList := ctx.Opt_column_list(); optColList != nil {
		if colList := optColList.Columnlist(); colList != nil {
			for _, colElem := range colList.AllColumnElem() {
				if colid := colElem.Colid(); colid != nil {
					stmt.Columns = append(stmt.Columns, p.extractIdentifier(colid.GetText()))
				}
			}
		}
	}

	// Get the SELECT statement as raw text
	if selectstmt := ctx.Selectstmt(); selectstmt != nil {
		stmt.Query = selectstmt.GetText()
	}

	// Get check option
	if optCheckOption := ctx.Opt_check_option(); optCheckOption != nil {
		text := strings.ToUpper(optCheckOption.GetText())
		if strings.Contains(text, "LOCAL") {
			stmt.CheckOption = "LOCAL"
		} else if strings.Contains(text, "CASCADED") {
			stmt.CheckOption = "CASCADED"
		}
	}

	return stmt
}

// convertCreateSchema converts a Createschemastmt context to CreateSchemaStmt.
func (p *Parser) convertCreateSchema(ctx pgparser.ICreateschemastmtContext) *CreateSchemaStmt {
	stmt := &CreateSchemaStmt{}

	// Check for IF NOT EXISTS
	if ctx.IF_P() != nil && ctx.NOT() != nil && ctx.EXISTS() != nil {
		stmt.IfNotExists = true
	}

	// Get schema name
	if colid := ctx.Colid(); colid != nil {
		stmt.SchemaName = p.extractIdentifier(colid.GetText())
	} else if optSchemaName := ctx.Optschemaname(); optSchemaName != nil {
		if colid := optSchemaName.Colid(); colid != nil {
			stmt.SchemaName = p.extractIdentifier(colid.GetText())
		}
	}

	return stmt
}

// Helper methods

// extractQualifiedName extracts schema and table name from a Qualified_name context.
func (p *Parser) extractQualifiedName(ctx pgparser.IQualified_nameContext) (schema, name string) {
	if ctx == nil {
		return "", ""
	}

	// Get the first identifier (could be schema or table name)
	if colid := ctx.Colid(); colid != nil {
		name = p.extractIdentifier(colid.GetText())
	}

	// Check for additional identifiers (indirection)
	if indirection := ctx.Indirection(); indirection != nil {
		for _, indirElem := range indirection.AllIndirection_el() {
			if attrName := indirElem.Attr_name(); attrName != nil {
				// Previous name was schema, new name is table
				schema = name
				name = p.extractIdentifier(attrName.GetText())
			}
		}
	}

	return schema, name
}

// extractRelationExpr extracts schema and table name from a Relation_expr context.
func (p *Parser) extractRelationExpr(ctx pgparser.IRelation_exprContext) (schema, name string) {
	if ctx == nil {
		return "", ""
	}

	if qualName := ctx.Qualified_name(); qualName != nil {
		return p.extractQualifiedName(qualName)
	}

	return "", ""
}

// extractAnyName extracts schema and table name from an Any_name context.
func (p *Parser) extractAnyName(ctx pgparser.IAny_nameContext) (schema, name string) {
	if ctx == nil {
		return "", ""
	}

	// Get the first identifier
	if colid := ctx.Colid(); colid != nil {
		name = p.extractIdentifier(colid.GetText())
	}

	// Check for schema qualification via attrs
	if attrs := ctx.Attrs(); attrs != nil {
		for _, attrName := range attrs.AllAttr_name() {
			schema = name
			name = p.extractIdentifier(attrName.GetText())
		}
	}

	return schema, name
}

// extractColumnList extracts column names from a Columnlist context.
func (p *Parser) extractColumnList(ctx pgparser.IColumnlistContext) []string {
	if ctx == nil {
		return nil
	}

	var cols []string
	for _, colElem := range ctx.AllColumnElem() {
		if colid := colElem.Colid(); colid != nil {
			cols = append(cols, p.extractIdentifier(colid.GetText()))
		}
	}
	return cols
}

// extractColumnListFromOpt extracts column names from an Opt_column_list context.
func (p *Parser) extractColumnListFromOpt(ctx pgparser.IOpt_column_listContext) []string {
	if ctx == nil {
		return nil
	}
	if colList := ctx.Columnlist(); colList != nil {
		return p.extractColumnList(colList)
	}
	return nil
}

// extractIdentifier removes quotes from an identifier if present.
func (p *Parser) extractIdentifier(s string) string {
	s = strings.TrimSpace(s)
	// Remove double quotes if present
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		return s[1 : len(s)-1]
	}
	return s
}
