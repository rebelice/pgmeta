# PostgreSQL DDL Layer Golang Rewrite Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Implement a Golang library that replicates PostgreSQL's DDL parsing, execution, and system catalog management with full PG compatibility.

**Architecture:** Parser (bytebase/parser/pg) -> DDL Executor -> Catalog Layer (in-memory Go structs with SysCache-style indexing) -> Query Interface (information_schema style)

**Tech Stack:** Go 1.21+, github.com/bytebase/parser/pg, testcontainers-go, google/btree

---

## Task 1: Project Initialization

**Files:**
- Create: `go.mod`
- Create: `go.sum`
- Create: `.gitignore`

**Step 1: Initialize Go module**

```bash
cd /private/var/folders/hz/x716z9xj68g7njffd675mljr0000gn/T/vibe-kanban/worktrees/57c5-design-doc-super/pgmeta
go mod init github.com/pgmeta/pgddl
```

**Step 2: Add dependencies**

```bash
go get github.com/bytebase/parser/pg
go get github.com/google/btree
go get github.com/testcontainers/testcontainers-go
go get github.com/testcontainers/testcontainers-go/modules/postgres
go get github.com/lib/pq
```

**Step 3: Create .gitignore**

```gitignore
# Binaries
*.exe
*.exe~
*.dll
*.so
*.dylib
/bin/

# Test binary
*.test

# Output
*.out

# Dependency directories
/vendor/

# IDE
.idea/
.vscode/
*.swp
*.swo

# OS
.DS_Store
Thumbs.db
```

**Step 4: Commit**

```bash
git add go.mod go.sum .gitignore
git commit -m "chore: initialize Go module with dependencies

Co-Authored-By: Claude Opus 4.5 <noreply@anthropic.com>"
```

---

## Task 2: Basic Types and OID System

**Files:**
- Create: `pkg/catalog/types.go`
- Create: `pkg/catalog/oid.go`
- Test: `pkg/catalog/types_test.go`

**Step 1: Write the failing test for OID allocation**

```go
// pkg/catalog/types_test.go
package catalog

import "testing"

func TestOidAllocation(t *testing.T) {
    alloc := NewOidAllocator()

    // First user OID should be FirstNormalObjectId
    oid1 := alloc.Allocate()
    if oid1 != FirstNormalObjectId {
        t.Errorf("expected %d, got %d", FirstNormalObjectId, oid1)
    }

    // Second should be FirstNormalObjectId + 1
    oid2 := alloc.Allocate()
    if oid2 != FirstNormalObjectId+1 {
        t.Errorf("expected %d, got %d", FirstNormalObjectId+1, oid2)
    }
}

func TestRelKindConstants(t *testing.T) {
    if RelKindRelation != 'r' {
        t.Errorf("RelKindRelation should be 'r'")
    }
    if RelKindIndex != 'i' {
        t.Errorf("RelKindIndex should be 'i'")
    }
    if RelKindView != 'v' {
        t.Errorf("RelKindView should be 'v'")
    }
}
```

**Step 2: Run test to verify it fails**

Run: `go test ./pkg/catalog/... -v`
Expected: FAIL with "package not found"

**Step 3: Write types.go**

```go
// pkg/catalog/types.go
package catalog

// Oid represents PostgreSQL's Object Identifier
type Oid uint32

const (
    InvalidOid          Oid = 0
    FirstNormalObjectId Oid = 16384 // User objects start here
)

// RelKind represents pg_class.relkind
type RelKind byte

const (
    RelKindRelation         RelKind = 'r' // ordinary table
    RelKindIndex            RelKind = 'i' // index
    RelKindSequence         RelKind = 'S' // sequence
    RelKindToastTable       RelKind = 't' // TOAST table
    RelKindView             RelKind = 'v' // view
    RelKindMaterializedView RelKind = 'm' // materialized view
    RelKindCompositeType    RelKind = 'c' // composite type
    RelKindForeignTable     RelKind = 'f' // foreign table
    RelKindPartitionedTable RelKind = 'p' // partitioned table
    RelKindPartitionedIndex RelKind = 'I' // partitioned index
)

// TypeType represents pg_type.typtype
type TypeType byte

const (
    TypeTypeBase       TypeType = 'b' // base type
    TypeTypeComposite  TypeType = 'c' // composite type (row type)
    TypeTypeDomain     TypeType = 'd' // domain
    TypeTypeEnum       TypeType = 'e' // enum type
    TypeTypePseudo     TypeType = 'p' // pseudo type
    TypeTypeRange      TypeType = 'r' // range type
    TypeTypeMultiRange TypeType = 'm' // multirange type
)

// DepType represents pg_depend.deptype
type DepType byte

const (
    DepNormal   DepType = 'n' // normal dependency
    DepAuto     DepType = 'a' // auto dependency (dropped with dependent)
    DepInternal DepType = 'i' // internal dependency
    DepExtension DepType = 'e' // extension dependency
    DepPin      DepType = 'p' // pinned (never drop)
)

// ConstraintType represents pg_constraint.contype
type ConstraintType byte

const (
    ConstraintCheck      ConstraintType = 'c'
    ConstraintForeignKey ConstraintType = 'f'
    ConstraintPrimaryKey ConstraintType = 'p'
    ConstraintUnique     ConstraintType = 'u'
    ConstraintTrigger    ConstraintType = 't'
    ConstraintExclusion  ConstraintType = 'x'
)

// AclItem represents an access control list entry
type AclItem struct {
    Grantee    Oid
    Grantor    Oid
    Privileges uint32
}
```

**Step 4: Write oid.go**

```go
// pkg/catalog/oid.go
package catalog

import "sync"

// OidAllocator handles OID allocation
type OidAllocator struct {
    mu      sync.Mutex
    nextOid Oid
}

// NewOidAllocator creates a new OID allocator
func NewOidAllocator() *OidAllocator {
    return &OidAllocator{
        nextOid: FirstNormalObjectId,
    }
}

// Allocate allocates a new OID
func (a *OidAllocator) Allocate() Oid {
    a.mu.Lock()
    defer a.mu.Unlock()
    oid := a.nextOid
    a.nextOid++
    return oid
}

// AllocateN allocates N consecutive OIDs, returning the first
func (a *OidAllocator) AllocateN(n int) Oid {
    a.mu.Lock()
    defer a.mu.Unlock()
    first := a.nextOid
    a.nextOid += Oid(n)
    return first
}
```

**Step 5: Run test to verify it passes**

Run: `go test ./pkg/catalog/... -v`
Expected: PASS

**Step 6: Commit**

```bash
git add pkg/catalog/types.go pkg/catalog/oid.go pkg/catalog/types_test.go
git commit -m "feat(catalog): add basic types and OID allocation

- Add Oid type and constants (InvalidOid, FirstNormalObjectId)
- Add RelKind, TypeType, DepType, ConstraintType enums
- Add thread-safe OidAllocator

Co-Authored-By: Claude Opus 4.5 <noreply@anthropic.com>"
```

---

## Task 3: System Table Structs

**Files:**
- Create: `pkg/catalog/pg_class.go`
- Create: `pkg/catalog/pg_attribute.go`
- Create: `pkg/catalog/pg_type.go`
- Create: `pkg/catalog/pg_namespace.go`
- Create: `pkg/catalog/pg_constraint.go`
- Create: `pkg/catalog/pg_index.go`
- Create: `pkg/catalog/pg_depend.go`
- Create: `pkg/catalog/pg_attrdef.go`

**Step 1: Write pg_namespace.go**

```go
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
```

**Step 2: Write pg_class.go**

```go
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
```

**Step 3: Write pg_attribute.go**

```go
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
```

**Step 4: Write pg_type.go**

```go
// pkg/catalog/pg_type.go
package catalog

// PgType represents pg_type - data types catalog
// Reference: src/include/catalog/pg_type.h
type PgType struct {
    Oid           Oid      // Type OID
    Typname       string   // Type name
    Typnamespace  Oid      // Namespace OID
    Typowner      Oid      // Owner OID
    Typlen        int16    // Fixed size, or -1 for varlena, -2 for cstring
    Typbyval      bool     // Passed by value
    Typtype       TypeType // Type classification
    Typcategory   byte     // Category for parser: 'A'=array, 'B'=bool, etc.
    Typispreferred bool    // Preferred in category
    Typisdefined  bool     // Type is defined (not shell)
    Typdelim      byte     // Delimiter for array elements
    Typrelid      Oid      // For composite types: pg_class OID
    Typsubscript  Oid      // Subscript handler function
    Typelem       Oid      // Element type for arrays
    Typarray      Oid      // Array type OID (points to self for arrays)
    Typinput      Oid      // Input function
    Typoutput     Oid      // Output function
    Typreceive    Oid      // Binary input function
    Typsend       Oid      // Binary output function
    Typmodin      Oid      // Typmod input function
    Typmodout     Oid      // Typmod output function
    Typanalyze    Oid      // Analyze function
    Typalign      byte     // Alignment
    Typstorage    byte     // Storage strategy
    Typnotnull    bool     // NOT NULL for domains
    Typbasetype   Oid      // For domains: base type
    Typtypmod     int32    // For domains: typmod
    Typndims      int32    // For domains: array dimensions
    Typcollation  Oid      // Collation
    Typdefaultbin string   // Default expression (nodeToString)
    Typdefault    string   // Default expression (human-readable)
    Typacl        []AclItem // Access privileges
}
```

**Step 5: Write pg_constraint.go**

```go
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
```

**Step 6: Write pg_index.go**

```go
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
```

**Step 7: Write pg_depend.go**

```go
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
```

**Step 8: Write pg_attrdef.go**

```go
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
```

**Step 9: Commit**

```bash
git add pkg/catalog/pg_*.go
git commit -m "feat(catalog): add system table structs

- PgNamespace (schemas)
- PgClass (relations)
- PgAttribute (columns)
- PgType (data types)
- PgConstraint (constraints)
- PgIndex (indexes)
- PgDepend (dependencies)
- PgAttrdef (column defaults)

All structs match PostgreSQL system table definitions exactly.

Co-Authored-By: Claude Opus 4.5 <noreply@anthropic.com>"
```

---

## Task 4: Catalog Storage with B-Tree Indexing

**Files:**
- Create: `internal/btree/btree.go`
- Create: `pkg/catalog/table.go`
- Create: `pkg/catalog/catalog.go`
- Test: `pkg/catalog/catalog_test.go`

**Step 1: Write the failing test for catalog storage**

