// pkg/catalog/pg_depend.go
package catalog

// PgDepend represents pg_depend - dependency tracking
// Reference: src/include/catalog/pg_depend.h
type PgDepend struct {
	Classid     Oid     // OID of system table containing dependent object
	Objid       Oid     // OID of dependent object
	Objsubid    int32   // Sub-object ID (e.g., column number)
	Refclassid  Oid     // OID of system table containing referenced object
	Refobjid    Oid     // OID of referenced object
	Refobjsubid int32   // Sub-object ID of referenced
	Deptype     DepType // Dependency type
}
