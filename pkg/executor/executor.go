// Package executor provides DDL statement execution against the catalog.
// It bridges the parser and catalog packages, executing parsed DDL statements
// and updating the system catalog tables accordingly.
package executor

import (
	"fmt"
	"strings"

	"github.com/pgmeta/pgddl/pkg/catalog"
	"github.com/pgmeta/pgddl/pkg/parser"
)

// Executor executes DDL statements against a catalog.
type Executor struct {
	catalog *catalog.Catalog
	parser  *parser.Parser
}

// NewExecutor creates a new Executor with the given catalog.
func NewExecutor(cat *catalog.Catalog) *Executor {
	return &Executor{
		catalog: cat,
		parser:  parser.NewParser(),
	}
}

// Execute parses and executes one or more SQL statements.
func (e *Executor) Execute(sql string) error {
	stmts, err := e.parser.Parse(sql)
	if err != nil {
		return fmt.Errorf("parse error: %w", err)
	}

	for _, stmt := range stmts {
		if err := e.executeStatement(stmt); err != nil {
			return err
		}
	}

	return nil
}

// executeStatement dispatches a statement to the appropriate executor method.
func (e *Executor) executeStatement(stmt parser.Statement) error {
	switch s := stmt.(type) {
	case *parser.CreateTableStmt:
		return e.ExecuteCreateTable(s)
	case *parser.DropTableStmt:
		return e.ExecuteDropTable(s)
	case *parser.AlterTableStmt:
		return e.ExecuteAlterTable(s)
	case *parser.CreateIndexStmt:
		return e.ExecuteCreateIndex(s)
	case *parser.CreateViewStmt:
		return e.ExecuteCreateView(s)
	case *parser.CreateSchemaStmt:
		return e.ExecuteCreateSchema(s)
	default:
		return fmt.Errorf("unsupported statement type: %T", stmt)
	}
}

// resolveNamespace resolves a schema name to its OID.
// If schemaName is empty, defaults to "public".
func (e *Executor) resolveNamespace(schemaName string) (catalog.Oid, error) {
	if schemaName == "" {
		schemaName = "public"
	}

	ns, found := e.catalog.GetNamespaceByName(schemaName)
	if !found {
		return catalog.InvalidOid, fmt.Errorf("schema %q does not exist", schemaName)
	}

	return ns.Oid, nil
}

// typeAliases maps SQL type aliases to their canonical PostgreSQL type names.
var typeAliases = map[string]string{
	// Integer types
	"integer":  "int4",
	"int":      "int4",
	"smallint": "int2",
	"bigint":   "int8",
	"serial":   "int4", // Note: SERIAL is actually a pseudo-type

	// Floating point types
	"real":             "float4",
	"double precision": "float8",
	"double":           "float8",
	"float":            "float8",

	// Boolean
	"boolean": "bool",

	// Character types
	"character varying": "varchar",
	"char":              "bpchar",
	"character":         "bpchar",

	// Timestamp types
	"timestamp without time zone": "timestamp",
	"timestamp with time zone":    "timestamptz",

	// Other common aliases
	"decimal": "numeric",
}

// resolveTypeName resolves a TypeName to its OID.
// It handles type aliases and searches pg_catalog for built-in types.
func (e *Executor) resolveTypeName(typeName *parser.TypeName) (catalog.Oid, error) {
	if typeName == nil {
		return catalog.InvalidOid, fmt.Errorf("type name is nil")
	}

	name := strings.ToLower(typeName.Name)

	// Check for type aliases
	if canonical, ok := typeAliases[name]; ok {
		name = canonical
	}

	// Determine which namespace to search
	var nsOid catalog.Oid
	if typeName.Schema != "" {
		ns, found := e.catalog.GetNamespaceByName(typeName.Schema)
		if !found {
			return catalog.InvalidOid, fmt.Errorf("schema %q does not exist", typeName.Schema)
		}
		nsOid = ns.Oid
	} else {
		// Search pg_catalog first for built-in types
		nsOid = catalog.PgCatalogNamespaceOid
	}

	// Look up the type
	typ, found := e.catalog.GetTypeByName(nsOid, name)
	if !found {
		// If not found in pg_catalog and no explicit schema, try public
		if typeName.Schema == "" && nsOid == catalog.PgCatalogNamespaceOid {
			typ, found = e.catalog.GetTypeByName(catalog.PublicNamespaceOid, name)
		}
		if !found {
			return catalog.InvalidOid, fmt.Errorf("type %q does not exist", typeName.Name)
		}
	}

	// If the type is an array type, return the array type OID
	if typeName.IsArray && typ.Typarray != catalog.InvalidOid {
		return typ.Typarray, nil
	}

	return typ.Oid, nil
}
