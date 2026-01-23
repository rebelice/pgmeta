// pkg/catalog/pg_type.go
package catalog

// PgType represents pg_type - data types catalog
// Reference: src/include/catalog/pg_type.h
type PgType struct {
	Oid            Oid      // Type OID
	Typname        string   // Type name
	Typnamespace   Oid      // Namespace OID
	Typowner       Oid      // Owner OID
	Typlen         int16    // Fixed size, or -1 for varlena, -2 for cstring
	Typbyval       bool     // Passed by value
	Typtype        TypeType // Type classification
	Typcategory    byte     // Category for parser: 'A'=array, 'B'=bool, etc.
	Typispreferred bool     // Preferred in category
	Typisdefined   bool     // Type is defined (not shell)
	Typdelim       byte     // Delimiter for array elements
	Typrelid       Oid      // For composite types: pg_class OID
	Typsubscript   Oid      // Subscript handler function
	Typelem        Oid      // Element type for arrays
	Typarray       Oid      // Array type OID (points to self for arrays)
	Typinput       Oid      // Input function
	Typoutput      Oid      // Output function
	Typreceive     Oid      // Binary input function
	Typsend        Oid      // Binary output function
	Typmodin       Oid      // Typmod input function
	Typmodout      Oid      // Typmod output function
	Typanalyze     Oid      // Analyze function
	Typalign       byte     // Alignment
	Typstorage     byte     // Storage strategy
	Typnotnull     bool     // NOT NULL for domains
	Typbasetype    Oid      // For domains: base type
	Typtypmod      int32    // For domains: typmod
	Typndims       int32    // For domains: array dimensions
	Typcollation   Oid      // Collation
	Typdefaultbin  string   // Default expression (nodeToString)
	Typdefault     string   // Default expression (human-readable)
	Typacl         []AclItem // Access privileges
}