```go
// pkg/catalog/catalog_test.go
package catalog

import "testing"

func TestCatalogInsertAndGet(t *testing.T) {
    cat := NewCatalog()

    // Insert a namespace
    ns := &PgNamespace{
        Oid:     16385,
        Nspname: "test_schema",
    }
    cat.InsertNamespace(ns)

    // Get by OID
    found, ok := cat.GetNamespaceByOid(16385)
    if !ok {
        t.Fatal("namespace not found by OID")
    }
    if found.Nspname != "test_schema" {
        t.Errorf("expected test_schema, got %s", found.Nspname)
    }

    // Get by name
    found, ok = cat.GetNamespaceByName("test_schema")
    if !ok {
        t.Fatal("namespace not found by name")
    }
    if found.Oid != 16385 {
        t.Errorf("expected OID 16385, got %d", found.Oid)
    }
}

func TestCatalogBootstrap(t *testing.T) {
    cat := NewCatalog()

    // pg_catalog should exist
    pgCatalog, ok := cat.GetNamespaceByName("pg_catalog")
    if !ok {
        t.Fatal("pg_catalog namespace not found")
    }
    if pgCatalog.Oid != PgCatalogNamespaceOid {
        t.Errorf("pg_catalog has wrong OID")
    }

    // public should exist
    public, ok := cat.GetNamespaceByName("public")
    if !ok {
        t.Fatal("public namespace not found")
    }
    if public.Oid != PublicNamespaceOid {
        t.Errorf("public has wrong OID")
    }

    // int4 type should exist
    int4, ok := cat.GetTypeByName(PgCatalogNamespaceOid, "int4")
    if !ok {
        t.Fatal("int4 type not found")
    }
    if int4.Typlen != 4 {
        t.Errorf("int4 should have length 4")
    }
}
```

**Step 2: Run test to verify it fails**

Run: `go test ./pkg/catalog/... -v`
Expected: FAIL

**Step 3: Write internal/btree/btree.go (thin wrapper around google/btree)**

```go
// internal/btree/btree.go
package btree

import (
    "github.com/google/btree"
)

// Item is a generic comparable item
type Item[K any] struct {
    Key   K
    Value any
}

// Less implements btree.Item
func (i Item[K]) Less(than btree.Item) bool {
    // This will be specialized by the user
    return false
}

// Tree is a generic B-tree wrapper
type Tree[K comparable] struct {
    tree *btree.BTree
    less func(a, b K) bool
}

// New creates a new B-tree
func New[K comparable](degree int, less func(a, b K) bool) *Tree[K] {
    return &Tree[K]{
        tree: btree.New(degree),
        less: less,
    }
}

type orderedItem[K comparable] struct {
    key   K
    value any
    less  func(a, b K) bool
}

func (i orderedItem[K]) Less(than btree.Item) bool {
    other := than.(orderedItem[K])
    return i.less(i.key, other.key)
}

// Insert inserts a key-value pair
func (t *Tree[K]) Insert(key K, value any) {
    t.tree.ReplaceOrInsert(orderedItem[K]{key: key, value: value, less: t.less})
}

// Get retrieves a value by key
func (t *Tree[K]) Get(key K) (any, bool) {
    item := t.tree.Get(orderedItem[K]{key: key, less: t.less})
    if item == nil {
        return nil, false
    }
    return item.(orderedItem[K]).value, true
}

// Delete removes a key
func (t *Tree[K]) Delete(key K) {
    t.tree.Delete(orderedItem[K]{key: key, less: t.less})
}
```

**Step 4: Write pkg/catalog/table.go**

```go
// pkg/catalog/table.go
package catalog

import (
    "sync"
)

// CatalogTable is generic storage for a catalog table
type CatalogTable[T any, K comparable] struct {
    mu       sync.RWMutex
    rows     map[Oid]*T
    byKey    map[K]*T
    getOid   func(*T) Oid
    getKey   func(*T) K
}

// NewCatalogTable creates a new catalog table
func NewCatalogTable[T any, K comparable](getOid func(*T) Oid, getKey func(*T) K) *CatalogTable[T, K] {
    return &CatalogTable[T, K]{
        rows:   make(map[Oid]*T),
        byKey:  make(map[K]*T),
        getOid: getOid,
        getKey: getKey,
    }
}

// Insert adds a row
func (t *CatalogTable[T, K]) Insert(row *T) {
    t.mu.Lock()
    defer t.mu.Unlock()
    oid := t.getOid(row)
    key := t.getKey(row)
    t.rows[oid] = row
    t.byKey[key] = row
}

// GetByOid retrieves by OID
func (t *CatalogTable[T, K]) GetByOid(oid Oid) (*T, bool) {
    t.mu.RLock()
    defer t.mu.RUnlock()
    row, ok := t.rows[oid]
    return row, ok
}

// GetByKey retrieves by key
func (t *CatalogTable[T, K]) GetByKey(key K) (*T, bool) {
    t.mu.RLock()
    defer t.mu.RUnlock()
    row, ok := t.byKey[key]
    return row, ok
}

// Delete removes a row by OID
func (t *CatalogTable[T, K]) Delete(oid Oid) {
    t.mu.Lock()
    defer t.mu.Unlock()
    if row, ok := t.rows[oid]; ok {
        key := t.getKey(row)
        delete(t.byKey, key)
        delete(t.rows, oid)
    }
}

// Scan returns all rows matching a predicate
func (t *CatalogTable[T, K]) Scan(pred func(*T) bool) []*T {
    t.mu.RLock()
    defer t.mu.RUnlock()
    var result []*T
    for _, row := range t.rows {
        if pred(row) {
            result = append(result, row)
        }
    }
    return result
}

// All returns all rows
func (t *CatalogTable[T, K]) All() []*T {
    t.mu.RLock()
    defer t.mu.RUnlock()
    result := make([]*T, 0, len(t.rows))
    for _, row := range t.rows {
        result = append(result, row)
    }
    return result
}
```

**Step 5: Write pkg/catalog/catalog.go**

```go
// pkg/catalog/catalog.go
package catalog

// Well-known OIDs for bootstrap objects
const (
    PgCatalogNamespaceOid      Oid = 11
    PublicNamespaceOid         Oid = 2200
    InformationSchemaNamespaceOid Oid = 13136

    // Built-in type OIDs
    BoolOid        Oid = 16
    ByteaOid       Oid = 17
    CharOid        Oid = 18
    NameOid        Oid = 19
    Int8Oid        Oid = 20
    Int2Oid        Oid = 21
    Int4Oid        Oid = 23
    TextOid        Oid = 25
    OidTypeOid     Oid = 26
    Float4Oid      Oid = 700
    Float8Oid      Oid = 701
    VarcharOid     Oid = 1043
    DateOid        Oid = 1082
    TimestampOid   Oid = 1114
    TimestampTzOid Oid = 1184
    NumericOid     Oid = 1700

    // Catalog table OIDs
    PgClassOid      Oid = 1259
    PgAttributeOid  Oid = 1249
    PgTypeOid       Oid = 1247
    PgNamespaceOid  Oid = 2615
    PgConstraintOid Oid = 2606
    PgIndexOid      Oid = 2610
    PgDependOid     Oid = 2608
    PgAttrdefOid    Oid = 2604
)

// NamespaceKey is the key for namespace lookup by name
type NamespaceKey string

// TypeKey is the key for type lookup by (namespace, name)
type TypeKey struct {
    Namespace Oid
    Name      string
}

// ClassKey is the key for class lookup by (namespace, name)
type ClassKey struct {
    Namespace Oid
    Name      string
}

// Catalog is the main catalog storage
type Catalog struct {
    oidAlloc *OidAllocator

    namespaces  *CatalogTable[PgNamespace, NamespaceKey]
    types       *CatalogTable[PgType, TypeKey]
    classes     *CatalogTable[PgClass, ClassKey]
    attributes  *AttributeTable
    constraints *CatalogTable[PgConstraint, Oid] // keyed by OID only
    indexes     *CatalogTable[PgIndex, Oid]
    depends     *DependTable
    attrdefs    *CatalogTable[PgAttrdef, Oid]
}

// NewCatalog creates a new catalog with bootstrap data
func NewCatalog() *Catalog {
    c := &Catalog{
        oidAlloc: NewOidAllocator(),
    }
    c.initializeTables()
    c.loadBootstrapData()
    return c
}

func (c *Catalog) initializeTables() {
    c.namespaces = NewCatalogTable(
        func(n *PgNamespace) Oid { return n.Oid },
        func(n *PgNamespace) NamespaceKey { return NamespaceKey(n.Nspname) },
    )

    c.types = NewCatalogTable(
        func(t *PgType) Oid { return t.Oid },
        func(t *PgType) TypeKey { return TypeKey{Namespace: t.Typnamespace, Name: t.Typname} },
    )

    c.classes = NewCatalogTable(
        func(c *PgClass) Oid { return c.Oid },
        func(c *PgClass) ClassKey { return ClassKey{Namespace: c.Relnamespace, Name: c.Relname} },
    )

    c.attributes = NewAttributeTable()

    c.constraints = NewCatalogTable(
        func(c *PgConstraint) Oid { return c.Oid },
        func(c *PgConstraint) Oid { return c.Oid },
    )

    c.indexes = NewCatalogTable(
        func(i *PgIndex) Oid { return i.Indexrelid },
        func(i *PgIndex) Oid { return i.Indexrelid },
    )

    c.depends = NewDependTable()

    c.attrdefs = NewCatalogTable(
        func(a *PgAttrdef) Oid { return a.Oid },
        func(a *PgAttrdef) Oid { return a.Oid },
    )
}

// AllocateOid allocates a new OID
func (c *Catalog) AllocateOid() Oid {
    return c.oidAlloc.Allocate()
}

// Namespace methods
func (c *Catalog) InsertNamespace(ns *PgNamespace) {
    c.namespaces.Insert(ns)
}

func (c *Catalog) GetNamespaceByOid(oid Oid) (*PgNamespace, bool) {
    return c.namespaces.GetByOid(oid)
}

func (c *Catalog) GetNamespaceByName(name string) (*PgNamespace, bool) {
    return c.namespaces.GetByKey(NamespaceKey(name))
}

// Type methods
func (c *Catalog) InsertType(t *PgType) {
    c.types.Insert(t)
}

func (c *Catalog) GetTypeByOid(oid Oid) (*PgType, bool) {
    return c.types.GetByOid(oid)
}

func (c *Catalog) GetTypeByName(namespace Oid, name string) (*PgType, bool) {
    return c.types.GetByKey(TypeKey{Namespace: namespace, Name: name})
}

// Class methods
func (c *Catalog) InsertClass(cls *PgClass) {
    c.classes.Insert(cls)
}

func (c *Catalog) GetClassByOid(oid Oid) (*PgClass, bool) {
    return c.classes.GetByOid(oid)
}

func (c *Catalog) GetClassByName(namespace Oid, name string) (*PgClass, bool) {
    return c.classes.GetByKey(ClassKey{Namespace: namespace, Name: name})
}

func (c *Catalog) UpdateClass(cls *PgClass) {
    c.classes.Insert(cls) // Insert overwrites
}

func (c *Catalog) DeleteClass(oid Oid) {
    c.classes.Delete(oid)
}

// Attribute methods
func (c *Catalog) InsertAttribute(attr *PgAttribute) {
    c.attributes.Insert(attr)
}

func (c *Catalog) GetAttribute(relid Oid, attnum int16) (*PgAttribute, bool) {
    return c.attributes.Get(relid, attnum)
}

func (c *Catalog) GetAttributeByName(relid Oid, name string) (*PgAttribute, bool) {
    return c.attributes.GetByName(relid, name)
}

func (c *Catalog) GetAttributes(relid Oid) []*PgAttribute {
    return c.attributes.GetByRelid(relid)
}

func (c *Catalog) DeleteAttributesByRelid(relid Oid) {
    c.attributes.DeleteByRelid(relid)
}

// Constraint methods
func (c *Catalog) InsertConstraint(con *PgConstraint) {
    c.constraints.Insert(con)
}

func (c *Catalog) GetConstraintByOid(oid Oid) (*PgConstraint, bool) {
    return c.constraints.GetByOid(oid)
}

func (c *Catalog) GetConstraintsByRelid(relid Oid) []*PgConstraint {
    return c.constraints.Scan(func(con *PgConstraint) bool {
        return con.Conrelid == relid
    })
}

func (c *Catalog) DeleteConstraintsByRelid(relid Oid) {
    cons := c.GetConstraintsByRelid(relid)
    for _, con := range cons {
        c.constraints.Delete(con.Oid)
    }
}

// Index methods
func (c *Catalog) InsertIndex(idx *PgIndex) {
    c.indexes.Insert(idx)
}

func (c *Catalog) GetIndexByOid(oid Oid) (*PgIndex, bool) {
    return c.indexes.GetByOid(oid)
}

func (c *Catalog) GetIndexesByRelid(relid Oid) []*PgIndex {
    return c.indexes.Scan(func(idx *PgIndex) bool {
        return idx.Indrelid == relid
    })
}

// Depend methods
func (c *Catalog) InsertDepend(dep *PgDepend) {
    c.depends.Insert(dep)
}

func (c *Catalog) GetDependents(refclassid, refobjid Oid) []*PgDepend {
    return c.depends.GetDependents(refclassid, refobjid)
}

func (c *Catalog) GetDependencies(classid, objid Oid) []*PgDepend {
    return c.depends.GetDependencies(classid, objid)
}

// Attrdef methods
func (c *Catalog) InsertAttrdef(def *PgAttrdef) {
    c.attrdefs.Insert(def)
}

func (c *Catalog) GetAttrdefByColumn(relid Oid, attnum int16) (*PgAttrdef, bool) {
    defs := c.attrdefs.Scan(func(d *PgAttrdef) bool {
        return d.Adrelid == relid && d.Adnum == attnum
    })
    if len(defs) > 0 {
        return defs[0], true
    }
    return nil, false
}
```

