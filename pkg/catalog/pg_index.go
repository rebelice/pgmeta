// pkg/catalog/pg_index.go
package catalog

// PgIndex represents pg_index - indexes
// Reference: src/include/catalog/pg_index.h
type PgIndex struct {
	Indexrelid          Oid     // Index OID (also in pg_class)
	Indrelid            Oid     // Table OID
	Indnatts            int16   // Total columns in index
	Indnkeyatts         int16   // Key columns (before INCLUDE)
	Indisunique         bool    // Is unique
	Indnullsnotdistinct bool    // NULLs not distinct
	Indisprimary        bool    // Is primary key
	Indisexclusion      bool    // Is exclusion constraint
	Indimmediate        bool    // Immediate uniqueness
	Indisclustered      bool    // Is clustered
	Indisvalid          bool    // Index is valid
	Indcheckxmin        bool    // Check xmin for visibility
	Indisready          bool    // Ready for inserts
	Indislive           bool    // Not dropped
	Indisreplident      bool    // Used for replica identity
	Indkey              []int16 // Column numbers (0 for expression)
	Indcollation        []Oid   // Collations
	Indclass            []Oid   // Operator classes
	Indoption           []int16 // Per-column options
	Indexprs            string  // Expression columns (nodeToString list)
	Indpred             string  // Partial index predicate (nodeToString)
}
