// pkg/catalog/pg_namespace.go
package catalog

// PgNamespace represents pg_namespace - schemas
// Reference: src/include/catalog/pg_namespace.h
type PgNamespace struct {
	Oid      Oid       // Namespace OID
	Nspname  string    // Schema name
	Nspowner Oid       // Owner OID
	Nspacl   []AclItem // Access privileges
}