**Step 6: Write attribute and depend table helpers**

```go
// pkg/catalog/attribute_table.go
package catalog

import "sync"

// AttributeKey is the key for attribute lookup
type AttributeKey struct {
    Relid  Oid
    Attnum int16
}

// AttributeTable is specialized storage for pg_attribute
type AttributeTable struct {
    mu       sync.RWMutex
    byKey    map[AttributeKey]*PgAttribute
    byName   map[string]*PgAttribute // "relid:name"
    byRelid  map[Oid][]*PgAttribute
}

func NewAttributeTable() *AttributeTable {
    return &AttributeTable{
        byKey:   make(map[AttributeKey]*PgAttribute),
        byName:  make(map[string]*PgAttribute),
        byRelid: make(map[Oid][]*PgAttribute),
    }
}

func (t *AttributeTable) Insert(attr *PgAttribute) {
    t.mu.Lock()
    defer t.mu.Unlock()

    key := AttributeKey{Relid: attr.Attrelid, Attnum: attr.Attnum}
    t.byKey[key] = attr

    nameKey := t.nameKey(attr.Attrelid, attr.Attname)
    t.byName[nameKey] = attr

    // Update byRelid
    t.byRelid[attr.Attrelid] = append(t.byRelid[attr.Attrelid], attr)
}

func (t *AttributeTable) nameKey(relid Oid, name string) string {
    return string(rune(relid)) + ":" + name
}

func (t *AttributeTable) Get(relid Oid, attnum int16) (*PgAttribute, bool) {
    t.mu.RLock()
    defer t.mu.RUnlock()
    attr, ok := t.byKey[AttributeKey{Relid: relid, Attnum: attnum}]
    return attr, ok
}

func (t *AttributeTable) GetByName(relid Oid, name string) (*PgAttribute, bool) {
    t.mu.RLock()
    defer t.mu.RUnlock()
    attr, ok := t.byName[t.nameKey(relid, name)]
    return attr, ok
}

func (t *AttributeTable) GetByRelid(relid Oid) []*PgAttribute {
    t.mu.RLock()
    defer t.mu.RUnlock()

    var result []*PgAttribute
    for _, attr := range t.byRelid[relid] {
        if !attr.Attisdropped && attr.Attnum > 0 {
            result = append(result, attr)
        }
    }
    return result
}

func (t *AttributeTable) DeleteByRelid(relid Oid) {
    t.mu.Lock()
    defer t.mu.Unlock()

    attrs := t.byRelid[relid]
    for _, attr := range attrs {
        key := AttributeKey{Relid: attr.Attrelid, Attnum: attr.Attnum}
        delete(t.byKey, key)
        delete(t.byName, t.nameKey(attr.Attrelid, attr.Attname))
    }
    delete(t.byRelid, relid)
}
```

```go
// pkg/catalog/depend_table.go
package catalog

import "sync"

// DependTable is specialized storage for pg_depend
type DependTable struct {
    mu         sync.RWMutex
    deps       []*PgDepend
    byDepender map[Oid][]*PgDepend // classid:objid -> deps
    byRef      map[Oid][]*PgDepend // refclassid:refobjid -> deps
}

func NewDependTable() *DependTable {
    return &DependTable{
        byDepender: make(map[Oid][]*PgDepend),
        byRef:      make(map[Oid][]*PgDepend),
    }
}

func (t *DependTable) Insert(dep *PgDepend) {
    t.mu.Lock()
    defer t.mu.Unlock()

    t.deps = append(t.deps, dep)

    depKey := dep.Classid*1000000 + dep.Objid
    t.byDepender[depKey] = append(t.byDepender[depKey], dep)

    refKey := dep.Refclassid*1000000 + dep.Refobjid
    t.byRef[refKey] = append(t.byRef[refKey], dep)
}

func (t *DependTable) GetDependencies(classid, objid Oid) []*PgDepend {
    t.mu.RLock()
    defer t.mu.RUnlock()
    key := classid*1000000 + objid
    return t.byDepender[key]
}

func (t *DependTable) GetDependents(refclassid, refobjid Oid) []*PgDepend {
    t.mu.RLock()
    defer t.mu.RUnlock()
    key := refclassid*1000000 + refobjid
    return t.byRef[key]
}
```

**Step 7: Write bootstrap data**

```go
// pkg/catalog/bootstrap.go
package catalog

func (c *Catalog) loadBootstrapData() {
    c.loadNamespaces()
    c.loadBuiltinTypes()
}

func (c *Catalog) loadNamespaces() {
    // pg_catalog
    c.InsertNamespace(&PgNamespace{
        Oid:     PgCatalogNamespaceOid,
        Nspname: "pg_catalog",
    })

    // public
    c.InsertNamespace(&PgNamespace{
        Oid:     PublicNamespaceOid,
        Nspname: "public",
    })

    // information_schema
    c.InsertNamespace(&PgNamespace{
        Oid:     InformationSchemaNamespaceOid,
        Nspname: "information_schema",
    })
}

func (c *Catalog) loadBuiltinTypes() {
    pgCat := PgCatalogNamespaceOid

    // bool
    c.InsertType(&PgType{
        Oid:          BoolOid,
        Typname:      "bool",
        Typnamespace: pgCat,
        Typlen:       1,
        Typbyval:     true,
        Typtype:      TypeTypeBase,
        Typcategory:  'B',
        Typisdefined: true,
        Typalign:     'c',
        Typstorage:   'p',
    })

    // int2
    c.InsertType(&PgType{
        Oid:          Int2Oid,
        Typname:      "int2",
        Typnamespace: pgCat,
        Typlen:       2,
        Typbyval:     true,
        Typtype:      TypeTypeBase,
        Typcategory:  'N',
        Typisdefined: true,
        Typalign:     's',
        Typstorage:   'p',
    })

    // int4
    c.InsertType(&PgType{
        Oid:          Int4Oid,
        Typname:      "int4",
        Typnamespace: pgCat,
        Typlen:       4,
        Typbyval:     true,
        Typtype:      TypeTypeBase,
        Typcategory:  'N',
        Typisdefined: true,
        Typalign:     'i',
        Typstorage:   'p',
    })

    // int8
    c.InsertType(&PgType{
        Oid:          Int8Oid,
        Typname:      "int8",
        Typnamespace: pgCat,
        Typlen:       8,
        Typbyval:     true,
        Typtype:      TypeTypeBase,
        Typcategory:  'N',
        Typisdefined: true,
        Typalign:     'd',
        Typstorage:   'p',
    })

    // float4
    c.InsertType(&PgType{
        Oid:          Float4Oid,
        Typname:      "float4",
        Typnamespace: pgCat,
        Typlen:       4,
        Typbyval:     true,
        Typtype:      TypeTypeBase,
        Typcategory:  'N',
        Typisdefined: true,
        Typalign:     'i',
        Typstorage:   'p',
    })

    // float8
    c.InsertType(&PgType{
        Oid:          Float8Oid,
        Typname:      "float8",
        Typnamespace: pgCat,
        Typlen:       8,
        Typbyval:     true,
        Typtype:      TypeTypeBase,
        Typcategory:  'N',
        Typisdefined: true,
        Typalign:     'd',
        Typstorage:   'p',
    })

    // text
    c.InsertType(&PgType{
        Oid:          TextOid,
        Typname:      "text",
        Typnamespace: pgCat,
        Typlen:       -1,
        Typbyval:     false,
        Typtype:      TypeTypeBase,
        Typcategory:  'S',
        Typisdefined: true,
        Typalign:     'i',
        Typstorage:   'x',
    })

    // varchar
    c.InsertType(&PgType{
        Oid:          VarcharOid,
        Typname:      "varchar",
        Typnamespace: pgCat,
        Typlen:       -1,
        Typbyval:     false,
        Typtype:      TypeTypeBase,
        Typcategory:  'S',
        Typisdefined: true,
        Typalign:     'i',
        Typstorage:   'x',
    })

    // numeric
    c.InsertType(&PgType{
        Oid:          NumericOid,
        Typname:      "numeric",
        Typnamespace: pgCat,
        Typlen:       -1,
        Typbyval:     false,
        Typtype:      TypeTypeBase,
        Typcategory:  'N',
        Typisdefined: true,
        Typalign:     'i',
        Typstorage:   'm',
    })

    // date
    c.InsertType(&PgType{
        Oid:          DateOid,
        Typname:      "date",
        Typnamespace: pgCat,
        Typlen:       4,
        Typbyval:     true,
        Typtype:      TypeTypeBase,
        Typcategory:  'D',
        Typisdefined: true,
        Typalign:     'i',
        Typstorage:   'p',
    })

    // timestamp
    c.InsertType(&PgType{
        Oid:          TimestampOid,
        Typname:      "timestamp",
        Typnamespace: pgCat,
        Typlen:       8,
        Typbyval:     true,
        Typtype:      TypeTypeBase,
        Typcategory:  'D',
        Typisdefined: true,
        Typalign:     'd',
        Typstorage:   'p',
    })

    // timestamptz
    c.InsertType(&PgType{
        Oid:          TimestampTzOid,
        Typname:      "timestamptz",
        Typnamespace: pgCat,
        Typlen:       8,
        Typbyval:     true,
        Typtype:      TypeTypeBase,
        Typcategory:  'D',
        Typisdefined: true,
        Typalign:     'd',
        Typstorage:   'p',
    })

    // Add type aliases
    c.addTypeAlias("integer", Int4Oid)
    c.addTypeAlias("bigint", Int8Oid)
    c.addTypeAlias("smallint", Int2Oid)
    c.addTypeAlias("real", Float4Oid)
    c.addTypeAlias("double precision", Float8Oid)
    c.addTypeAlias("boolean", BoolOid)
}

func (c *Catalog) addTypeAlias(name string, targetOid Oid) {
    target, _ := c.GetTypeByOid(targetOid)
    alias := *target
    alias.Typname = name
    // Alias shares same OID as target (don't insert, just for name resolution)
}
```

