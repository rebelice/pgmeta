// pkg/catalog/pg_attribute.go
package catalog

// PgAttribute represents pg_attribute - columns catalog
// Reference: src/include/catalog/pg_attribute.h
type PgAttribute struct {
	Attrelid      Oid       // Table OID
	Attname       string    // Column name
	Atttypid      Oid       // Data type OID
	Attlen        int16     // Type length (-1 for varlena, -2 for cstring)
	Attnum        int16     // Column number (1-based for user columns, negative for system)
	Attcacheoff   int32     // Cached offset (not used)
	Atttypmod     int32     // Type modifier (e.g., varchar(100) -> 104)
	Attndims      int16     // Number of array dimensions
	Attbyval      bool      // Passed by value
	Attalign      byte      // Alignment: 'c', 's', 'i', 'd'
	Attstorage    byte      // Storage: 'p'=plain, 'e'=external, 'm'=main, 'x'=extended
	Attcompression byte     // Compression method
	Attnotnull    bool      // NOT NULL constraint
	Atthasdef     bool      // Has default value
	Atthasmissing bool      // Has missing value
	Attidentity   byte      // Identity column: 'a'=always, 'd'=by default, 0=none
	Attgenerated  byte      // Generated column: 's'=stored, 0=none
	Attisdropped  bool      // Column has been dropped
	Attislocal    bool      // Locally defined (not inherited)
	Attinhcount   int16     // Number of inheritance ancestors
	Attcollation  Oid       // Collation OID
	Attacl        []AclItem // Column privileges
	Attoptions    []string  // Column options
	Attfdwoptions []string  // FDW options
	Attmissingval any       // Missing value for ADD COLUMN
}
