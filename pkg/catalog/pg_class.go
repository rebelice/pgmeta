// pkg/catalog/pg_class.go
package catalog

// PgClass represents pg_class - relations/tables catalog
// Reference: src/include/catalog/pg_class.h
type PgClass struct {
	Oid                 Oid       // Row identifier
	Relname             string    // Name of the relation
	Relnamespace        Oid       // OID of namespace (pg_namespace)
	Reltype             Oid       // OID of row type (pg_type)
	Reloftype           Oid       // OID of underlying composite type (0 if none)
	Relowner            Oid       // Owner of the relation
	Relam               Oid       // Access method (for indexes)
	Relfilenode         Oid       // Physical storage file (not used here)
	Reltablespace       Oid       // Tablespace
	Relpages            int32     // Size estimate
	Reltuples           float32   // Row count estimate
	Relallvisible       int32     // All-visible pages
	Reltoastrelid       Oid       // OID of TOAST table
	Relhasindex         bool      // Has indexes
	Relisshared         bool      // Shared across databases
	Relpersistence      byte      // 'p'=permanent, 'u'=unlogged, 't'=temporary
	Relkind             RelKind   // Relation kind
	Relnatts            int16     // Number of user columns
	Relchecks           int16     // Number of CHECK constraints
	Relhasrules         bool      // Has rewrite rules
	Relhastriggers      bool      // Has triggers
	Relhassubclass      bool      // Has child tables
	Relrowsecurity      bool      // Row security enabled
	Relforcerowsecurity bool      // Row security forced
	Relispopulated      bool      // Materialized view populated
	Relreplident        byte      // Replica identity
	Relispartition      bool      // Is a partition
	Relrewrite          Oid       // During rewrite, OID of new relation
	Relfrozenxid        uint32    // Frozen XID (not used)
	Relminmxid          uint32    // Min MultiXact ID (not used)
	Relacl              []AclItem // Access privileges
	Reloptions          []string  // Options (WITH clause)
	Relpartbound        string    // Partition bound (nodeToString format)
}