**Step 8: Run test to verify it passes**

Run: `go test ./pkg/catalog/... -v`
Expected: PASS

**Step 9: Commit**

```bash
git add internal/btree/ pkg/catalog/table.go pkg/catalog/catalog.go pkg/catalog/attribute_table.go pkg/catalog/depend_table.go pkg/catalog/bootstrap.go pkg/catalog/catalog_test.go
git commit -m "feat(catalog): add catalog storage with indexing

- Generic CatalogTable with OID and key indexes
- Specialized AttributeTable for pg_attribute
- Specialized DependTable for pg_depend
- Main Catalog struct with all system tables
- Bootstrap data for namespaces and built-in types

Co-Authored-By: Claude Opus 4.5 <noreply@anthropic.com>"
```

---

## Task 5: Parser Adapter

**Files:**
- Create: `pkg/parser/adapter.go`
- Create: `pkg/parser/ast.go`
- Test: `pkg/parser/adapter_test.go`

**Step 1: Write the failing test**

```go
// pkg/parser/adapter_test.go
package parser

import "testing"

func TestParseCreateTable(t *testing.T) {
    p := NewParser()

    stmts, err := p.Parse("CREATE TABLE users (id int, name text)")
    if err != nil {
        t.Fatalf("parse error: %v", err)
    }

    if len(stmts) != 1 {
        t.Fatalf("expected 1 statement, got %d", len(stmts))
    }

    create, ok := stmts[0].(*CreateTableStmt)
    if !ok {
        t.Fatalf("expected CreateTableStmt, got %T", stmts[0])
    }

    if create.TableName != "users" {
        t.Errorf("expected users, got %s", create.TableName)
    }

    if len(create.Columns) != 2 {
        t.Errorf("expected 2 columns, got %d", len(create.Columns))
    }
}
```

**Step 2: Run test to verify it fails**

Run: `go test ./pkg/parser/... -v`
Expected: FAIL

**Step 3: Write ast.go (our internal AST types)**

```go
// pkg/parser/ast.go
package parser

// Statement is the base interface for all DDL statements
type Statement interface {
    stmtNode()
}

// CreateTableStmt represents CREATE TABLE
type CreateTableStmt struct {
    SchemaName   string
    TableName    string
    IfNotExists  bool
    Columns      []*ColumnDef
    Constraints  []*TableConstraint
    Inherits     []string
    Temporary    bool
    Unlogged     bool
}

func (*CreateTableStmt) stmtNode() {}

// ColumnDef represents a column definition
type ColumnDef struct {
    Name        string
    TypeName    *TypeName
    NotNull     bool
    Default     Expr
    Constraints []*ColumnConstraint
    Collation   string
}

// TypeName represents a data type
type TypeName struct {
    Schema   string
    Name     string
    TypeMod  int32    // e.g., varchar(100) -> 104
    IsArray  bool
    ArrayDim int
}

// ColumnConstraint represents a column-level constraint
type ColumnConstraint struct {
    Name       string
    Type       ConstraintType
    Deferrable bool
    Deferred   bool
    // For FK
    RefTable  string
    RefColumn string
    OnDelete  FKAction
    OnUpdate  FKAction
    // For CHECK
    Expr Expr
}

// TableConstraint represents a table-level constraint
type TableConstraint struct {
    Name       string
    Type       ConstraintType
    Columns    []string
    Deferrable bool
    Deferred   bool
    // For FK
    RefTable   string
    RefColumns []string
    OnDelete   FKAction
    OnUpdate   FKAction
    // For CHECK
    Expr Expr
    // For EXCLUSION
    ExclusionOps []string
}

// ConstraintType is the type of constraint
type ConstraintType int

const (
    ConstraintPrimaryKey ConstraintType = iota
    ConstraintUnique
    ConstraintCheck
    ConstraintForeignKey
    ConstraintExclusion
    ConstraintNotNull
)

// FKAction is a foreign key action
type FKAction int

const (
    FKNoAction FKAction = iota
    FKRestrict
    FKCascade
    FKSetNull
    FKSetDefault
)

// DropTableStmt represents DROP TABLE
type DropTableStmt struct {
    Tables    []string
    IfExists  bool
    Cascade   bool
}

func (*DropTableStmt) stmtNode() {}

// AlterTableStmt represents ALTER TABLE
type AlterTableStmt struct {
    SchemaName string
    TableName  string
    Commands   []*AlterTableCmd
}

func (*AlterTableStmt) stmtNode() {}

// AlterTableCmd is a single ALTER TABLE command
type AlterTableCmd struct {
    Type        AlterTableCmdType
    ColumnName  string
    NewColumn   *ColumnDef
    NewName     string
    Constraint  *TableConstraint
    IfExists    bool
    Cascade     bool
}

// AlterTableCmdType is the type of ALTER TABLE command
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

// CreateIndexStmt represents CREATE INDEX
type CreateIndexStmt struct {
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

// IndexColumn represents a column in an index
type IndexColumn struct {
    Name       string
    Expr       Expr
    Collation  string
    OpClass    string
    Descending bool
    NullsFirst bool
}

// CreateViewStmt represents CREATE VIEW
type CreateViewStmt struct {
    SchemaName    string
    ViewName      string
    Replace       bool
    IfNotExists   bool
    Columns       []string
    Query         string // Raw query text for now
    CheckOption   string
}

func (*CreateViewStmt) stmtNode() {}

// CreateSchemaStmt represents CREATE SCHEMA
type CreateSchemaStmt struct {
    SchemaName  string
    IfNotExists bool
}

func (*CreateSchemaStmt) stmtNode() {}

// Expr is the base interface for expressions
type Expr interface {
    exprNode()
}

// Placeholder for expression types
type RawExpr struct {
    Text string
}

func (*RawExpr) exprNode() {}
```

**Step 4: Write adapter.go**

