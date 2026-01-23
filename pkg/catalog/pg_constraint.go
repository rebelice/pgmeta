// pkg/catalog/pg_constraint.go
package catalog

// PgConstraint represents pg_constraint - constraints
// Reference: src/include/catalog/pg_constraint.h
type PgConstraint struct {
	Oid            Oid            // Constraint OID
	Conname        string         // Constraint name
	Connamespace   Oid            // Namespace OID
	Contype        ConstraintType // Constraint type
	Condeferrable  bool           // Deferrable
	Condeferred    bool           // Initially deferred
	Convalidated   bool           // Has been validated
	Conrelid       Oid            // Table OID (0 for domain constraints)
	Contypid       Oid            // Domain OID (0 for table constraints)
	Conindid       Oid            // Index OID (for PK/UNIQUE/EXCLUSION)
	Conparentid    Oid            // Parent constraint (for partitions)
	Confrelid      Oid            // Referenced table (FK)
	Confupdtype    byte           // FK update action
	Confdeltype    byte           // FK delete action
	Confmatchtype  byte           // FK match type
	Conislocal     bool           // Locally defined
	Coninhcount    int16          // Inheritance count
	Connoinherit   bool           // Non-inheritable
	Conkey         []int16        // Constrained columns (attnums)
	Confkey        []int16        // Referenced columns (FK)
	Conpfeqop      []Oid          // PK = FK operators
	Conppeqop      []Oid          // PK = PK operators
	Conffeqop      []Oid          // FK = FK operators
	Confdelsetcols []int16        // SET NULL/DEFAULT columns
	Conexclop      []Oid          // Exclusion operators
	Conbin         string         // CHECK expression (nodeToString)
}
