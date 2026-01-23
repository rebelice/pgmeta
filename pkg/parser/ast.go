// Package parser provides a SQL parser adapter that converts the bytebase
// PostgreSQL parser's parse tree into internal AST types.
package parser

// Statement is the interface implemented by all DDL statement types.
// The marker method stmtNode() ensures only intended types implement this interface.
type Statement interface {
	stmtNode()
}

// Expr is the interface implemented by all expression types.
// The marker method exprNode() ensures only intended types implement this interface.
type Expr interface {
	exprNode()
}

// ConstraintType represents the type of a constraint.
type ConstraintType int

const (
	ConstraintPrimaryKey ConstraintType = iota
	ConstraintUnique
	ConstraintCheck
	ConstraintForeignKey
	ConstraintExclusion
	ConstraintNotNull
)

// FKAction represents a foreign key action for ON DELETE or ON UPDATE.
type FKAction int

const (
	FKActionNoAction FKAction = iota
	FKActionRestrict
	FKActionCascade
	FKActionSetNull
	FKActionSetDefault
)

// AlterTableCmdType represents the type of ALTER TABLE command.
type AlterTableCmdType int

const (
	ATAddColumn AlterTableCmdType = iota
	ATDropColumn
	ATAlterColumnType
	ATSetNotNull
	ATDropNotNull
	ATSetDefault
	ATDropDefault
	ATAddConstraint
	ATDropConstraint
	ATRenameColumn
	ATRenameTable
)

// CreateTableStmt represents a CREATE TABLE statement.
type CreateTableStmt struct {
	SchemaName  string
	TableName   string
	IfNotExists bool
	Columns     []*ColumnDef
	Constraints []*TableConstraint
	Inherits    []string
	Temporary   bool
	Unlogged    bool
}

func (*CreateTableStmt) stmtNode() {}

// ColumnDef represents a column definition in CREATE TABLE.
type ColumnDef struct {
	Name        string
	TypeName    *TypeName
	NotNull     bool
	Default     Expr
	Constraints []*ColumnConstraint
	Collation   string
}

// TypeName represents a data type name.
type TypeName struct {
	Schema   string
	Name     string
	TypeMod  string // Type modifier text (e.g., "100" for varchar(100))
	IsArray  bool
	ArrayDim int
}

// ColumnConstraint represents a constraint on a column definition.
type ColumnConstraint struct {
	Name       string
	Type       ConstraintType
	Deferrable bool
	Deferred   bool
	RefTable   string
	RefColumn  string
	OnDelete   FKAction
	OnUpdate   FKAction
	Expr       Expr
}

// TableConstraint represents a table-level constraint.
type TableConstraint struct {
	Name         string
	Type         ConstraintType
	Columns      []string
	Deferrable   bool
	Deferred     bool
	RefTable     string
	RefColumns   []string
	OnDelete     FKAction
	OnUpdate     FKAction
	Expr         Expr
	ExclusionOps []string
}

// DropTableStmt represents a DROP TABLE statement.
type DropTableStmt struct {
	Tables   []*TableRef
	IfExists bool
	Cascade  bool
}

func (*DropTableStmt) stmtNode() {}

// TableRef represents a reference to a table (schema.table).
type TableRef struct {
	SchemaName string
	TableName  string
}

// AlterTableStmt represents an ALTER TABLE statement.
type AlterTableStmt struct {
	SchemaName string
	TableName  string
	Commands   []*AlterTableCmd
}

func (*AlterTableStmt) stmtNode() {}

// AlterTableCmd represents a single command within an ALTER TABLE statement.
type AlterTableCmd struct {
	Type       AlterTableCmdType
	ColumnName string
	NewColumn  *ColumnDef
	NewName    string
	Constraint *TableConstraint
	IfExists   bool
	Cascade    bool
}

// CreateIndexStmt represents a CREATE INDEX statement.
type CreateIndexStmt struct {
	SchemaName   string
	IndexName    string
	TableName    string
	Unique       bool
	IfNotExists  bool
	Columns      []*IndexColumn
	Include      []string
	Where        Expr
	AccessMethod string
}

func (*CreateIndexStmt) stmtNode() {}

// IndexColumn represents a column in an index definition.
type IndexColumn struct {
	Name       string
	Expr       Expr
	Collation  string
	OpClass    string
	Descending bool
	NullsFirst bool
}

// CreateViewStmt represents a CREATE VIEW statement.
type CreateViewStmt struct {
	SchemaName  string
	ViewName    string
	Replace     bool
	IfNotExists bool
	Columns     []string
	Query       string
	CheckOption string
}

func (*CreateViewStmt) stmtNode() {}

// CreateSchemaStmt represents a CREATE SCHEMA statement.
type CreateSchemaStmt struct {
	SchemaName  string
	IfNotExists bool
}

func (*CreateSchemaStmt) stmtNode() {}

// RawExpr is a placeholder for expressions that stores the raw SQL text.
// This is used when we don't need to fully parse expressions.
type RawExpr struct {
	Text string
}

func (*RawExpr) exprNode() {}