```go
// pkg/parser/adapter.go
package parser

import (
    "fmt"
    "strings"

    pgparser "github.com/bytebase/parser/pg"
    "github.com/bytebase/parser/pg/ast"
)

// Parser wraps the bytebase parser
type Parser struct{}

// NewParser creates a new parser
func NewParser() *Parser {
    return &Parser{}
}

// Parse parses SQL and returns our AST
func (p *Parser) Parse(sql string) ([]Statement, error) {
    stmts, err := pgparser.Parse(sql)
    if err != nil {
        return nil, fmt.Errorf("parse error: %w", err)
    }

    var result []Statement
    for _, stmt := range stmts {
        converted, err := p.convertStatement(stmt)
        if err != nil {
            return nil, err
        }
        if converted != nil {
            result = append(result, converted)
        }
    }

    return result, nil
}

func (p *Parser) convertStatement(stmt ast.Node) (Statement, error) {
    switch s := stmt.(type) {
    case *ast.CreateTableStmt:
        return p.convertCreateTable(s)
    case *ast.DropTableStmt:
        return p.convertDropTable(s)
    case *ast.AlterTableStmt:
        return p.convertAlterTable(s)
    case *ast.CreateIndexStmt:
        return p.convertCreateIndex(s)
    case *ast.CreateViewStmt:
        return p.convertCreateView(s)
    case *ast.CreateSchemaStmt:
        return p.convertCreateSchema(s)
    default:
        return nil, fmt.Errorf("unsupported statement type: %T", stmt)
    }
}

func (p *Parser) convertCreateTable(s *ast.CreateTableStmt) (*CreateTableStmt, error) {
    result := &CreateTableStmt{
        IfNotExists: s.IfNotExists,
    }

    if s.Name != nil {
        result.TableName = s.Name.Name
        if s.Name.Schema != "" {
            result.SchemaName = s.Name.Schema
        }
    }

    for _, col := range s.ColumnList {
        colDef, err := p.convertColumnDef(col)
        if err != nil {
            return nil, err
        }
        result.Columns = append(result.Columns, colDef)
    }

    for _, con := range s.ConstraintList {
        tableCon, err := p.convertTableConstraint(con)
        if err != nil {
            return nil, err
        }
        result.Constraints = append(result.Constraints, tableCon)
    }

    return result, nil
}

func (p *Parser) convertColumnDef(col *ast.ColumnDef) (*ColumnDef, error) {
    result := &ColumnDef{
        Name: col.ColumnName,
    }

    if col.Type != nil {
        result.TypeName = p.convertTypeName(col.Type)
    }

    for _, con := range col.ConstraintList {
        switch con.Type {
        case ast.ConstraintTypeNotNull:
            result.NotNull = true
        case ast.ConstraintTypeDefault:
            result.Default = &RawExpr{Text: con.Expression.Text()}
        case ast.ConstraintTypePrimary:
            result.Constraints = append(result.Constraints, &ColumnConstraint{
                Name: con.Name,
                Type: ConstraintPrimaryKey,
            })
        case ast.ConstraintTypeUnique:
            result.Constraints = append(result.Constraints, &ColumnConstraint{
                Name: con.Name,
                Type: ConstraintUnique,
            })
        case ast.ConstraintTypeForeign:
            colCon := &ColumnConstraint{
                Name: con.Name,
                Type: ConstraintForeignKey,
            }
            if con.Foreign != nil {
                colCon.RefTable = con.Foreign.Table.Name
                if len(con.Foreign.ColumnList) > 0 {
                    colCon.RefColumn = con.Foreign.ColumnList[0]
                }
                colCon.OnDelete = p.convertFKAction(con.Foreign.OnDelete)
                colCon.OnUpdate = p.convertFKAction(con.Foreign.OnUpdate)
            }
            result.Constraints = append(result.Constraints, colCon)
        case ast.ConstraintTypeCheck:
            result.Constraints = append(result.Constraints, &ColumnConstraint{
                Name: con.Name,
                Type: ConstraintCheck,
                Expr: &RawExpr{Text: con.Expression.Text()},
            })
        }
    }

    return result, nil
}

func (p *Parser) convertTypeName(t *ast.DataType) *TypeName {
    result := &TypeName{
        Name: strings.ToLower(t.Name),
    }

    // Handle typmod for varchar(n), numeric(p,s), etc.
    if len(t.Size) > 0 {
        // For varchar(100), typmod = 100 + 4
        // Simplified for now
        result.TypeMod = -1
    }

    return result
}

func (p *Parser) convertTableConstraint(con *ast.ConstraintDef) (*TableConstraint, error) {
    result := &TableConstraint{
        Name:       con.Name,
        Deferrable: con.Deferrable,
        Deferred:   con.InitDeferred,
    }

    switch con.Type {
    case ast.ConstraintTypePrimary:
        result.Type = ConstraintPrimaryKey
        result.Columns = con.KeyList
    case ast.ConstraintTypeUnique:
        result.Type = ConstraintUnique
        result.Columns = con.KeyList
    case ast.ConstraintTypeForeign:
        result.Type = ConstraintForeignKey
        result.Columns = con.KeyList
        if con.Foreign != nil {
            result.RefTable = con.Foreign.Table.Name
            result.RefColumns = con.Foreign.ColumnList
            result.OnDelete = p.convertFKAction(con.Foreign.OnDelete)
            result.OnUpdate = p.convertFKAction(con.Foreign.OnUpdate)
        }
    case ast.ConstraintTypeCheck:
        result.Type = ConstraintCheck
        result.Expr = &RawExpr{Text: con.Expression.Text()}
    }

    return result, nil
}

func (p *Parser) convertFKAction(action ast.ReferentialAction) FKAction {
    switch action {
    case ast.ReferentialActionNoAction:
        return FKNoAction
    case ast.ReferentialActionRestrict:
        return FKRestrict
    case ast.ReferentialActionCascade:
        return FKCascade
    case ast.ReferentialActionSetNull:
        return FKSetNull
    case ast.ReferentialActionSetDefault:
        return FKSetDefault
    default:
        return FKNoAction
    }
}

func (p *Parser) convertDropTable(s *ast.DropTableStmt) (*DropTableStmt, error) {
    result := &DropTableStmt{
        IfExists: s.IfExists,
        Cascade:  s.Behavior == ast.DropBehaviorCascade,
    }

    for _, name := range s.TableList {
        result.Tables = append(result.Tables, name.Name)
    }

    return result, nil
}

func (p *Parser) convertAlterTable(s *ast.AlterTableStmt) (*AlterTableStmt, error) {
    result := &AlterTableStmt{}

    if s.Table != nil {
        result.TableName = s.Table.Name
        if s.Table.Schema != "" {
            result.SchemaName = s.Table.Schema
        }
    }

    for _, cmd := range s.AlterItemList {
        altCmd, err := p.convertAlterTableCmd(cmd)
        if err != nil {
            return nil, err
        }
        result.Commands = append(result.Commands, altCmd)
    }

    return result, nil
}

func (p *Parser) convertAlterTableCmd(cmd *ast.AlterTableItem) (*AlterTableCmd, error) {
    result := &AlterTableCmd{}

    switch cmd.Type {
    case ast.AlterTableItemAddColumn:
        result.Type = ATAddColumn
        if cmd.AddColumn != nil {
            colDef, err := p.convertColumnDef(cmd.AddColumn)
            if err != nil {
                return nil, err
            }
            result.NewColumn = colDef
        }
    case ast.AlterTableItemDropColumn:
        result.Type = ATDropColumn
        result.ColumnName = cmd.ColumnName
        result.IfExists = cmd.IfExists
        result.Cascade = cmd.DropBehavior == ast.DropBehaviorCascade
    case ast.AlterTableItemAddConstraint:
        result.Type = ATAddConstraint
        if cmd.Constraint != nil {
            con, err := p.convertTableConstraint(cmd.Constraint)
            if err != nil {
                return nil, err
            }
            result.Constraint = con
        }
    case ast.AlterTableItemDropConstraint:
        result.Type = ATDropConstraint
        result.ColumnName = cmd.ConstraintName
        result.IfExists = cmd.IfExists
        result.Cascade = cmd.DropBehavior == ast.DropBehaviorCascade
    case ast.AlterTableItemSetNotNull:
        result.Type = ATSetNotNull
        result.ColumnName = cmd.ColumnName
    case ast.AlterTableItemDropNotNull:
        result.Type = ATDropNotNull
        result.ColumnName = cmd.ColumnName
    case ast.AlterTableItemSetDefault:
        result.Type = ATSetDefault
        result.ColumnName = cmd.ColumnName
    case ast.AlterTableItemDropDefault:
        result.Type = ATDropDefault
        result.ColumnName = cmd.ColumnName
    }

    return result, nil
}

func (p *Parser) convertCreateIndex(s *ast.CreateIndexStmt) (*CreateIndexStmt, error) {
    result := &CreateIndexStmt{
        IndexName:   s.IndexName,
        Unique:      s.Unique,
        IfNotExists: s.IfNotExists,
    }

    if s.Table != nil {
        result.TableName = s.Table.Name
    }

    for _, col := range s.IndexList {
        indexCol := &IndexColumn{
            Name:       col.Expression.Text(),
            Descending: col.Order == ast.OrderTypeDesc,
            NullsFirst: col.NullOrder == ast.NullOrderTypeFirst,
        }
        result.Columns = append(result.Columns, indexCol)
    }

    return result, nil
}

func (p *Parser) convertCreateView(s *ast.CreateViewStmt) (*CreateViewStmt, error) {
    result := &CreateViewStmt{
        Replace: s.Replace,
    }

    if s.Name != nil {
        result.ViewName = s.Name.Name
        if s.Name.Schema != "" {
            result.SchemaName = s.Name.Schema
        }
    }

    if s.Select != nil {
        result.Query = s.Select.Text()
    }

    return result, nil
}

func (p *Parser) convertCreateSchema(s *ast.CreateSchemaStmt) (*CreateSchemaStmt, error) {
    return &CreateSchemaStmt{
        SchemaName:  s.Name,
        IfNotExists: s.IfNotExists,
    }, nil
}
```

**Step 5: Run test to verify it passes**

Run: `go test ./pkg/parser/... -v`
Expected: PASS

**Step 6: Commit**

```bash
git add pkg/parser/
git commit -m "feat(parser): add parser adapter for bytebase/parser/pg

- Internal AST types for DDL statements
- Adapter converting external AST to internal types
- Support for CREATE/DROP/ALTER TABLE, CREATE INDEX, CREATE VIEW

Co-Authored-By: Claude Opus 4.5 <noreply@anthropic.com>"
```

---

## Task 6: CREATE TABLE Executor

**Files:**
- Create: `pkg/executor/executor.go`
- Create: `pkg/executor/create_table.go`
- Test: `pkg/executor/create_table_test.go`

**Step 1: Write the failing test**

```go
// pkg/executor/create_table_test.go
package executor

import (
    "testing"

    "github.com/pgmeta/pgddl/pkg/catalog"
)

func TestCreateSimpleTable(t *testing.T) {
    cat := catalog.NewCatalog()
    exec := NewExecutor(cat)

    err := exec.Execute("CREATE TABLE users (id int, name text)")
    if err != nil {
        t.Fatalf("execution failed: %v", err)
    }

    // Verify pg_class entry
    cls, ok := cat.GetClassByName(catalog.PublicNamespaceOid, "users")
    if !ok {
        t.Fatal("table not found in pg_class")
    }

    if cls.Relkind != catalog.RelKindRelation {
        t.Errorf("expected relation kind 'r', got %c", cls.Relkind)
    }

    if cls.Relnatts != 2 {
        t.Errorf("expected 2 columns, got %d", cls.Relnatts)
    }

    // Verify attributes
    attrs := cat.GetAttributes(cls.Oid)
    if len(attrs) != 2 {
        t.Fatalf("expected 2 attributes, got %d", len(attrs))
    }

    if attrs[0].Attname != "id" {
        t.Errorf("expected first column 'id', got %s", attrs[0].Attname)
    }

    if attrs[0].Atttypid != catalog.Int4Oid {
        t.Errorf("expected int4 type, got %d", attrs[0].Atttypid)
    }

    // Verify row type was created
    rowType, ok := cat.GetTypeByOid(cls.Reltype)
    if !ok {
        t.Fatal("row type not found")
    }

    if rowType.Typname != "users" {
        t.Errorf("row type name should be 'users', got %s", rowType.Typname)
    }
}

func TestCreateTableIfNotExists(t *testing.T) {
    cat := catalog.NewCatalog()
    exec := NewExecutor(cat)

    err := exec.Execute("CREATE TABLE users (id int)")
    if err != nil {
        t.Fatalf("first create failed: %v", err)
    }

    // Should fail without IF NOT EXISTS
    err = exec.Execute("CREATE TABLE users (id int)")
    if err == nil {
        t.Fatal("expected error for duplicate table")
    }

    // Should succeed with IF NOT EXISTS
    err = exec.Execute("CREATE TABLE IF NOT EXISTS users (id int)")
    if err != nil {
        t.Fatalf("IF NOT EXISTS failed: %v", err)
    }
}
```

**Step 2: Run test to verify it fails**

