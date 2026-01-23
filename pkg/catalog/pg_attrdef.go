// pkg/catalog/pg_attrdef.go
package catalog

// PgAttrdef represents pg_attrdef - column defaults
// Reference: src/include/catalog/pg_attrdef.h
type PgAttrdef struct {
	Oid     Oid    // Default OID
	Adrelid Oid    // Table OID
	Adnum   int16  // Column number
	Adbin   string // Default expression (nodeToString)
}