Run: `go test ./pkg/executor/... -v`
Expected: FAIL

**Step 3: Write executor.go**

```go
// pkg/executor/executor.go
package executor

import (
    "fmt"

    "github.com/pgmeta/pgddl/pkg/catalog"
    "github.com/pgmeta/pgddl/pkg/parser"
)

// Executor executes DDL statements
type Executor struct {
    catalog *catalog.Catalog
    parser  *parser.Parser
}

// NewExecutor creates a new executor
func NewExecutor(cat *catalog.Catalog) *Executor {
    return &Executor{
        catalog: cat,
        parser:  parser.NewParser(),
    }
}

// Execute parses and executes a DDL statement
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

// resolveNamespace resolves a schema name to its OID
func (e *Executor) resolveNamespace(schemaName string) (catalog.Oid, error) {
    if schemaName == "" {
        // Default to public schema
        return catalog.PublicNamespaceOid, nil
    }

    ns, ok := e.catalog.GetNamespaceByName(schemaName)
    if !ok {
        return catalog.InvalidOid, fmt.Errorf("schema %q does not exist", schemaName)
    }

    return ns.Oid, nil
}

// resolveTypeName resolves a type name to its OID
func (e *Executor) resolveTypeName(typeName *parser.TypeName) (catalog.Oid, int32, error) {
    if typeName == nil {
        return catalog.InvalidOid, -1, fmt.Errorf("type name is nil")
    }

    // Try pg_catalog first
    typ, ok := e.catalog.GetTypeByName(catalog.PgCatalogNamespaceOid, typeName.Name)
    if ok {
        return typ.Oid, typeName.TypeMod, nil
    }

    // Handle common aliases
    switch typeName.Name {
    case "integer":
        return catalog.Int4Oid, -1, nil
    case "bigint":
        return catalog.Int8Oid, -1, nil
    case "smallint":
        return catalog.Int2Oid, -1, nil
    case "real":
        return catalog.Float4Oid, -1, nil
    case "double precision":
        return catalog.Float8Oid, -1, nil
    case "boolean":
        return catalog.BoolOid, -1, nil
    case "int":
        return catalog.Int4Oid, -1, nil
    }

    return catalog.InvalidOid, -1, fmt.Errorf("type %q does not exist", typeName.Name)
}
```

**Step 4: Write create_table.go**

```go
// pkg/executor/create_table.go
package executor

import (
    "fmt"

    "github.com/pgmeta/pgddl/pkg/catalog"
    "github.com/pgmeta/pgddl/pkg/parser"
)

// ExecuteCreateTable implements CREATE TABLE
// Reference: DefineRelation() in tablecmds.c
func (e *Executor) ExecuteCreateTable(stmt *parser.CreateTableStmt) error {
    // 1. Resolve namespace
    namespaceOid, err := e.resolveNamespace(stmt.SchemaName)
    if err != nil {
        return err
    }

    // 2. Check if relation already exists
    if existing, ok := e.catalog.GetClassByName(namespaceOid, stmt.TableName); ok {
        if stmt.IfNotExists {
            return nil // Silently skip
        }
        return fmt.Errorf("relation %q already exists (OID %d)", stmt.TableName, existing.Oid)
    }

    // 3. Allocate OIDs (in PG order)
    relOid := e.catalog.AllocateOid()
    typeOid := e.catalog.AllocateOid()
    arrayOid := e.catalog.AllocateOid()

    // 4. Create the row type first (AddNewRelationType)
    rowType := &catalog.PgType{
        Oid:          typeOid,
        Typname:      stmt.TableName,
        Typnamespace: namespaceOid,
        Typlen:       -1,
        Typbyval:     false,
        Typtype:      catalog.TypeTypeComposite,
        Typcategory:  'C',
        Typisdefined: true,
        Typrelid:     relOid,
        Typarray:     arrayOid,
        Typalign:     'd',
        Typstorage:   'x',
    }
    e.catalog.InsertType(rowType)

    // 5. Create the array type
    arrayType := &catalog.PgType{
        Oid:          arrayOid,
        Typname:      "_" + stmt.TableName,
        Typnamespace: namespaceOid,
        Typlen:       -1,
        Typbyval:     false,
        Typtype:      catalog.TypeTypeBase,
        Typcategory:  'A',
        Typisdefined: true,
        Typelem:      typeOid,
        Typalign:     'd',
        Typstorage:   'x',
        Typdelim:     ',',
    }
    e.catalog.InsertType(arrayType)

    // 6. Determine persistence
    var persistence byte = 'p' // permanent
    if stmt.Temporary {
        persistence = 't'
    } else if stmt.Unlogged {
        persistence = 'u'
    }

    // 7. Create pg_class entry
    rel := &catalog.PgClass{
        Oid:            relOid,
        Relname:        stmt.TableName,
        Relnamespace:   namespaceOid,
        Reltype:        typeOid,
        Relkind:        catalog.RelKindRelation,
        Relpersistence: persistence,
        Relnatts:       int16(len(stmt.Columns)),
        Relispopulated: true,
    }
    e.catalog.InsertClass(rel)

    // 8. Add columns
    for i, col := range stmt.Columns {
        typeOid, typmod, err := e.resolveTypeName(col.TypeName)
        if err != nil {
            return fmt.Errorf("column %q: %w", col.Name, err)
        }

        typ, _ := e.catalog.GetTypeByOid(typeOid)

        attr := &catalog.PgAttribute{
            Attrelid:    relOid,
            Attname:     col.Name,
            Atttypid:    typeOid,
            Attnum:      int16(i + 1),
            Atttypmod:   typmod,
            Attnotnull:  col.NotNull,
            Atthasdef:   col.Default != nil,
            Attislocal:  true,
            Attlen:      typ.Typlen,
            Attbyval:    typ.Typbyval,
            Attalign:    typ.Typalign,
            Attstorage:  typ.Typstorage,
        }
        e.catalog.InsertAttribute(attr)

        // Record dependency on type
        e.catalog.InsertDepend(&catalog.PgDepend{
            Classid:    catalog.PgAttributeOid,
            Objid:      relOid,
            Objsubid:   int32(i + 1),
            Refclassid: catalog.PgTypeOid,
            Refobjid:   typeOid,
            Deptype:    catalog.DepNormal,
        })

        // Handle column constraints
        for _, con := range col.Constraints {
            if err := e.handleColumnConstraint(rel, attr, con); err != nil {
                return err
            }
        }

        // Handle default value
        if col.Default != nil {
            attrDef := &catalog.PgAttrdef{
                Oid:     e.catalog.AllocateOid(),
                Adrelid: relOid,
                Adnum:   int16(i + 1),
                Adbin:   col.Default.(*parser.RawExpr).Text,
            }
            e.catalog.InsertAttrdef(attrDef)

            e.catalog.InsertDepend(&catalog.PgDepend{
                Classid:    catalog.PgAttrdefOid,
                Objid:      attrDef.Oid,
                Refclassid: catalog.PgClassOid,
                Refobjid:   relOid,
                Deptype:    catalog.DepAuto,
            })
        }
    }

    // 9. Process table-level constraints
    for _, con := range stmt.Constraints {
        if err := e.handleTableConstraint(rel, con); err != nil {
            return err
        }
    }

    // 10. Record dependency on namespace
    e.catalog.InsertDepend(&catalog.PgDepend{
        Classid:    catalog.PgClassOid,
        Objid:      relOid,
        Refclassid: catalog.PgNamespaceOid,
        Refobjid:   namespaceOid,
        Deptype:    catalog.DepNormal,
    })

    return nil
}

func (e *Executor) handleColumnConstraint(rel *catalog.PgClass, attr *catalog.PgAttribute, con *parser.ColumnConstraint) error {
    switch con.Type {
    case parser.ConstraintPrimaryKey:
        return e.createPrimaryKeyConstraint(rel, []string{attr.Attname}, con.Name)
    case parser.ConstraintUnique:
        return e.createUniqueConstraint(rel, []string{attr.Attname}, con.Name)
    case parser.ConstraintForeignKey:
        return e.createForeignKeyConstraint(rel, []string{attr.Attname}, con)
    case parser.ConstraintCheck:
        return e.createCheckConstraint(rel, con.Expr, con.Name)
    }
    return nil
}

func (e *Executor) handleTableConstraint(rel *catalog.PgClass, con *parser.TableConstraint) error {
    switch con.Type {
    case parser.ConstraintPrimaryKey:
        return e.createPrimaryKeyConstraint(rel, con.Columns, con.Name)
    case parser.ConstraintUnique:
        return e.createUniqueConstraint(rel, con.Columns, con.Name)
    case parser.ConstraintForeignKey:
        colCon := &parser.ColumnConstraint{
            Name:      con.Name,
            Type:      parser.ConstraintForeignKey,
            RefTable:  con.RefTable,
            OnDelete:  con.OnDelete,
            OnUpdate:  con.OnUpdate,
        }
        return e.createForeignKeyConstraint(rel, con.Columns, colCon)
    case parser.ConstraintCheck:
        return e.createCheckConstraint(rel, con.Expr, con.Name)
    }
    return nil
}

func (e *Executor) createPrimaryKeyConstraint(rel *catalog.PgClass, columns []string, name string) error {
    if name == "" {
        name = rel.Relname + "_pkey"
    }

    // Get column numbers
    conkey := make([]int16, len(columns))
    for i, colName := range columns {
        attr, ok := e.catalog.GetAttributeByName(rel.Oid, colName)
        if !ok {
            return fmt.Errorf("column %q does not exist", colName)
        }
        conkey[i] = attr.Attnum

        // PK columns are implicitly NOT NULL
        attr.Attnotnull = true
    }

    // Create supporting index
    indexOid, err := e.createConstraintIndex(rel, columns, name+"_idx", true, true)
    if err != nil {
        return err
    }

    // Create constraint
    conOid := e.catalog.AllocateOid()
    con := &catalog.PgConstraint{
        Oid:          conOid,
        Conname:      name,
        Connamespace: rel.Relnamespace,
        Contype:      catalog.ConstraintPrimaryKey,
        Conrelid:     rel.Oid,
        Conindid:     indexOid,
        Convalidated: true,
        Conkey:       conkey,
    }
    e.catalog.InsertConstraint(con)

    return nil
}

func (e *Executor) createUniqueConstraint(rel *catalog.PgClass, columns []string, name string) error {
    if name == "" {
        name = rel.Relname + "_" + columns[0] + "_key"
    }

    conkey := make([]int16, len(columns))
    for i, colName := range columns {
        attr, ok := e.catalog.GetAttributeByName(rel.Oid, colName)
        if !ok {
            return fmt.Errorf("column %q does not exist", colName)
        }
        conkey[i] = attr.Attnum
    }

    indexOid, err := e.createConstraintIndex(rel, columns, name+"_idx", true, false)
    if err != nil {
        return err
    }

    conOid := e.catalog.AllocateOid()
    con := &catalog.PgConstraint{
        Oid:          conOid,
        Conname:      name,
        Connamespace: rel.Relnamespace,
        Contype:      catalog.ConstraintUnique,
        Conrelid:     rel.Oid,
        Conindid:     indexOid,
        Convalidated: true,
        Conkey:       conkey,
    }
    e.catalog.InsertConstraint(con)

    return nil
}

func (e *Executor) createForeignKeyConstraint(rel *catalog.PgClass, columns []string, con *parser.ColumnConstraint) error {
    // Simplified FK implementation
    name := con.Name
    if name == "" {
        name = rel.Relname + "_" + columns[0] + "_fkey"
    }

    conkey := make([]int16, len(columns))
    for i, colName := range columns {
        attr, ok := e.catalog.GetAttributeByName(rel.Oid, colName)
        if !ok {
            return fmt.Errorf("column %q does not exist", colName)
        }
        conkey[i] = attr.Attnum
    }

    // Resolve referenced table
    refRel, ok := e.catalog.GetClassByName(catalog.PublicNamespaceOid, con.RefTable)
    if !ok {
        return fmt.Errorf("referenced table %q does not exist", con.RefTable)
    }

    conOid := e.catalog.AllocateOid()
    fkCon := &catalog.PgConstraint{
        Oid:          conOid,
        Conname:      name,
        Connamespace: rel.Relnamespace,
        Contype:      catalog.ConstraintForeignKey,
        Conrelid:     rel.Oid,
        Confrelid:    refRel.Oid,
        Convalidated: true,
        Conkey:       conkey,
        Confupdtype:  e.fkActionToByte(con.OnUpdate),
        Confdeltype:  e.fkActionToByte(con.OnDelete),
        Confmatchtype: 's', // simple
    }
    e.catalog.InsertConstraint(fkCon)

    return nil
}

func (e *Executor) createCheckConstraint(rel *catalog.PgClass, expr parser.Expr, name string) error {
    if name == "" {
        name = rel.Relname + "_check"
    }

    conOid := e.catalog.AllocateOid()
    con := &catalog.PgConstraint{
        Oid:          conOid,
        Conname:      name,
        Connamespace: rel.Relnamespace,
        Contype:      catalog.ConstraintCheck,
        Conrelid:     rel.Oid,
        Convalidated: true,
        Conbin:       expr.(*parser.RawExpr).Text,
    }
    e.catalog.InsertConstraint(con)

    rel.Relchecks++
    e.catalog.UpdateClass(rel)

    return nil
}

func (e *Executor) createConstraintIndex(rel *catalog.PgClass, columns []string, name string, unique bool, isPrimary bool) (catalog.Oid, error) {
    indexOid := e.catalog.AllocateOid()

    // Create pg_class entry for index
    indexRel := &catalog.PgClass{
        Oid:          indexOid,
        Relname:      name,
        Relnamespace: rel.Relnamespace,
        Relkind:      catalog.RelKindIndex,
        Relpersistence: rel.Relpersistence,
    }
    e.catalog.InsertClass(indexRel)

    // Build indkey
    indkey := make([]int16, len(columns))
    for i, colName := range columns {
        attr, _ := e.catalog.GetAttributeByName(rel.Oid, colName)
        indkey[i] = attr.Attnum
    }

    // Create pg_index entry
    idx := &catalog.PgIndex{
        Indexrelid:  indexOid,
        Indrelid:    rel.Oid,
        Indnatts:    int16(len(columns)),
        Indnkeyatts: int16(len(columns)),
        Indisunique: unique,
        Indisprimary: isPrimary,
        Indisvalid:  true,
        Indisready:  true,
        Indislive:   true,
        Indkey:      indkey,
    }
    e.catalog.InsertIndex(idx)

    // Update rel.Relhasindex
    rel.Relhasindex = true
    e.catalog.UpdateClass(rel)

    // Record dependency
    e.catalog.InsertDepend(&catalog.PgDepend{
        Classid:    catalog.PgClassOid,
        Objid:      indexOid,
        Refclassid: catalog.PgClassOid,
        Refobjid:   rel.Oid,
        Deptype:    catalog.DepAuto,
    })

    return indexOid, nil
}

func (e *Executor) fkActionToByte(action parser.FKAction) byte {
    switch action {
    case parser.FKNoAction:
        return 'a'
    case parser.FKRestrict:
        return 'r'
    case parser.FKCascade:
        return 'c'
    case parser.FKSetNull:
        return 'n'
    case parser.FKSetDefault:
        return 'd'
    default:
        return 'a'
    }
}
```

**Step 5: Add stub methods for other executors**

```go
// pkg/executor/stubs.go
package executor

import (
    "fmt"

    "github.com/pgmeta/pgddl/pkg/parser"
)

func (e *Executor) ExecuteDropTable(stmt *parser.DropTableStmt) error {
    return fmt.Errorf("DROP TABLE not yet implemented")
}

func (e *Executor) ExecuteAlterTable(stmt *parser.AlterTableStmt) error {
    return fmt.Errorf("ALTER TABLE not yet implemented")
}

func (e *Executor) ExecuteCreateIndex(stmt *parser.CreateIndexStmt) error {
    return fmt.Errorf("CREATE INDEX not yet implemented")
}

func (e *Executor) ExecuteCreateView(stmt *parser.CreateViewStmt) error {
    return fmt.Errorf("CREATE VIEW not yet implemented")
}

func (e *Executor) ExecuteCreateSchema(stmt *parser.CreateSchemaStmt) error {
    return fmt.Errorf("CREATE SCHEMA not yet implemented")
}
```

**Step 6: Run test to verify it passes**

Run: `go test ./pkg/executor/... -v`
Expected: PASS

**Step 7: Commit**

```bash
git add pkg/executor/
git commit -m "feat(executor): implement CREATE TABLE executor

- ExecuteCreateTable following PG's DefineRelation pattern
- Row type and array type creation
- Column definition with type resolution
- PRIMARY KEY, UNIQUE, FOREIGN KEY, CHECK constraints
- Supporting index creation for PK/UNIQUE
- Dependency tracking

Co-Authored-By: Claude Opus 4.5 <noreply@anthropic.com>"
```

---

## Task 7: DROP TABLE Executor

**Files:**
- Modify: `pkg/executor/stubs.go` -> `pkg/executor/drop_table.go`
- Test: `pkg/executor/drop_table_test.go`

**Step 1: Write the failing test**

```go
// pkg/executor/drop_table_test.go
package executor

import (
    "testing"

    "github.com/pgmeta/pgddl/pkg/catalog"
)

func TestDropTable(t *testing.T) {
    cat := catalog.NewCatalog()
    exec := NewExecutor(cat)

    // Create table
    err := exec.Execute("CREATE TABLE users (id int PRIMARY KEY, name text)")
    if err != nil {
        t.Fatalf("create failed: %v", err)
    }

    // Drop table
    err = exec.Execute("DROP TABLE users")
    if err != nil {
        t.Fatalf("drop failed: %v", err)
    }

    // Verify table is gone
    _, ok := cat.GetClassByName(catalog.PublicNamespaceOid, "users")
    if ok {
        t.Error("table should not exist after drop")
    }

    // Verify row type is gone
    _, ok = cat.GetTypeByName(catalog.PublicNamespaceOid, "users")
    if ok {
        t.Error("row type should not exist after drop")
    }
}

func TestDropTableIfExists(t *testing.T) {
    cat := catalog.NewCatalog()
    exec := NewExecutor(cat)

    // Should fail without IF EXISTS
    err := exec.Execute("DROP TABLE nonexistent")
    if err == nil {
        t.Fatal("expected error for nonexistent table")
    }

    // Should succeed with IF EXISTS
    err = exec.Execute("DROP TABLE IF EXISTS nonexistent")
    if err != nil {
        t.Fatalf("IF EXISTS should not fail: %v", err)
    }
}
```

**Step 2: Run test to verify it fails**

Run: `go test ./pkg/executor/... -v -run TestDropTable`
Expected: FAIL

**Step 3: Write drop_table.go**

```go
// pkg/executor/drop_table.go
package executor

import (
    "fmt"

    "github.com/pgmeta/pgddl/pkg/catalog"
    "github.com/pgmeta/pgddl/pkg/parser"
)

// ExecuteDropTable implements DROP TABLE
// Reference: RemoveRelations() in tablecmds.c
func (e *Executor) ExecuteDropTable(stmt *parser.DropTableStmt) error {
    for _, tableName := range stmt.Tables {
        // Resolve relation
        rel, ok := e.catalog.GetClassByName(catalog.PublicNamespaceOid, tableName)
        if !ok {
            if stmt.IfExists {
                continue
            }
            return fmt.Errorf("table %q does not exist", tableName)
        }

        // Check dependencies
        if err := e.dropRelation(rel, stmt.Cascade); err != nil {
            return err
        }
    }

    return nil
}

func (e *Executor) dropRelation(rel *catalog.PgClass, cascade bool) error {
    // Get all dependents
    deps := e.catalog.GetDependents(catalog.PgClassOid, rel.Oid)

    for _, dep := range deps {
        switch dep.Deptype {
        case catalog.DepInternal, catalog.DepAuto:
            // Internal/auto deps are auto-dropped
            if err := e.dropObjectByClassOid(dep.Classid, dep.Objid); err != nil {
                return err
            }
        case catalog.DepNormal:
            if cascade {
                if err := e.dropObjectByClassOid(dep.Classid, dep.Objid); err != nil {
                    return err
                }
            } else {
                return fmt.Errorf("cannot drop %s because other objects depend on it", rel.Relname)
            }
        }
    }

    // Delete indexes
    indexes := e.catalog.GetIndexesByRelid(rel.Oid)
    for _, idx := range indexes {
        indexRel, _ := e.catalog.GetClassByOid(idx.Indexrelid)
        if indexRel != nil {
            e.catalog.DeleteClass(indexRel.Oid)
        }
    }

    // Delete attributes
    e.catalog.DeleteAttributesByRelid(rel.Oid)

    // Delete constraints
    e.catalog.DeleteConstraintsByRelid(rel.Oid)

    // Delete row type and array type
    if rel.Reltype != catalog.InvalidOid {
        rowType, _ := e.catalog.GetTypeByOid(rel.Reltype)
        if rowType != nil {
            // Delete array type first
            if rowType.Typarray != catalog.InvalidOid {
                e.catalog.DeleteType(rowType.Typarray)
            }
            e.catalog.DeleteType(rel.Reltype)
        }
    }

    // Delete the relation itself
    e.catalog.DeleteClass(rel.Oid)

    return nil
}

func (e *Executor) dropObjectByClassOid(classOid, objOid catalog.Oid) error {
    switch classOid {
    case catalog.PgClassOid:
        rel, ok := e.catalog.GetClassByOid(objOid)
        if ok {
            return e.dropRelation(rel, true)
        }
    case catalog.PgTypeOid:
        e.catalog.DeleteType(objOid)
    case catalog.PgConstraintOid:
        // Constraints are deleted with their table
    case catalog.PgAttrdefOid:
        // Attrdefs are deleted with their table
    }
    return nil
}
```

**Step 4: Add DeleteType method to catalog**

```go
// Add to pkg/catalog/catalog.go
func (c *Catalog) DeleteType(oid Oid) {
    c.types.Delete(oid)
}
```

**Step 5: Run test to verify it passes**

Run: `go test ./pkg/executor/... -v -run TestDropTable`
Expected: PASS

**Step 6: Commit**

```bash
git add pkg/executor/drop_table.go pkg/executor/drop_table_test.go pkg/catalog/catalog.go
git commit -m "feat(executor): implement DROP TABLE executor

- ExecuteDropTable following PG's RemoveRelations pattern
- Cascade drop handling for dependencies
- IF EXISTS support
- Automatic cleanup of row/array types, indexes, constraints

Co-Authored-By: Claude Opus 4.5 <noreply@anthropic.com>"
```

---

## Task 8: Testcontainers Comparison Test Framework

**Files:**
- Create: `test/comparison_test.go`
- Create: `test/testutil.go`

**Step 1: Write testutil.go**

```go
// test/testutil.go
package test

import (
    "context"
    "database/sql"
    "fmt"
    "strings"
    "testing"

    "github.com/pgmeta/pgddl/pkg/catalog"
    "github.com/pgmeta/pgddl/pkg/executor"
    _ "github.com/lib/pq"
    "github.com/testcontainers/testcontainers-go"
    "github.com/testcontainers/testcontainers-go/modules/postgres"
)

// PGComparisonTest provides comparison testing against real PostgreSQL
type PGComparisonTest struct {
    container *postgres.PostgresContainer
    db        *sql.DB
    catalog   *catalog.Catalog
    executor  *executor.Executor
    t         *testing.T
}

// NewPGComparisonTest creates a new comparison test instance
func NewPGComparisonTest(t *testing.T) *PGComparisonTest {
    ctx := context.Background()

    container, err := postgres.Run(ctx,
        "postgres:16-alpine",
        postgres.WithDatabase("testdb"),
        postgres.WithUsername("test"),
        postgres.WithPassword("test"),
        testcontainers.WithWaitStrategy(nil),
    )
    if err != nil {
        t.Fatalf("Failed to start container: %v", err)
    }

    connStr, err := container.ConnectionString(ctx, "sslmode=disable")
    if err != nil {
        t.Fatalf("Failed to get connection string: %v", err)
    }

    db, err := sql.Open("postgres", connStr)
    if err != nil {
        t.Fatalf("Failed to connect: %v", err)
    }

    // Wait for connection
    if err := db.Ping(); err != nil {
        t.Fatalf("Failed to ping: %v", err)
    }

    cat := catalog.NewCatalog()

    return &PGComparisonTest{
        container: container,
        db:        db,
        catalog:   cat,
        executor:  executor.NewExecutor(cat),
        t:         t,
    }
}

// Close cleans up resources
func (p *PGComparisonTest) Close() {
    p.db.Close()
    p.container.Terminate(context.Background())
}

// ExecuteAndCompare executes DDL in both systems and compares results
func (p *PGComparisonTest) ExecuteAndCompare(ddl string) {
    p.t.Helper()

    // Execute in real PostgreSQL
    _, err := p.db.Exec(ddl)
    if err != nil {
        p.t.Fatalf("PostgreSQL execution failed: %v", err)
    }

    // Execute in our implementation
    err = p.executor.Execute(ddl)
    if err != nil {
        p.t.Fatalf("Our execution failed: %v", err)
    }

    // Compare system tables
    p.comparePgClass()
    p.comparePgAttribute()
}

func (p *PGComparisonTest) comparePgClass() {
    p.t.Helper()

    rows, err := p.db.Query(`
        SELECT relname, relkind::text, relnatts, relhasindex, relchecks
        FROM pg_class
        WHERE relnamespace = 'public'::regnamespace
        ORDER BY relname
    `)
    if err != nil {
        p.t.Fatalf("Query failed: %v", err)
    }
    defer rows.Close()

    var pgResults []pgClassRow
    for rows.Next() {
        var r pgClassRow
        if err := rows.Scan(&r.relname, &r.relkind, &r.relnatts, &r.relhasindex, &r.relchecks); err != nil {
            p.t.Fatalf("Scan failed: %v", err)
        }
        pgResults = append(pgResults, r)
    }

    // Get our results - filter for public schema
    publicNs, _ := p.catalog.GetNamespaceByName("public")
    ourClasses := p.catalog.GetClassesByNamespace(publicNs.Oid)

    if len(pgResults) != len(ourClasses) {
        p.t.Errorf("pg_class row count mismatch: PG=%d, ours=%d", len(pgResults), len(ourClasses))
        return
    }

    for i, pg := range pgResults {
        our := ourClasses[i]

        if pg.relname != our.Relname {
            p.t.Errorf("relname mismatch at %d: PG=%s, ours=%s", i, pg.relname, our.Relname)
        }
        if pg.relkind != string(our.Relkind) {
            p.t.Errorf("relkind mismatch for %s: PG=%s, ours=%c", pg.relname, pg.relkind, our.Relkind)
        }
        if pg.relnatts != int(our.Relnatts) {
            p.t.Errorf("relnatts mismatch for %s: PG=%d, ours=%d", pg.relname, pg.relnatts, our.Relnatts)
        }
    }
}

func (p *PGComparisonTest) comparePgAttribute() {
    p.t.Helper()

    rows, err := p.db.Query(`
        SELECT c.relname, a.attname, a.atttypid::regtype::text, a.attnum, a.attnotnull, a.atthasdef
        FROM pg_attribute a
        JOIN pg_class c ON a.attrelid = c.oid
        WHERE c.relnamespace = 'public'::regnamespace
          AND a.attnum > 0
          AND NOT a.attisdropped
        ORDER BY c.relname, a.attnum
    `)
    if err != nil {
        p.t.Fatalf("Query failed: %v", err)
    }
    defer rows.Close()

    var pgResults []pgAttributeRow
    for rows.Next() {
        var r pgAttributeRow
        if err := rows.Scan(&r.relname, &r.attname, &r.atttypid, &r.attnum, &r.attnotnull, &r.atthasdef); err != nil {
            p.t.Fatalf("Scan failed: %v", err)
        }
        pgResults = append(pgResults, r)
    }

    // Compare with our attributes
    for _, pg := range pgResults {
        cls, ok := p.catalog.GetClassByName(catalog.PublicNamespaceOid, pg.relname)
        if !ok {
            continue // Skip indexes
        }

        attr, ok := p.catalog.GetAttribute(cls.Oid, int16(pg.attnum))
        if !ok {
            p.t.Errorf("attribute not found: %s.%s", pg.relname, pg.attname)
            continue
        }

        if attr.Attname != pg.attname {
            p.t.Errorf("attname mismatch: PG=%s, ours=%s", pg.attname, attr.Attname)
        }
        if attr.Attnotnull != pg.attnotnull {
            p.t.Errorf("attnotnull mismatch for %s.%s: PG=%v, ours=%v", pg.relname, pg.attname, pg.attnotnull, attr.Attnotnull)
        }
    }
}

type pgClassRow struct {
    relname     string
    relkind     string
    relnatts    int
    relhasindex bool
    relchecks   int
}

type pgAttributeRow struct {
    relname    string
    attname    string
    atttypid   string
    attnum     int
    attnotnull bool
    atthasdef  bool
}

func normalizeSQL(sql string) string {
    sql = strings.ToLower(sql)
    sql = strings.Join(strings.Fields(sql), " ")
    return sql
}
```

**Step 2: Add GetClassesByNamespace to catalog**

```go
// Add to pkg/catalog/catalog.go
func (c *Catalog) GetClassesByNamespace(nsOid Oid) []*PgClass {
    return c.classes.Scan(func(cls *PgClass) bool {
        return cls.Relnamespace == nsOid && cls.Relkind == RelKindRelation
    })
}
```

**Step 3: Write comparison_test.go**

```go
// test/comparison_test.go
//go:build integration

package test

import "testing"

func TestCreateTableComparison(t *testing.T) {
    if testing.Short() {
        t.Skip("skipping integration test")
    }

    p := NewPGComparisonTest(t)
    defer p.Close()

    p.ExecuteAndCompare(`CREATE TABLE users (id int, name text)`)
}

func TestCreateTableWithConstraintsComparison(t *testing.T) {
    if testing.Short() {
        t.Skip("skipping integration test")
    }

    p := NewPGComparisonTest(t)
    defer p.Close()

    p.ExecuteAndCompare(`
        CREATE TABLE users (
            id serial PRIMARY KEY,
            name varchar(100) NOT NULL,
            email text UNIQUE
        )
    `)
}
```

**Step 4: Commit**

```bash
git add test/
git commit -m "feat(test): add testcontainers comparison test framework

- PGComparisonTest for comparing against real PostgreSQL
- ExecuteAndCompare for DDL execution and comparison
- pg_class and pg_attribute comparison
- Integration tests with build tag

Co-Authored-By: Claude Opus 4.5 <noreply@anthropic.com>"
```

---

## Summary

This plan covers the foundational implementation phases:

1. **Task 1**: Project initialization
2. **Task 2**: Basic types and OID system
3. **Task 3**: System table structs
4. **Task 4**: Catalog storage with indexing
5. **Task 5**: Parser adapter
6. **Task 6**: CREATE TABLE executor
7. **Task 7**: DROP TABLE executor
8. **Task 8**: Testcontainers comparison framework

Each task follows strict TDD with bite-sized steps. Continue with additional tasks for:
- ALTER TABLE executor
- CREATE INDEX executor
- CREATE VIEW executor
- Expression serialization/deserialization
- Full deparsing implementation

**Plan complete and saved to `docs/plans/2026-01-22-pg-ddl-golang-rewrite.md`. Two execution options:**

**1. Subagent-Driven (this session)** - I dispatch fresh subagent per task, review between tasks, fast iteration

**2. Parallel Session (separate)** - Open new session with executing-plans, batch execution with checkpoints

**Which approach?**
