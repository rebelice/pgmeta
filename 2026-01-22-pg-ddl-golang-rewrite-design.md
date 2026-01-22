# PostgreSQL DDL Layer Golang Rewrite - Design Document

## Overview

This document describes the design for rewriting PostgreSQL's upper layer (DDL parsing, execution, and system catalog management) in Golang. The goal is to create an independent DDL metadata management system that maintains system table structures identical to PostgreSQL.

### Key Requirements

- **Full PG Compatibility**: Syntax, semantics, and system table structures must be exactly the same as PostgreSQL
- **Parser**: `github.com/bytebase/parser/pg` (ANTLR4-based, pure Go)
- **Storage**: In-memory Go structs simulating PostgreSQL system tables
- **Query Interface**: information_schema-style queries
- **Validation**: Testcontainers + comparison testing + PG regression tests
- **Phase 1 Scope**: TABLE, INDEX, VIEW, FUNCTION, TRIGGER, TYPE, DOMAIN, SCHEMA
- **Non-goals**: No DML execution, no transactions, no permission checks, no stored procedure execution

---

## Part 1: Overall Architecture

```
┌─────────────────────────────────────────────────────────────────┐
│                        User Interface                            │
│  (DDL Input / information_schema Queries / System Table Access) │
└─────────────────────────────────────────────────────────────────┘
                                │
                                ▼
┌─────────────────────────────────────────────────────────────────┐
│                         Parser Layer                             │
│              github.com/bytebase/parser/pg                       │
│                    (ANTLR4 Pure Go)                              │
└─────────────────────────────────────────────────────────────────┘
                                │
                                ▼
┌─────────────────────────────────────────────────────────────────┐
│                      DDL Executor Layer                          │
│  ┌─────────────┐ ┌─────────────┐ ┌─────────────┐               │
│  │CreateTable  │ │AlterTable   │ │CreateIndex  │  ...          │
│  │Executor     │ │Executor     │ │Executor     │               │
│  └─────────────┘ └─────────────┘ └─────────────┘               │
│                                                                  │
│  - Strictly follows PG source code behavior                      │
│  - OID allocation, implicit object creation                      │
│  - Dependency tracking                                           │
└─────────────────────────────────────────────────────────────────┘
                                │
                                ▼
┌─────────────────────────────────────────────────────────────────┐
│                      Catalog Layer                               │
│  ┌──────────┐ ┌──────────┐ ┌──────────┐ ┌──────────┐          │
│  │pg_class  │ │pg_attr   │ │pg_type   │ │pg_index  │  ...     │
│  └──────────┘ └──────────┘ └──────────┘ └──────────┘          │
│                                                                  │
│  - In-memory Go structs                                          │
│  - SysCache-style indexing                                       │
│  - Preloaded bootstrap catalog                                   │
└─────────────────────────────────────────────────────────────────┘
                                │
                                ▼
┌─────────────────────────────────────────────────────────────────┐
│                    Query Interface Layer                         │
│  ┌─────────────────────┐ ┌─────────────────────┐               │
│  │ information_schema  │ │ Direct Catalog API  │               │
│  │ Style Queries       │ │                     │               │
│  └─────────────────────┘ └─────────────────────┘               │
└─────────────────────────────────────────────────────────────────┘
```

---

## Part 2: System Table Go Structs

### Basic Types

```go
package catalog

// Oid represents PostgreSQL's Object Identifier
type Oid uint32

const (
    InvalidOid         Oid = 0
    FirstNormalObjectId Oid = 16384  // User objects start here
)

// RelKind represents pg_class.relkind
type RelKind byte

const (
    RelKindRelation       RelKind = 'r' // ordinary table
    RelKindIndex          RelKind = 'i' // index
    RelKindSequence       RelKind = 'S' // sequence
    RelKindToastTable     RelKind = 't' // TOAST table
    RelKindView           RelKind = 'v' // view
    RelKindMaterializedView RelKind = 'm' // materialized view
    RelKindCompositeType  RelKind = 'c' // composite type
    RelKindForeignTable   RelKind = 'f' // foreign table
    RelKindPartitionedTable RelKind = 'p' // partitioned table
    RelKindPartitionedIndex RelKind = 'I' // partitioned index
)

// TypeType represents pg_type.typtype
type TypeType byte

const (
    TypeTypeBase      TypeType = 'b' // base type
    TypeTypeComposite TypeType = 'c' // composite type (row type)
    TypeTypeDomain    TypeType = 'd' // domain
    TypeTypeEnum      TypeType = 'e' // enum type
    TypeTypePseudo    TypeType = 'p' // pseudo type
    TypeTypeRange     TypeType = 'r' // range type
    TypeTypeMultiRange TypeType = 'm' // multirange type
)
```

### Core System Tables

```go
// PgClass represents pg_class - relations/tables catalog
// Reference: src/include/catalog/pg_class.h
type PgClass struct {
    Oid              Oid       // Row identifier
    Relname          string    // Name of the relation
    Relnamespace     Oid       // OID of namespace (pg_namespace)
    Reltype          Oid       // OID of row type (pg_type)
    Reloftype        Oid       // OID of underlying composite type (0 if none)
    Relowner         Oid       // Owner of the relation
    Relam            Oid       // Access method (for indexes)
    Relfilenode      Oid       // Physical storage file (not used here)
    Reltablespace    Oid       // Tablespace
    Relpages         int32     // Size estimate
    Reltuples        float32   // Row count estimate
    Relallvisible    int32     // All-visible pages
    Reltoastrelid    Oid       // OID of TOAST table
    Relhasindex      bool      // Has indexes
    Relisshared      bool      // Shared across databases
    Relpersistence   byte      // 'p'=permanent, 'u'=unlogged, 't'=temporary
    Relkind          RelKind   // Relation kind
    Relnatts         int16     // Number of user columns
    Relchecks        int16     // Number of CHECK constraints
    Relhasrules      bool      // Has rewrite rules
    Relhastriggers   bool      // Has triggers
    Relhassubclass   bool      // Has child tables
    Relrowsecurity   bool      // Row security enabled
    Relforcerowsecurity bool   // Row security forced
    Relispopulated   bool      // Materialized view populated
    Relreplident     byte      // Replica identity
    Relispartition   bool      // Is a partition
    Relrewrite       Oid       // During rewrite, OID of new relation
    Relfrozenxid     uint32    // Frozen XID (not used)
    Relminmxid       uint32    // Min MultiXact ID (not used)
    Relacl           []AclItem // Access privileges
    Reloptions       []string  // Options (WITH clause)
    Relpartbound     string    // Partition bound (nodeToString format)
}

// PgAttribute represents pg_attribute - columns catalog
// Reference: src/include/catalog/pg_attribute.h
type PgAttribute struct {
    Attrelid      Oid      // Table OID
    Attname       string   // Column name
    Atttypid      Oid      // Data type OID
    Attlen        int16    // Type length (-1 for varlena, -2 for cstring)
    Attnum        int16    // Column number (1-based for user columns, negative for system)
    Attcacheoff   int32    // Cached offset (not used)
    Atttypmod     int32    // Type modifier (e.g., varchar(100) → 104)
    Attndims      int16    // Number of array dimensions
    Attbyval      bool     // Passed by value
    Attalign      byte     // Alignment: 'c', 's', 'i', 'd'
    Attstorage    byte     // Storage: 'p'=plain, 'e'=external, 'm'=main, 'x'=extended
    Attcompression byte    // Compression method
    Attnotnull    bool     // NOT NULL constraint
    Atthasdef     bool     // Has default value
    Atthasmissing bool     // Has missing value
    Attidentity   byte     // Identity column: 'a'=always, 'd'=by default, 0=none
    Attgenerated  byte     // Generated column: 's'=stored, 0=none
    Attisdropped  bool     // Column has been dropped (still exists for physical layout)
    Attislocal    bool     // Locally defined (not inherited)
    Attinhcount   int16    // Number of inheritance ancestors
    Attcollation  Oid      // Collation OID
    Attacl        []AclItem // Column privileges
    Attoptions    []string  // Column options
    Attfdwoptions []string  // FDW options
    Attmissingval any       // Missing value for ADD COLUMN
}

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

// PgNamespace represents pg_namespace - schemas
// Reference: src/include/catalog/pg_namespace.h
type PgNamespace struct {
    Oid      Oid       // Namespace OID
    Nspname  string    // Schema name
    Nspowner Oid       // Owner OID
    Nspacl   []AclItem // Access privileges
}

// PgConstraint represents pg_constraint - constraints
// Reference: src/include/catalog/pg_constraint.h
type PgConstraint struct {
    Oid            Oid      // Constraint OID
    Conname        string   // Constraint name
    Connamespace   Oid      // Namespace OID
    Contype        byte     // 'c'=check, 'f'=foreign key, 'p'=primary key, 'u'=unique, 't'=trigger, 'x'=exclusion
    Condeferrable  bool     // Deferrable
    Condeferred    bool     // Initially deferred
    Convalidated   bool     // Has been validated
    Conrelid       Oid      // Table OID (0 for domain constraints)
    Contypid       Oid      // Domain OID (0 for table constraints)
    Conindid       Oid      // Index OID (for PK/UNIQUE/EXCLUSION)
    Conparentid    Oid      // Parent constraint (for partitions)
    Confrelid      Oid      // Referenced table (FK)
    Confupdtype    byte     // FK update action: 'a'=no action, 'r'=restrict, 'c'=cascade, 'n'=set null, 'd'=set default
    Confdeltype    byte     // FK delete action
    Confmatchtype  byte     // FK match type: 'f'=full, 'p'=partial, 's'=simple
    Conislocal     bool     // Locally defined
    Coninhcount    int16    // Inheritance count
    Connoinherit   bool     // Non-inheritable
    Conkey         []int16  // Constrained columns (attnums)
    Confkey        []int16  // Referenced columns (FK)
    Conpfeqop      []Oid    // PK = FK operators
    Conppeqop      []Oid    // PK = PK operators
    Conffeqop      []Oid    // FK = FK operators
    Confdelsetcols []int16  // SET NULL/DEFAULT columns
    Conexclop      []Oid    // Exclusion operators
    Conbin         string   // CHECK expression (nodeToString)
}

// PgIndex represents pg_index - indexes
// Reference: src/include/catalog/pg_index.h
type PgIndex struct {
    Indexrelid      Oid     // Index OID (also in pg_class)
    Indrelid        Oid     // Table OID
    Indnatts        int16   // Total columns in index
    Indnkeyatts     int16   // Key columns (before INCLUDE)
    Indisunique     bool    // Is unique
    Indnullsnotdistinct bool // NULLs not distinct
    Indisprimary    bool    // Is primary key
    Indisexclusion  bool    // Is exclusion constraint
    Indimmediate    bool    // Immediate uniqueness
    Indisclustered  bool    // Is clustered
    Indisvalid      bool    // Index is valid
    Indcheckxmin    bool    // Check xmin for visibility
    Indisready      bool    // Ready for inserts
    Indislive       bool    // Not dropped
    Indisreplident  bool    // Used for replica identity
    Indkey          []int16 // Column numbers (0 for expression)
    Indcollation    []Oid   // Collations
    Indclass        []Oid   // Operator classes
    Indoption       []int16 // Per-column options (ASC/DESC, NULLS FIRST/LAST)
    Indexprs        string  // Expression columns (nodeToString list)
    Indpred         string  // Partial index predicate (nodeToString)
}

// PgDepend represents pg_depend - dependency tracking
// Reference: src/include/catalog/pg_depend.h
type PgDepend struct {
    Classid     Oid  // OID of system table containing dependent object
    Objid       Oid  // OID of dependent object
    Objsubid    int32 // Sub-object ID (e.g., column number)
    Refclassid  Oid  // OID of system table containing referenced object
    Refobjid    Oid  // OID of referenced object
    Refobjsubid int32 // Sub-object ID of referenced
    Deptype     byte  // Dependency type: 'n'=normal, 'a'=auto, 'i'=internal, 'e'=extension, 'p'=pin
}

// PgAttrdef represents pg_attrdef - column defaults
// Reference: src/include/catalog/pg_attrdef.h
type PgAttrdef struct {
    Oid       Oid    // Default OID
    Adrelid   Oid    // Table OID
    Adnum     int16  // Column number
    Adbin     string // Default expression (nodeToString)
}

// PgProc represents pg_proc - functions/procedures
// Reference: src/include/catalog/pg_proc.h
type PgProc struct {
    Oid             Oid      // Function OID
    Proname         string   // Function name
    Pronamespace    Oid      // Namespace OID
    Proowner        Oid      // Owner OID
    Prolang         Oid      // Language OID
    Procost         float32  // Estimated cost
    Prorows         float32  // Estimated rows (for set-returning)
    Provariadic     Oid      // Variadic element type
    Prosupport      Oid      // Support function
    Prokind         byte     // 'f'=function, 'p'=procedure, 'a'=aggregate, 'w'=window
    Prosecdef       bool     // Security definer
    Proleakproof    bool     // Leak-proof
    Proisstrict     bool     // Returns NULL on NULL input
    Proretset       bool     // Returns a set
    Provolatile     byte     // 'i'=immutable, 's'=stable, 'v'=volatile
    Proparallel     byte     // 'r'=restricted, 's'=safe, 'u'=unsafe
    Pronargs        int16    // Number of arguments
    Pronargdefaults int16    // Number of defaults
    Prorettype      Oid      // Return type
    Proargtypes     []Oid    // Argument types (only IN parameters)
    Proallargtypes  []Oid    // All argument types
    Proargmodes     []byte   // Argument modes: 'i'=in, 'o'=out, 'b'=inout, 'v'=variadic, 't'=table
    Proargnames     []string // Argument names
    Proargdefaults  string   // Default expressions (nodeToString list)
    Protrftypes     []Oid    // Transform types
    Prosrc          string   // Source code or filename
    Probin          string   // Path to shared library
    Prosqlbody      string   // SQL body (nodeToString, PG14+)
    Proconfig       []string // Session config
    Proacl          []AclItem // Access privileges
}

// PgTrigger represents pg_trigger - triggers
// Reference: src/include/catalog/pg_trigger.h
type PgTrigger struct {
    Oid           Oid      // Trigger OID
    Tgrelid       Oid      // Table OID
    Tgparentid    Oid      // Parent trigger (for partitions)
    Tgname        string   // Trigger name
    Tgfoid        Oid      // Trigger function
    Tgtype        int16    // Trigger type bitmap
    Tgenabled     byte     // Enabled state: 'O'=origin, 'D'=disabled, 'R'=replica, 'A'=always
    Tgisinternal  bool     // Is internal
    Tgconstrrelid Oid      // Referenced table (constraint trigger)
    Tgconstrindid Oid      // Supporting index
    Tgconstraint  Oid      // Owning constraint
    Tgdeferrable  bool     // Deferrable
    Tginitdeferred bool    // Initially deferred
    Tgnargs       int16    // Number of arguments
    Tgattr        []int16  // Column numbers (for column triggers)
    Tgargs        []byte   // Arguments
    Tgqual        string   // WHEN condition (nodeToString)
    Tgoldtable    string   // OLD TABLE name
    Tgnewtable    string   // NEW TABLE name
}

// PgRewrite represents pg_rewrite - view rewrite rules
// Reference: src/include/catalog/pg_rewrite.h
type PgRewrite struct {
    Oid        Oid    // Rule OID
    Rulename   string // Rule name
    EvClass    Oid    // Table/view OID
    EvType     byte   // Event type: '1'=SELECT, '2'=UPDATE, '3'=INSERT, '4'=DELETE
    EvEnabled  byte   // Enabled state
    IsInstead  bool   // INSTEAD rule
    EvQual     string // Rule qualification (nodeToString)
    EvAction   string // Rule actions (nodeToString list)
}
```

---

## Part 3: Storage and Indexing Design

### SysCache-Style Index Pattern

PostgreSQL uses SysCache for efficient catalog access. We replicate this pattern:

```go
// CatalogIndex defines an index on a catalog table
type CatalogIndex struct {
    Name       string
    Unique     bool
    KeyFunc    func(row any) any  // Extract key from row
}

// CatalogTable is the generic catalog table storage
type CatalogTable[T any] struct {
    rows     []T
    indexes  map[string]*btree.BTreeG[indexEntry[T]]
    oidIndex map[Oid]*T
}

type indexEntry[T any] struct {
    key  any
    row  *T
}

// SysCacheIndex definitions matching PostgreSQL's syscache.h
var (
    // pg_class indexes
    ClassOidIndex     = CatalogIndex{Name: "pg_class_oid_index", Unique: true}
    ClassNameNspIndex = CatalogIndex{Name: "pg_class_relname_nsp_index", Unique: true}

    // pg_attribute indexes
    AttributeRelidAttnumIndex = CatalogIndex{Name: "pg_attribute_relid_attnum_index", Unique: true}
    AttributeRelidAttnameIndex = CatalogIndex{Name: "pg_attribute_relid_attname_index", Unique: true}

    // pg_type indexes
    TypeOidIndex     = CatalogIndex{Name: "pg_type_oid_index", Unique: true}
    TypeNameNspIndex = CatalogIndex{Name: "pg_type_typname_nsp_index", Unique: true}

    // pg_namespace indexes
    NamespaceOidIndex  = CatalogIndex{Name: "pg_namespace_oid_index", Unique: true}
    NamespaceNameIndex = CatalogIndex{Name: "pg_namespace_nspname_index", Unique: true}

    // pg_constraint indexes
    ConstraintOidIndex     = CatalogIndex{Name: "pg_constraint_oid_index", Unique: true}
    ConstraintNameNspIndex = CatalogIndex{Name: "pg_constraint_conname_nsp_index", Unique: false}
    ConstraintRelidIndex   = CatalogIndex{Name: "pg_constraint_conrelid_index", Unique: false}
    ConstraintTypidIndex   = CatalogIndex{Name: "pg_constraint_contypid_index", Unique: false}

    // pg_index indexes
    IndexRelidIndex = CatalogIndex{Name: "pg_index_indexrelid_index", Unique: true}
    IndexIndrelidIndex = CatalogIndex{Name: "pg_index_indrelid_index", Unique: false}

    // pg_depend indexes
    DependDependerIndex  = CatalogIndex{Name: "pg_depend_depender_index", Unique: false}
    DependReferenceIndex = CatalogIndex{Name: "pg_depend_reference_index", Unique: false}
)
```

### Catalog Storage Implementation

```go
// Catalog is the main catalog storage
type Catalog struct {
    // OID allocator
    nextOid Oid

    // System tables
    pgClass      *CatalogTable[PgClass]
    pgAttribute  *CatalogTable[PgAttribute]
    pgType       *CatalogTable[PgType]
    pgNamespace  *CatalogTable[PgNamespace]
    pgConstraint *CatalogTable[PgConstraint]
    pgIndex      *CatalogTable[PgIndex]
    pgDepend     *CatalogTable[PgDepend]
    pgAttrdef    *CatalogTable[PgAttrdef]
    pgProc       *CatalogTable[PgProc]
    pgTrigger    *CatalogTable[PgTrigger]
    pgRewrite    *CatalogTable[PgRewrite]
}

// NewCatalog creates a new catalog with bootstrap data
func NewCatalog() *Catalog {
    c := &Catalog{
        nextOid: FirstNormalObjectId,
    }
    c.initializeTables()
    c.loadBootstrapData()
    return c
}

// AllocateOid allocates a new OID
func (c *Catalog) AllocateOid() Oid {
    oid := c.nextOid
    c.nextOid++
    return oid
}

// Bootstrap data includes:
// - Built-in types (int4, text, bool, etc.)
// - Built-in namespaces (pg_catalog, public, information_schema)
// - Built-in functions (for type I/O)
// - Operator families and classes
```

### Query Methods

```go
// GetRelationByOid looks up a relation by OID
func (c *Catalog) GetRelationByOid(oid Oid) (*PgClass, bool) {
    return c.pgClass.GetByOid(oid)
}

// GetRelationByName looks up a relation by name and namespace
func (c *Catalog) GetRelationByName(namespace Oid, name string) (*PgClass, bool) {
    return c.pgClass.GetByKey(ClassNameNspIndex, nameNspKey{name, namespace})
}

// GetAttributes returns all attributes for a relation
func (c *Catalog) GetAttributes(relid Oid) []*PgAttribute {
    return c.pgAttribute.Scan(func(a *PgAttribute) bool {
        return a.Attrelid == relid && !a.Attisdropped && a.Attnum > 0
    })
}

// GetTypeByOid looks up a type by OID
func (c *Catalog) GetTypeByOid(oid Oid) (*PgType, bool) {
    return c.pgType.GetByOid(oid)
}

// GetDependencies returns all dependencies for an object
func (c *Catalog) GetDependencies(classid, objid Oid) []*PgDepend {
    return c.pgDepend.Scan(func(d *PgDepend) bool {
        return d.Classid == classid && d.Objid == objid
    })
}

// GetDependents returns all objects depending on the given object
func (c *Catalog) GetDependents(classid, objid Oid) []*PgDepend {
    return c.pgDepend.Scan(func(d *PgDepend) bool {
        return d.Refclassid == classid && d.Refobjid == objid
    })
}
```

---

## Part 4: DDL Execution Engine (PG-Compliant)

The DDL executor strictly follows PostgreSQL source code behavior. This section documents the execution flow based on the actual PG implementation.

### CREATE TABLE Execution

Based on `src/backend/commands/tablecmds.c:DefineRelation()`:

```go
// ExecuteCreateTable implements CREATE TABLE
// Reference: DefineRelation() in tablecmds.c
func (e *Executor) ExecuteCreateTable(stmt *ast.CreateTableStmt) error {
    // 1. Resolve namespace (RangeVarGetAndCheckCreationNamespace)
    namespaceOid := e.resolveNamespace(stmt.SchemaName)

    // 2. Check if relation already exists
    if existing, ok := e.catalog.GetRelationByName(namespaceOid, stmt.TableName); ok {
        if stmt.IfNotExists {
            return nil // NOTICE: relation exists, skipping
        }
        return fmt.Errorf("relation %q already exists", stmt.TableName)
    }

    // 3. Allocate OIDs (in this specific order, matching PG)
    // The order matters for OID assignment consistency
    relOid := e.catalog.AllocateOid()    // For pg_class
    typeOid := e.catalog.AllocateOid()   // For row type (pg_type)
    arrayOid := e.catalog.AllocateOid()  // For array type (pg_type)

    // 4. Collect and validate column definitions (MergeAttributes)
    columns, err := e.collectColumnDefinitions(stmt, namespaceOid)
    if err != nil {
        return err
    }

    // 5. Create the row type first (AddNewRelationType)
    // Row type has same name as table, typrelid points to the table
    rowType := &PgType{
        Oid:          typeOid,
        Typname:      stmt.TableName,
        Typnamespace: namespaceOid,
        Typlen:       -1,
        Typtype:      TypeTypeComposite,
        Typcategory:  'C',
        Typrelid:     relOid,  // Points back to pg_class
        Typarray:     arrayOid,
        // ... other fields from BuildRelationType
    }
    e.catalog.InsertType(rowType)

    // 6. Create the array type (TypeCreate for array)
    // Array type name is "_" + table name
    arrayType := &PgType{
        Oid:          arrayOid,
        Typname:      "_" + stmt.TableName,
        Typnamespace: namespaceOid,
        Typlen:       -1,
        Typtype:      TypeTypeBase,
        Typcategory:  'A',
        Typelem:      typeOid,  // Points to row type
        // ... other fields
    }
    e.catalog.InsertType(arrayType)

    // 7. Create the pg_class entry (AddNewRelationTuple)
    rel := &PgClass{
        Oid:          relOid,
        Relname:      stmt.TableName,
        Relnamespace: namespaceOid,
        Reltype:      typeOid,   // Points to row type
        Relkind:      RelKindRelation,
        Relnatts:     int16(len(columns)),
        Relpersistence: e.determinePersistence(stmt),
        // ... other fields
    }
    e.catalog.InsertClass(rel)

    // 8. Add columns (AddNewAttributeTuples)
    for i, col := range columns {
        attr := &PgAttribute{
            Attrelid:   relOid,
            Attname:    col.Name,
            Atttypid:   col.TypeOid,
            Attnum:     int16(i + 1),  // 1-based
            Attnotnull: col.NotNull,
            Atthasdef:  col.Default != nil,
            Atttypmod:  col.TypeMod,
            Attcollation: col.Collation,
            Attislocal: true,
            // ... set other fields based on type
        }
        e.catalog.InsertAttribute(attr)

        // Add dependency on type
        e.recordDependency(PgAttributeOid, attr, PgTypeOid, col.TypeOid, DepNormal)
    }

    // 9. Process column defaults (StoreAttrDefault)
    for i, col := range columns {
        if col.Default != nil {
            attrDef := &PgAttrdef{
                Oid:     e.catalog.AllocateOid(),
                Adrelid: relOid,
                Adnum:   int16(i + 1),
                Adbin:   e.nodeToString(col.Default),
            }
            e.catalog.InsertAttrdef(attrDef)

            // Record dependency
            e.recordDependency(PgAttrdefOid, attrDef.Oid, PgClassOid, relOid, DepAuto)
        }
    }

    // 10. Process constraints (AddRelationNewConstraints)
    for _, constraint := range stmt.Constraints {
        switch constraint.Type {
        case ast.ConstraintPrimaryKey:
            e.createPrimaryKeyConstraint(relOid, constraint)
        case ast.ConstraintUnique:
            e.createUniqueConstraint(relOid, constraint)
        case ast.ConstraintCheck:
            e.createCheckConstraint(relOid, constraint)
        case ast.ConstraintForeignKey:
            e.createForeignKeyConstraint(relOid, constraint)
        }
    }

    // 11. Record dependencies on namespace
    e.recordDependency(PgClassOid, relOid, PgNamespaceOid, namespaceOid, DepNormal)

    // 12. Handle INHERITS (if any)
    if len(stmt.Inherits) > 0 {
        e.processInheritance(relOid, stmt.Inherits)
    }

    return nil
}
```

### ALTER TABLE Execution

Based on `src/backend/commands/tablecmds.c` - Three-phase model:

```go
// ALTER TABLE uses a three-phase execution model:
// Phase 1 (ATPrepCmd): Validate commands and prepare work items
// Phase 2 (ATRewriteCatalogs): Update catalog entries
// Phase 3 (ATRewriteTables): Physical table rewrite (not needed for us)

// AlterTablePass represents the processing pass for a subcommand
type AlterTablePass int

const (
    AT_PASS_UNSET       AlterTablePass = iota
    AT_PASS_DROP        // Drop operations
    AT_PASS_ALTER_TYPE  // Type changes
    AT_PASS_ADD_COL     // Add columns
    AT_PASS_ADD_CONSTR  // Add constraints
    AT_PASS_COL_ATTRS   // Column attributes
    AT_PASS_MISC        // Miscellaneous
)

// AlteredTableInfo tracks work for ATRewriteCatalogs
type AlteredTableInfo struct {
    RelOid       Oid
    RelKind      RelKind
    OldDesc      []*PgAttribute  // Original attributes
    NewDesc      []*PgAttribute  // After modifications
    Constraints  []*NewConstraint
    WorkQueue    []AlterTableCmd
}

func (e *Executor) ExecuteAlterTable(stmt *ast.AlterTableStmt) error {
    // Resolve relation
    relOid, err := e.resolveRelation(stmt.RelationName)
    if err != nil {
        return err
    }

    // Phase 1: ATPrepCmd - validate and prepare
    tabInfo := &AlteredTableInfo{
        RelOid:  relOid,
        OldDesc: e.catalog.GetAttributes(relOid),
    }

    for _, cmd := range stmt.Commands {
        if err := e.atPrepCmd(tabInfo, cmd); err != nil {
            return err
        }
    }

    // Sort work queue by pass (PG does this for correct ordering)
    sort.Slice(tabInfo.WorkQueue, func(i, j int) bool {
        return getPassForCmd(tabInfo.WorkQueue[i]) < getPassForCmd(tabInfo.WorkQueue[j])
    })

    // Phase 2: ATRewriteCatalogs - apply changes
    for _, cmd := range tabInfo.WorkQueue {
        if err := e.atRewriteCatalog(tabInfo, cmd); err != nil {
            return err
        }
    }

    // Phase 3: ATRewriteTables - not needed (no physical storage)

    return nil
}

// Example: ADD COLUMN
func (e *Executor) atExecAddColumn(rel *PgClass, colDef *ast.ColumnDef) error {
    // Get current attribute count
    attrs := e.catalog.GetAllAttributes(rel.Oid)
    maxAttnum := int16(0)
    for _, a := range attrs {
        if a.Attnum > maxAttnum {
            maxAttnum = a.Attnum
        }
    }

    // Create new attribute
    newAttr := &PgAttribute{
        Attrelid:   rel.Oid,
        Attname:    colDef.ColName,
        Atttypid:   e.resolveTypeName(colDef.TypeName),
        Attnum:     maxAttnum + 1,
        Attnotnull: colDef.IsNotNull,
        Atthasdef:  colDef.DefaultExpr != nil,
        Attislocal: true,
        // ... other fields
    }

    e.catalog.InsertAttribute(newAttr)

    // Update pg_class.relnatts
    rel.Relnatts++
    e.catalog.UpdateClass(rel)

    // Handle default value
    if colDef.DefaultExpr != nil {
        e.storeAttrDefault(rel.Oid, newAttr.Attnum, colDef.DefaultExpr)
    }

    return nil
}

// Example: DROP COLUMN
// PostgreSQL doesn't physically remove dropped columns!
func (e *Executor) atExecDropColumn(rel *PgClass, colName string) error {
    attr, ok := e.catalog.GetAttributeByName(rel.Oid, colName)
    if !ok {
        return fmt.Errorf("column %q does not exist", colName)
    }

    // Check dependencies
    deps := e.catalog.GetDependents(PgAttributeOid, attr.Attrelid, attr.Attnum)
    if err := e.checkDropDependencies(deps); err != nil {
        return err
    }

    // Mark as dropped (NOT deleted!)
    // PG keeps the attribute but renames it to a generated name
    attr.Attisdropped = true
    attr.Attname = fmt.Sprintf("........pg.dropped.%d........", attr.Attnum)
    attr.Atttypid = InvalidOid

    e.catalog.UpdateAttribute(attr)

    // Remove default if any
    e.catalog.DeleteAttrdefByColumn(rel.Oid, attr.Attnum)

    // Remove dependencies
    e.removeDependenciesFor(PgAttributeOid, attr.Attrelid, int32(attr.Attnum))

    return nil
}
```

### DROP TABLE Execution

Based on `src/backend/commands/tablecmds.c:RemoveRelations()`:

```go
func (e *Executor) ExecuteDropTable(stmt *ast.DropTableStmt) error {
    for _, tableName := range stmt.Tables {
        // Resolve relation
        relOid, err := e.resolveRelation(tableName)
        if err != nil {
            if stmt.IfExists {
                continue // NOTICE: table does not exist, skipping
            }
            return err
        }

        rel, _ := e.catalog.GetRelationByOid(relOid)

        // Check dependencies (performDeletion)
        if err := e.dropRelationRecursive(rel, stmt.Behavior); err != nil {
            return err
        }
    }
    return nil
}

func (e *Executor) dropRelationRecursive(rel *PgClass, behavior ast.DropBehavior) error {
    // Get all dependents
    deps := e.catalog.GetDependents(PgClassOid, rel.Oid)

    for _, dep := range deps {
        switch dep.Deptype {
        case DepInternal:
            // Internal deps are auto-dropped (e.g., row type, array type)
            e.dropObjectByClassOid(dep.Classid, dep.Objid)

        case DepAuto:
            // Auto deps are auto-dropped (e.g., indexes, triggers)
            e.dropObjectByClassOid(dep.Classid, dep.Objid)

        case DepNormal:
            if behavior == ast.DropCascade {
                // Cascade: drop dependent too
                e.dropObjectByClassOid(dep.Classid, dep.Objid)
            } else {
                // Restrict: error
                return fmt.Errorf("cannot drop %s because other objects depend on it",
                    rel.Relname)
            }
        }
    }

    // Delete all attributes
    e.catalog.DeleteAttributesByRelid(rel.Oid)

    // Delete all constraints
    e.catalog.DeleteConstraintsByRelid(rel.Oid)

    // Delete from pg_depend (both as dependent and referenced)
    e.catalog.DeleteDependByObject(PgClassOid, rel.Oid)
    e.catalog.DeleteDependByReference(PgClassOid, rel.Oid)

    // Delete row type
    if rel.Reltype != InvalidOid {
        e.catalog.DeleteType(rel.Reltype)
    }

    // Delete the relation itself
    e.catalog.DeleteClass(rel.Oid)

    return nil
}
```

### CREATE INDEX Execution

```go
func (e *Executor) ExecuteCreateIndex(stmt *ast.CreateIndexStmt) error {
    // 1. Resolve table
    relOid, err := e.resolveRelation(stmt.TableName)
    if err != nil {
        return err
    }
    rel, _ := e.catalog.GetRelationByOid(relOid)

    // 2. Generate index name if not provided
    indexName := stmt.IndexName
    if indexName == "" {
        indexName = e.generateIndexName(rel.Relname, stmt.Columns)
    }

    // 3. Allocate OIDs
    indexOid := e.catalog.AllocateOid()

    // 4. Create pg_class entry for index
    indexRel := &PgClass{
        Oid:          indexOid,
        Relname:      indexName,
        Relnamespace: rel.Relnamespace,
        Relkind:      RelKindIndex,
        Relam:        e.resolveAccessMethod(stmt.AccessMethod),
        // ...
    }
    e.catalog.InsertClass(indexRel)

    // 5. Create pg_index entry
    indKey := make([]int16, len(stmt.Columns))
    for i, col := range stmt.Columns {
        if col.Expr != nil {
            indKey[i] = 0  // Expression column
        } else {
            attr, _ := e.catalog.GetAttributeByName(relOid, col.Name)
            indKey[i] = attr.Attnum
        }
    }

    pgIndex := &PgIndex{
        Indexrelid:  indexOid,
        Indrelid:    relOid,
        Indnatts:    int16(len(stmt.Columns)),
        Indnkeyatts: int16(len(stmt.Columns) - len(stmt.Include)),
        Indisunique: stmt.Unique,
        Indisprimary: false,
        Indkey:      indKey,
        Indexprs:    e.serializeExpressions(stmt),
        Indpred:     e.serializePredicate(stmt.Where),
    }
    e.catalog.InsertIndex(pgIndex)

    // 6. Update pg_class.relhasindex
    rel.Relhasindex = true
    e.catalog.UpdateClass(rel)

    // 7. Record dependencies
    e.recordDependency(PgClassOid, indexOid, PgClassOid, relOid, DepAuto)

    return nil
}
```

### CREATE VIEW Execution

```go
func (e *Executor) ExecuteCreateView(stmt *ast.CreateViewStmt) error {
    namespaceOid := e.resolveNamespace(stmt.SchemaName)

    // Allocate OIDs
    viewOid := e.catalog.AllocateOid()
    typeOid := e.catalog.AllocateOid()
    arrayOid := e.catalog.AllocateOid()
    ruleOid := e.catalog.AllocateOid()

    // Create row type
    rowType := &PgType{
        Oid:          typeOid,
        Typname:      stmt.ViewName,
        Typnamespace: namespaceOid,
        Typtype:      TypeTypeComposite,
        Typrelid:     viewOid,
        Typarray:     arrayOid,
    }
    e.catalog.InsertType(rowType)

    // Create array type
    arrayType := &PgType{
        Oid:          arrayOid,
        Typname:      "_" + stmt.ViewName,
        Typnamespace: namespaceOid,
        Typtype:      TypeTypeBase,
        Typcategory:  'A',
        Typelem:      typeOid,
    }
    e.catalog.InsertType(arrayType)

    // Create pg_class entry
    view := &PgClass{
        Oid:          viewOid,
        Relname:      stmt.ViewName,
        Relnamespace: namespaceOid,
        Reltype:      typeOid,
        Relkind:      RelKindView,
        Relhasrules:  true,
    }
    e.catalog.InsertClass(view)

    // Add columns from SELECT list
    columns := e.analyzeSelectColumns(stmt.Query)
    for i, col := range columns {
        attr := &PgAttribute{
            Attrelid: viewOid,
            Attname:  col.Name,
            Atttypid: col.TypeOid,
            Attnum:   int16(i + 1),
        }
        e.catalog.InsertAttribute(attr)
    }

    // Create _RETURN rule (pg_rewrite)
    rule := &PgRewrite{
        Oid:       ruleOid,
        Rulename:  "_RETURN",
        EvClass:   viewOid,
        EvType:    '1',  // SELECT
        IsInstead: true,
        EvAction:  e.nodeToString(stmt.Query),
    }
    e.catalog.InsertRewrite(rule)

    // Record dependencies
    e.recordViewDependencies(viewOid, stmt.Query)

    return nil
}
```

---

## Part 5: Expression Processing (Complete PG Algorithm)

### Expression Serialization (nodeToString)

Based on `src/backend/nodes/outfuncs.c`:

```go
// nodeToString serializes a parse tree to S-expression format
// This matches PostgreSQL's nodeToString() exactly
func (s *Serializer) nodeToString(node Node) string {
    var buf strings.Builder
    s.outNode(&buf, node)
    return buf.String()
}

func (s *Serializer) outNode(buf *strings.Builder, node Node) {
    if node == nil {
        buf.WriteString("<>")
        return
    }

    switch n := node.(type) {
    case *Const:
        s.outConst(buf, n)
    case *Var:
        s.outVar(buf, n)
    case *OpExpr:
        s.outOpExpr(buf, n)
    case *FuncExpr:
        s.outFuncExpr(buf, n)
    case *BoolExpr:
        s.outBoolExpr(buf, n)
    case *ColumnRef:
        s.outColumnRef(buf, n)
    // ... handle all node types
    }
}

func (s *Serializer) outConst(buf *strings.Builder, c *Const) {
    buf.WriteString("{CONST ")
    buf.WriteString(fmt.Sprintf(":consttype %d ", c.Consttype))
    buf.WriteString(fmt.Sprintf(":consttypmod %d ", c.Consttypmod))
    buf.WriteString(fmt.Sprintf(":constcollid %d ", c.Constcollid))
    buf.WriteString(fmt.Sprintf(":constlen %d ", c.Constlen))
    buf.WriteString(fmt.Sprintf(":constbyval %v ", c.Constbyval))
    buf.WriteString(fmt.Sprintf(":constisnull %v ", c.Constisnull))
    if !c.Constisnull {
        buf.WriteString(fmt.Sprintf(":constvalue %s ", s.datumToString(c.Constvalue, c.Consttype)))
    }
    buf.WriteString("}")
}

func (s *Serializer) outOpExpr(buf *strings.Builder, op *OpExpr) {
    buf.WriteString("{OPEXPR ")
    buf.WriteString(fmt.Sprintf(":opno %d ", op.Opno))
    buf.WriteString(fmt.Sprintf(":opfuncid %d ", op.Opfuncid))
    buf.WriteString(fmt.Sprintf(":opresulttype %d ", op.Opresulttype))
    buf.WriteString(fmt.Sprintf(":opretset %v ", op.Opretset))
    buf.WriteString(fmt.Sprintf(":opcollid %d ", op.Opcollid))
    buf.WriteString(fmt.Sprintf(":inputcollid %d ", op.Inputcollid))
    buf.WriteString(":args ")
    s.outNodeList(buf, op.Args)
    buf.WriteString("}")
}
```

### Expression Deserialization (stringToNode)

Based on `src/backend/nodes/readfuncs.c`:

```go
// stringToNode parses S-expression format back to parse tree
func (p *Parser) stringToNode(str string) (Node, error) {
    p.input = str
    p.pos = 0
    return p.readNode()
}

func (p *Parser) readNode() (Node, error) {
    p.skipWhitespace()

    if p.peek() == '<' && p.peekAt(1) == '>' {
        p.advance(2)
        return nil, nil
    }

    if p.peek() != '{' {
        return nil, fmt.Errorf("expected '{' at position %d", p.pos)
    }
    p.advance(1)

    nodeType := p.readToken()

    switch nodeType {
    case "CONST":
        return p.readConst()
    case "VAR":
        return p.readVar()
    case "OPEXPR":
        return p.readOpExpr()
    case "FUNCEXPR":
        return p.readFuncExpr()
    case "BOOLEXPR":
        return p.readBoolExpr()
    // ... handle all node types
    default:
        return nil, fmt.Errorf("unknown node type: %s", nodeType)
    }
}

func (p *Parser) readConst() (*Const, error) {
    c := &Const{}

    for p.peek() != '}' {
        field := p.readToken()
        switch field {
        case ":consttype":
            c.Consttype = Oid(p.readInt())
        case ":consttypmod":
            c.Consttypmod = int32(p.readInt())
        case ":constcollid":
            c.Constcollid = Oid(p.readInt())
        case ":constlen":
            c.Constlen = int16(p.readInt())
        case ":constbyval":
            c.Constbyval = p.readBool()
        case ":constisnull":
            c.Constisnull = p.readBool()
        case ":constvalue":
            c.Constvalue = p.readDatum(c.Consttype)
        }
    }

    p.expect('}')
    return c, nil
}
```

### Expression Deparsing (ruleutils.c)

Based on `src/backend/utils/adt/ruleutils.c` (13,743 lines):

```go
// DeparseContext holds state for deparsing expressions
type DeparseContext struct {
    catalog     *Catalog
    buf         strings.Builder
    namespaces  []*NamespaceContext
    prettyFlags int
    indentLevel int
    varPrefix   bool
    wrapColumn  int
}

const (
    PRETTYINDENT_STD = 8
    PRETTYFLAG_PAREN = 0x0001
    PRETTYFLAG_INDENT = 0x0002
)

// getRuleExpr is the main entry point for expression deparsing
// Reference: get_rule_expr() in ruleutils.c
func (ctx *DeparseContext) getRuleExpr(node Node, showimplicit bool) {
    if node == nil {
        return
    }

    switch n := node.(type) {
    case *Var:
        ctx.getVariable(n, 0, showimplicit)

    case *Const:
        ctx.getConstExpr(n, SHOWTYPE_AUTO)

    case *Param:
        ctx.buf.WriteString(fmt.Sprintf("$%d", n.Paramid))

    case *OpExpr:
        ctx.getOperExpr(n, showimplicit)

    case *FuncExpr:
        ctx.getFuncExpr(n, showimplicit)

    case *BoolExpr:
        ctx.getBoolExpr(n, showimplicit)

    case *NullTest:
        ctx.getNullTest(n, showimplicit)

    case *CoalesceExpr:
        ctx.getCoalesceExpr(n, showimplicit)

    case *CaseExpr:
        ctx.getCaseExpr(n, showimplicit)

    case *SubLink:
        ctx.getSublink(n, showimplicit)

    case *CoerceViaIO:
        ctx.getCoercion(n, showimplicit)

    case *ArrayExpr:
        ctx.getArrayExpr(n, showimplicit)

    case *RowExpr:
        ctx.getRowExpr(n, showimplicit)

    // ... handle all expression types
    }
}
```

### Operator Expression Deparsing

```go
func (ctx *DeparseContext) getOperExpr(op *OpExpr, showimplicit bool) {
    opName := ctx.getOpName(op.Opno)

    if len(op.Args) == 2 {
        // Binary operator
        leftArg := op.Args[0]
        rightArg := op.Args[1]

        // Determine if we need parentheses around left argument
        if !ctx.isSimpleNode(leftArg, op, 0) {
            ctx.buf.WriteString("(")
            ctx.getRuleExpr(leftArg, showimplicit)
            ctx.buf.WriteString(")")
        } else {
            ctx.getRuleExpr(leftArg, showimplicit)
        }

        ctx.buf.WriteString(" ")
        ctx.buf.WriteString(opName)
        ctx.buf.WriteString(" ")

        // Determine if we need parentheses around right argument
        if !ctx.isSimpleNode(rightArg, op, 1) {
            ctx.buf.WriteString("(")
            ctx.getRuleExpr(rightArg, showimplicit)
            ctx.buf.WriteString(")")
        } else {
            ctx.getRuleExpr(rightArg, showimplicit)
        }
    } else if len(op.Args) == 1 {
        // Unary operator
        ctx.buf.WriteString(opName)
        arg := op.Args[0]
        if !ctx.isSimpleNode(arg, op, 0) {
            ctx.buf.WriteString("(")
            ctx.getRuleExpr(arg, showimplicit)
            ctx.buf.WriteString(")")
        } else {
            ctx.buf.WriteString(" ")
            ctx.getRuleExpr(arg, showimplicit)
        }
    }
}
```

### Parenthesization Rules (isSimpleNode)

Based on `isSimpleNode()` in ruleutils.c:

```go
// isSimpleNode determines if parentheses are needed around a subexpression
// This implements PostgreSQL's operator precedence rules exactly
//
// PostgreSQL operator precedence (lowest to highest):
// 1. OR
// 2. AND
// 3. NOT
// 4. Comparison operators (=, <>, <, <=, >, >=)
// 5. IS, ISNULL, NOTNULL, LIKE, ILIKE, SIMILAR, BETWEEN, IN
// 6. Arithmetic: +, - (binary)
// 7. Arithmetic: *, /, %
// 8. Arithmetic: ^ (exponentiation)
// 9. Unary operators (-, +)
// 10. COLLATE
// 11. Array subscript []
// 12. Type cast ::
func (ctx *DeparseContext) isSimpleNode(node Node, parentNode Node, argPos int) bool {
    if node == nil {
        return true
    }

    switch n := node.(type) {
    case *Var, *Const, *Param, *ColumnRef:
        // Leaf nodes never need parens
        return true

    case *FuncExpr:
        // Function calls never need parens
        return true

    case *OpExpr:
        // Check operator precedence
        return ctx.checkOpPrecedence(n, parentNode, argPos)

    case *BoolExpr:
        // Boolean expressions may need parens
        return ctx.checkBoolPrecedence(n, parentNode)

    case *SubLink:
        // Subqueries always have parens
        return true

    case *CoerceViaIO, *RelabelType:
        // Type casts: depends on parent
        innerNode := ctx.getCoercionInner(n)
        return ctx.isSimpleNode(innerNode, parentNode, argPos)

    default:
        // When in doubt, use parens
        return false
    }
}

// checkOpPrecedence checks if child operator needs parens inside parent
func (ctx *DeparseContext) checkOpPrecedence(child *OpExpr, parent Node, argPos int) bool {
    parentOp, ok := parent.(*OpExpr)
    if !ok {
        return true  // Parent is not an operator, no parens needed
    }

    childPrec := ctx.getOpPrecedence(child.Opno)
    parentPrec := ctx.getOpPrecedence(parentOp.Opno)

    // Higher precedence child doesn't need parens
    if childPrec > parentPrec {
        return true
    }

    // Lower precedence child needs parens
    if childPrec < parentPrec {
        return false
    }

    // Same precedence: check associativity
    // Most operators are left-associative
    // argPos 0 = left child, argPos 1 = right child

    if ctx.isLeftAssociative(child.Opno) {
        // For left-associative: left child is simple, right child needs parens
        return argPos == 0
    }

    // For right-associative (e.g., ^): right child is simple, left needs parens
    return argPos == 1
}

// Operator precedence levels
const (
    PREC_OR          = 1
    PREC_AND         = 2
    PREC_NOT         = 3
    PREC_COMPARISON  = 4
    PREC_IS_LIKE     = 5
    PREC_PLUS_MINUS  = 6
    PREC_MUL_DIV     = 7
    PREC_EXPONENT    = 8
    PREC_UNARY       = 9
    PREC_COLLATE     = 10
    PREC_SUBSCRIPT   = 11
    PREC_CAST        = 12
)

func (ctx *DeparseContext) getOpPrecedence(opno Oid) int {
    opName := ctx.getOpName(opno)

    switch opName {
    case "+", "-":
        return PREC_PLUS_MINUS
    case "*", "/", "%":
        return PREC_MUL_DIV
    case "^":
        return PREC_EXPONENT
    case "=", "<>", "!=", "<", "<=", ">", ">=":
        return PREC_COMPARISON
    case "~~", "~~*", "!~~", "!~~*":  // LIKE, ILIKE
        return PREC_IS_LIKE
    default:
        // Unknown operators get lowest precedence (safest)
        return PREC_OR
    }
}

func (ctx *DeparseContext) isLeftAssociative(opno Oid) bool {
    opName := ctx.getOpName(opno)

    // Only ^ (exponentiation) is right-associative in PostgreSQL
    return opName != "^"
}
```

### Constant Formatting

Based on `get_const_expr()` in ruleutils.c:

```go
const (
    SHOWTYPE_AUTO    = 0  // Show type only when necessary
    SHOWTYPE_ALWAYS  = 1  // Always show type
    SHOWTYPE_NEVER   = 2  // Never show type
)

func (ctx *DeparseContext) getConstExpr(c *Const, showtype int) {
    if c.Constisnull {
        // NULL handling
        if showtype == SHOWTYPE_ALWAYS {
            ctx.buf.WriteString("NULL::")
            ctx.buf.WriteString(ctx.formatTypeName(c.Consttype, c.Consttypmod))
        } else {
            ctx.buf.WriteString("NULL")
        }
        return
    }

    typ, _ := ctx.catalog.GetTypeByOid(c.Consttype)

    switch c.Consttype {
    case INT4OID:
        val := c.Constvalue.(int32)
        if val < 0 {
            // Negative numbers need special handling to avoid "- 5" vs "-5"
            ctx.buf.WriteString(fmt.Sprintf("'%d'::integer", val))
        } else {
            ctx.buf.WriteString(fmt.Sprintf("%d", val))
        }

    case INT8OID:
        val := c.Constvalue.(int64)
        // int8 always needs explicit cast
        ctx.buf.WriteString(fmt.Sprintf("'%d'::bigint", val))

    case FLOAT4OID:
        val := c.Constvalue.(float32)
        ctx.buf.WriteString(fmt.Sprintf("'%g'::real", val))

    case FLOAT8OID:
        val := c.Constvalue.(float64)
        // Check for special values
        if math.IsInf(val, 1) {
            ctx.buf.WriteString("'Infinity'::double precision")
        } else if math.IsInf(val, -1) {
            ctx.buf.WriteString("'-Infinity'::double precision")
        } else if math.IsNaN(val) {
            ctx.buf.WriteString("'NaN'::double precision")
        } else {
            ctx.buf.WriteString(fmt.Sprintf("'%g'::double precision", val))
        }

    case NUMERICOID:
        val := c.Constvalue.(string)  // NUMERIC stored as string
        ctx.buf.WriteString(val)
        if showtype != SHOWTYPE_NEVER {
            ctx.buf.WriteString("::numeric")
        }

    case BOOLOID:
        if c.Constvalue.(bool) {
            ctx.buf.WriteString("true")
        } else {
            ctx.buf.WriteString("false")
        }

    case TEXTOID, VARCHAROID, BPCHAROID:
        val := c.Constvalue.(string)
        ctx.buf.WriteString(ctx.quoteLiteral(val))
        if showtype == SHOWTYPE_ALWAYS {
            ctx.buf.WriteString("::")
            ctx.buf.WriteString(ctx.formatTypeName(c.Consttype, c.Consttypmod))
        }

    case DATEOID:
        ctx.buf.WriteString("'")
        ctx.buf.WriteString(c.Constvalue.(string))
        ctx.buf.WriteString("'::date")

    case TIMESTAMPOID:
        ctx.buf.WriteString("'")
        ctx.buf.WriteString(c.Constvalue.(string))
        ctx.buf.WriteString("'::timestamp without time zone")

    case TIMESTAMPTZOID:
        ctx.buf.WriteString("'")
        ctx.buf.WriteString(c.Constvalue.(string))
        ctx.buf.WriteString("'::timestamp with time zone")

    default:
        // For other types, use standard format
        ctx.buf.WriteString(ctx.quoteLiteral(fmt.Sprintf("%v", c.Constvalue)))
        ctx.buf.WriteString("::")
        ctx.buf.WriteString(ctx.formatTypeName(c.Consttype, c.Consttypmod))
    }

    // Handle COLLATE if needed
    if c.Constcollid != 0 && c.Constcollid != DEFAULT_COLLATION_OID {
        ctx.buf.WriteString(" COLLATE ")
        ctx.buf.WriteString(ctx.getCollationName(c.Constcollid))
    }
}

func (ctx *DeparseContext) quoteLiteral(s string) string {
    // PostgreSQL E'' quoting rules
    needsEscape := false
    for _, c := range s {
        if c == '\'' || c == '\\' || c < 32 {
            needsEscape = true
            break
        }
    }

    var buf strings.Builder
    if needsEscape {
        buf.WriteString("E'")
    } else {
        buf.WriteString("'")
    }

    for _, c := range s {
        switch c {
        case '\'':
            buf.WriteString("''")
        case '\\':
            if needsEscape {
                buf.WriteString("\\\\")
            } else {
                buf.WriteRune(c)
            }
        case '\n':
            buf.WriteString("\\n")
        case '\r':
            buf.WriteString("\\r")
        case '\t':
            buf.WriteString("\\t")
        default:
            if c < 32 {
                buf.WriteString(fmt.Sprintf("\\x%02x", c))
            } else {
                buf.WriteRune(c)
            }
        }
    }

    buf.WriteString("'")
    return buf.String()
}
```

### Identifier Quoting

Based on `quote_identifier()` in ruleutils.c:

```go
// quoteIdentifier adds double quotes if needed
// Reference: quote_identifier() in ruleutils.c
func (ctx *DeparseContext) quoteIdentifier(ident string) string {
    // Check if quoting is needed
    if ctx.needsQuoting(ident) {
        return ctx.doQuoteIdentifier(ident)
    }
    return ident
}

func (ctx *DeparseContext) needsQuoting(ident string) bool {
    if len(ident) == 0 {
        return true
    }

    // First character must be letter or underscore
    first := rune(ident[0])
    if !((first >= 'a' && first <= 'z') || first == '_') {
        return true
    }

    // Rest must be letters, digits, or underscore
    for _, c := range ident[1:] {
        if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_') {
            return true
        }
    }

    // Check if it's a reserved keyword
    if ctx.isReservedKeyword(ident) {
        return true
    }

    return false
}

func (ctx *DeparseContext) doQuoteIdentifier(ident string) string {
    var buf strings.Builder
    buf.WriteString("\"")

    for _, c := range ident {
        if c == '"' {
            buf.WriteString("\"\"")  // Double the quote
        } else {
            buf.WriteRune(c)
        }
    }

    buf.WriteString("\"")
    return buf.String()
}

// PostgreSQL reserved keywords that require quoting
var reservedKeywords = map[string]bool{
    "all": true, "analyse": true, "analyze": true, "and": true, "any": true,
    "array": true, "as": true, "asc": true, "asymmetric": true, "authorization": true,
    "binary": true, "both": true, "case": true, "cast": true, "check": true,
    "collate": true, "collation": true, "column": true, "concurrently": true,
    "constraint": true, "create": true, "cross": true, "current_catalog": true,
    "current_date": true, "current_role": true, "current_schema": true,
    "current_time": true, "current_timestamp": true, "current_user": true,
    "default": true, "deferrable": true, "desc": true, "distinct": true, "do": true,
    "else": true, "end": true, "except": true, "false": true, "fetch": true,
    "for": true, "foreign": true, "freeze": true, "from": true, "full": true,
    "grant": true, "group": true, "having": true, "ilike": true, "in": true,
    "initially": true, "inner": true, "intersect": true, "into": true, "is": true,
    "isnull": true, "join": true, "lateral": true, "leading": true, "left": true,
    "like": true, "limit": true, "localtime": true, "localtimestamp": true,
    "natural": true, "not": true, "notnull": true, "null": true, "offset": true,
    "on": true, "only": true, "or": true, "order": true, "outer": true,
    "overlaps": true, "placing": true, "primary": true, "references": true,
    "returning": true, "right": true, "select": true, "session_user": true,
    "similar": true, "some": true, "symmetric": true, "table": true, "tablesample": true,
    "then": true, "to": true, "trailing": true, "true": true, "union": true,
    "unique": true, "user": true, "using": true, "variadic": true, "verbose": true,
    "when": true, "where": true, "window": true, "with": true,
}

func (ctx *DeparseContext) isReservedKeyword(ident string) bool {
    return reservedKeywords[strings.ToLower(ident)]
}
```

### Type Formatting

Based on `format_type_with_typemod()` in ruleutils.c:

```go
// formatTypeName formats a type with its typemod
// Reference: format_type_with_typemod() in format_type.c
func (ctx *DeparseContext) formatTypeName(typeOid Oid, typmod int32) string {
    typ, ok := ctx.catalog.GetTypeByOid(typeOid)
    if !ok {
        return fmt.Sprintf("unknown_type_%d", typeOid)
    }

    // Handle array types
    if typ.Typelem != 0 && typ.Typcategory == 'A' {
        elemType, _ := ctx.catalog.GetTypeByOid(typ.Typelem)
        return ctx.formatTypeName(typ.Typelem, typmod) + "[]"
    }

    // Use schema-qualified name if not in pg_catalog
    var baseName string
    ns, _ := ctx.catalog.GetNamespaceByOid(typ.Typnamespace)
    if ns.Nspname == "pg_catalog" {
        baseName = typ.Typname
    } else {
        baseName = ctx.quoteIdentifier(ns.Nspname) + "." + ctx.quoteIdentifier(typ.Typname)
    }

    // Handle typemod for specific types
    switch typeOid {
    case VARCHAROID:
        if typmod > 0 {
            // typmod = max_len + VARHDRSZ (4)
            return fmt.Sprintf("character varying(%d)", typmod-4)
        }
        return "character varying"

    case BPCHAROID:
        if typmod > 0 {
            return fmt.Sprintf("character(%d)", typmod-4)
        }
        return "character"

    case NUMERICOID:
        if typmod >= 0 {
            // typmod encodes precision and scale
            precision := ((typmod - 4) >> 16) & 0xFFFF
            scale := (typmod - 4) & 0xFFFF
            if scale == 0 {
                return fmt.Sprintf("numeric(%d)", precision)
            }
            return fmt.Sprintf("numeric(%d,%d)", precision, scale)
        }
        return "numeric"

    case BITOID:
        if typmod > 0 {
            return fmt.Sprintf("bit(%d)", typmod)
        }
        return "bit"

    case VARBITOID:
        if typmod > 0 {
            return fmt.Sprintf("bit varying(%d)", typmod)
        }
        return "bit varying"

    case TIMESTAMPOID:
        if typmod >= 0 {
            return fmt.Sprintf("timestamp(%d) without time zone", typmod)
        }
        return "timestamp without time zone"

    case TIMESTAMPTZOID:
        if typmod >= 0 {
            return fmt.Sprintf("timestamp(%d) with time zone", typmod)
        }
        return "timestamp with time zone"

    case TIMEOID:
        if typmod >= 0 {
            return fmt.Sprintf("time(%d) without time zone", typmod)
        }
        return "time without time zone"

    case TIMETZOID:
        if typmod >= 0 {
            return fmt.Sprintf("time(%d) with time zone", typmod)
        }
        return "time with time zone"

    case INTERVALOID:
        return ctx.formatIntervalType(typmod)

    default:
        return baseName
    }
}

func (ctx *DeparseContext) formatIntervalType(typmod int32) string {
    if typmod < 0 {
        return "interval"
    }

    // Interval typmod encodes fields and precision
    // INTERVAL_FULL_RANGE = 0x7FFF
    // Fields: YEAR, MONTH, DAY, HOUR, MINUTE, SECOND

    precision := typmod & 0xFFFF
    fields := (typmod >> 16) & 0xFFFF

    var fieldsStr string
    switch fields {
    case 0x7FFF:
        fieldsStr = ""
    case 1 << 0:
        fieldsStr = " YEAR"
    case 1 << 1:
        fieldsStr = " MONTH"
    case (1 << 0) | (1 << 1):
        fieldsStr = " YEAR TO MONTH"
    case 1 << 2:
        fieldsStr = " DAY"
    case 1 << 3:
        fieldsStr = " HOUR"
    case (1 << 2) | (1 << 3):
        fieldsStr = " DAY TO HOUR"
    case 1 << 4:
        fieldsStr = " MINUTE"
    case (1 << 2) | (1 << 3) | (1 << 4):
        fieldsStr = " DAY TO MINUTE"
    case (1 << 3) | (1 << 4):
        fieldsStr = " HOUR TO MINUTE"
    case 1 << 5:
        fieldsStr = " SECOND"
    case (1 << 2) | (1 << 3) | (1 << 4) | (1 << 5):
        fieldsStr = " DAY TO SECOND"
    case (1 << 3) | (1 << 4) | (1 << 5):
        fieldsStr = " HOUR TO SECOND"
    case (1 << 4) | (1 << 5):
        fieldsStr = " MINUTE TO SECOND"
    default:
        fieldsStr = ""
    }

    if precision != 0xFFFF && precision >= 0 {
        return fmt.Sprintf("interval%s(%d)", fieldsStr, precision)
    }
    return "interval" + fieldsStr
}
```

### View Definition Reconstruction

Based on `pg_get_viewdef()` and related functions in ruleutils.c:

```go
// getViewDef reconstructs the view definition SQL
// Reference: pg_get_viewdef_worker() in ruleutils.c
func (ctx *DeparseContext) getViewDef(viewOid Oid) (string, error) {
    // Get the _RETURN rule
    rule, ok := ctx.catalog.GetRewriteByName(viewOid, "_RETURN")
    if !ok {
        return "", fmt.Errorf("view has no _RETURN rule")
    }

    // Parse the stored query
    query, err := stringToNode(rule.EvAction)
    if err != nil {
        return "", err
    }

    // Reconstruct the SELECT statement
    ctx.buf.Reset()
    ctx.getSelectQuery(query.(*Query), nil)

    return ctx.buf.String(), nil
}

// getSelectQuery reconstructs a SELECT statement
func (ctx *DeparseContext) getSelectQuery(query *Query, resultDesc []ResultDesc) {
    // Handle WITH clause (CTEs)
    if len(query.CTEList) > 0 {
        ctx.buf.WriteString("WITH ")
        if query.CTERecursive {
            ctx.buf.WriteString("RECURSIVE ")
        }
        for i, cte := range query.CTEList {
            if i > 0 {
                ctx.buf.WriteString(", ")
            }
            ctx.getCTEDef(cte)
        }
        ctx.buf.WriteString(" ")
    }

    // SELECT clause
    ctx.buf.WriteString("SELECT ")

    if query.Distinct {
        ctx.buf.WriteString("DISTINCT ")
        if len(query.DistinctClause) > 0 {
            ctx.buf.WriteString("ON (")
            ctx.getDistinctOn(query.DistinctClause)
            ctx.buf.WriteString(") ")
        }
    }

    // Target list
    ctx.getTargetList(query.TargetList, resultDesc)

    // FROM clause
    if len(query.FromClause) > 0 {
        ctx.buf.WriteString(" FROM ")
        ctx.getFromClause(query.FromClause)
    }

    // WHERE clause
    if query.WhereClause != nil {
        ctx.buf.WriteString(" WHERE ")
        ctx.getRuleExpr(query.WhereClause, true)
    }

    // GROUP BY clause
    if len(query.GroupClause) > 0 {
        ctx.buf.WriteString(" GROUP BY ")
        ctx.getGroupBy(query.GroupClause)
    }

    // HAVING clause
    if query.HavingClause != nil {
        ctx.buf.WriteString(" HAVING ")
        ctx.getRuleExpr(query.HavingClause, true)
    }

    // WINDOW clause
    if len(query.WindowClause) > 0 {
        ctx.buf.WriteString(" WINDOW ")
        ctx.getWindowClause(query.WindowClause)
    }

    // ORDER BY clause
    if len(query.SortClause) > 0 {
        ctx.buf.WriteString(" ORDER BY ")
        ctx.getOrderBy(query.SortClause)
    }

    // LIMIT clause
    if query.LimitCount != nil {
        ctx.buf.WriteString(" LIMIT ")
        ctx.getRuleExpr(query.LimitCount, true)
    }

    // OFFSET clause
    if query.LimitOffset != nil {
        ctx.buf.WriteString(" OFFSET ")
        ctx.getRuleExpr(query.LimitOffset, true)
    }

    // FOR UPDATE/SHARE
    if len(query.RowMarks) > 0 {
        ctx.getForUpdateClause(query.RowMarks)
    }
}

func (ctx *DeparseContext) getTargetList(targets []*TargetEntry, resultDesc []ResultDesc) {
    for i, te := range targets {
        if i > 0 {
            ctx.buf.WriteString(", ")
        }

        // Get the expression
        ctx.getRuleExpr(te.Expr, true)

        // Add alias if different from expression or if specified
        if te.Resname != "" {
            exprStr := ctx.getExprAsString(te.Expr)
            if te.Resname != exprStr {
                ctx.buf.WriteString(" AS ")
                ctx.buf.WriteString(ctx.quoteIdentifier(te.Resname))
            }
        }
    }
}

func (ctx *DeparseContext) getFromClause(fromList []Node) {
    for i, from := range fromList {
        if i > 0 {
            ctx.buf.WriteString(", ")
        }
        ctx.getFromItem(from)
    }
}

func (ctx *DeparseContext) getFromItem(node Node) {
    switch n := node.(type) {
    case *RangeTblRef:
        // Simple table reference
        rte := ctx.getRangeTableEntry(n.Rtindex)
        ctx.getTableName(rte)
        if rte.Alias != nil {
            ctx.buf.WriteString(" ")
            ctx.buf.WriteString(ctx.quoteIdentifier(rte.Alias.Aliasname))
        }

    case *JoinExpr:
        // JOIN expression
        ctx.getFromItem(n.Larg)

        switch n.Jointype {
        case JOIN_INNER:
            if n.IsNatural {
                ctx.buf.WriteString(" NATURAL JOIN ")
            } else if n.Quals == nil && len(n.UsingClause) == 0 {
                ctx.buf.WriteString(" CROSS JOIN ")
            } else {
                ctx.buf.WriteString(" JOIN ")
            }
        case JOIN_LEFT:
            if n.IsNatural {
                ctx.buf.WriteString(" NATURAL LEFT JOIN ")
            } else {
                ctx.buf.WriteString(" LEFT JOIN ")
            }
        case JOIN_FULL:
            if n.IsNatural {
                ctx.buf.WriteString(" NATURAL FULL JOIN ")
            } else {
                ctx.buf.WriteString(" FULL JOIN ")
            }
        case JOIN_RIGHT:
            if n.IsNatural {
                ctx.buf.WriteString(" NATURAL RIGHT JOIN ")
            } else {
                ctx.buf.WriteString(" RIGHT JOIN ")
            }
        }

        ctx.getFromItem(n.Rarg)

        if len(n.UsingClause) > 0 {
            ctx.buf.WriteString(" USING (")
            for i, col := range n.UsingClause {
                if i > 0 {
                    ctx.buf.WriteString(", ")
                }
                ctx.buf.WriteString(ctx.quoteIdentifier(col))
            }
            ctx.buf.WriteString(")")
        } else if n.Quals != nil {
            ctx.buf.WriteString(" ON ")
            ctx.getRuleExpr(n.Quals, true)
        }

    case *RangeSubselect:
        // Subquery in FROM
        ctx.buf.WriteString("(")
        ctx.getSelectQuery(n.Subquery.(*Query), nil)
        ctx.buf.WriteString(")")
        if n.Alias != nil {
            ctx.buf.WriteString(" ")
            ctx.buf.WriteString(ctx.quoteIdentifier(n.Alias.Aliasname))
        }

    case *RangeFunction:
        // Function in FROM
        ctx.buf.WriteString("LATERAL ")
        ctx.getFuncExpr(n.Functions[0].(*FuncExpr), true)
        if n.Alias != nil {
            ctx.buf.WriteString(" ")
            ctx.buf.WriteString(ctx.quoteIdentifier(n.Alias.Aliasname))
        }
    }
}
```

---

## Part 6: Test Framework Design

### Testcontainers Integration

```go
package test

import (
    "context"
    "database/sql"
    "testing"

    "github.com/testcontainers/testcontainers-go"
    "github.com/testcontainers/testcontainers-go/modules/postgres"
)

// PGComparisonTest provides comparison testing against real PostgreSQL
type PGComparisonTest struct {
    container *postgres.PostgresContainer
    db        *sql.DB
    catalog   *Catalog
    t         *testing.T
}

// NewPGComparisonTest creates a new comparison test instance
func NewPGComparisonTest(t *testing.T) *PGComparisonTest {
    ctx := context.Background()

    // Start PostgreSQL container
    container, err := postgres.RunContainer(ctx,
        testcontainers.WithImage("postgres:16"),
        postgres.WithDatabase("testdb"),
        postgres.WithUsername("test"),
        postgres.WithPassword("test"),
    )
    if err != nil {
        t.Fatalf("Failed to start container: %v", err)
    }

    // Get connection string
    connStr, err := container.ConnectionString(ctx, "sslmode=disable")
    if err != nil {
        t.Fatalf("Failed to get connection string: %v", err)
    }

    // Connect to database
    db, err := sql.Open("postgres", connStr)
    if err != nil {
        t.Fatalf("Failed to connect: %v", err)
    }

    return &PGComparisonTest{
        container: container,
        db:        db,
        catalog:   NewCatalog(),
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
    // Execute in real PostgreSQL
    _, err := p.db.Exec(ddl)
    if err != nil {
        p.t.Fatalf("PostgreSQL execution failed: %v", err)
    }

    // Execute in our implementation
    err = p.catalog.Execute(ddl)
    if err != nil {
        p.t.Fatalf("Our execution failed: %v", err)
    }

    // Compare system tables
    p.comparePgClass()
    p.comparePgAttribute()
    p.comparePgType()
    p.comparePgConstraint()
    p.comparePgIndex()
    p.comparePgDepend()
}

// comparePgClass compares pg_class entries
func (p *PGComparisonTest) comparePgClass() {
    // Query real PostgreSQL
    rows, err := p.db.Query(`
        SELECT relname, relnamespace::regnamespace::text, relkind, relnatts,
               relhasindex, relchecks, relhasrules, relhastriggers
        FROM pg_class
        WHERE relnamespace NOT IN ('pg_catalog'::regnamespace, 'information_schema'::regnamespace)
        ORDER BY relname
    `)
    if err != nil {
        p.t.Fatalf("Query failed: %v", err)
    }
    defer rows.Close()

    var pgResults []pgClassRow
    for rows.Next() {
        var r pgClassRow
        rows.Scan(&r.relname, &r.relnamespace, &r.relkind, &r.relnatts,
            &r.relhasindex, &r.relchecks, &r.relhasrules, &r.relhastriggers)
        pgResults = append(pgResults, r)
    }

    // Get our results
    ourResults := p.catalog.GetUserClasses()

    // Compare
    if len(pgResults) != len(ourResults) {
        p.t.Errorf("pg_class row count mismatch: PG=%d, ours=%d", len(pgResults), len(ourResults))
    }

    for i := range pgResults {
        if i >= len(ourResults) {
            break
        }
        pg := pgResults[i]
        our := ourResults[i]

        if pg.relname != our.Relname {
            p.t.Errorf("relname mismatch: PG=%s, ours=%s", pg.relname, our.Relname)
        }
        if pg.relkind != string(our.Relkind) {
            p.t.Errorf("relkind mismatch for %s: PG=%s, ours=%c", pg.relname, pg.relkind, our.Relkind)
        }
        // ... compare other fields
    }
}

// comparePgAttribute compares pg_attribute entries
func (p *PGComparisonTest) comparePgAttribute() {
    rows, err := p.db.Query(`
        SELECT c.relname, a.attname, a.atttypid::regtype::text, a.attnum,
               a.attnotnull, a.atthasdef, a.attisdropped, a.atttypmod
        FROM pg_attribute a
        JOIN pg_class c ON a.attrelid = c.oid
        WHERE c.relnamespace NOT IN ('pg_catalog'::regnamespace, 'information_schema'::regnamespace)
          AND a.attnum > 0
        ORDER BY c.relname, a.attnum
    `)
    if err != nil {
        p.t.Fatalf("Query failed: %v", err)
    }
    defer rows.Close()

    // ... similar comparison logic
}

// CompareViewDefinition compares view definitions
func (p *PGComparisonTest) CompareViewDefinition(viewName string) {
    // Get from PostgreSQL
    var pgDef string
    err := p.db.QueryRow(`SELECT pg_get_viewdef($1::regclass, true)`, viewName).Scan(&pgDef)
    if err != nil {
        p.t.Fatalf("Failed to get PG view def: %v", err)
    }

    // Get from our implementation
    ourDef, err := p.catalog.GetViewDefinition(viewName)
    if err != nil {
        p.t.Fatalf("Failed to get our view def: %v", err)
    }

    // Normalize and compare
    pgNorm := normalizeSQL(pgDef)
    ourNorm := normalizeSQL(ourDef)

    if pgNorm != ourNorm {
        p.t.Errorf("View definition mismatch:\nPG:  %s\nOurs: %s", pgDef, ourDef)
    }
}

// CompareConstraintDefinition compares constraint definitions
func (p *PGComparisonTest) CompareConstraintDefinition(tableName, constraintName string) {
    var pgDef string
    err := p.db.QueryRow(`
        SELECT pg_get_constraintdef(oid, true)
        FROM pg_constraint
        WHERE conrelid = $1::regclass AND conname = $2
    `, tableName, constraintName).Scan(&pgDef)
    if err != nil {
        p.t.Fatalf("Failed to get PG constraint def: %v", err)
    }

    ourDef, err := p.catalog.GetConstraintDefinition(tableName, constraintName)
    if err != nil {
        p.t.Fatalf("Failed to get our constraint def: %v", err)
    }

    if normalizeSQL(pgDef) != normalizeSQL(ourDef) {
        p.t.Errorf("Constraint definition mismatch:\nPG:  %s\nOurs: %s", pgDef, ourDef)
    }
}

// CompareIndexDefinition compares index definitions
func (p *PGComparisonTest) CompareIndexDefinition(indexName string) {
    var pgDef string
    err := p.db.QueryRow(`SELECT pg_get_indexdef($1::regclass, 0, true)`, indexName).Scan(&pgDef)
    if err != nil {
        p.t.Fatalf("Failed to get PG index def: %v", err)
    }

    ourDef, err := p.catalog.GetIndexDefinition(indexName)
    if err != nil {
        p.t.Fatalf("Failed to get our index def: %v", err)
    }

    if normalizeSQL(pgDef) != normalizeSQL(ourDef) {
        p.t.Errorf("Index definition mismatch:\nPG:  %s\nOurs: %s", pgDef, ourDef)
    }
}

func normalizeSQL(sql string) string {
    // Normalize whitespace, case, etc. for comparison
    // ... implementation
}
```

### Test Cases

```go
func TestCreateTable(t *testing.T) {
    p := NewPGComparisonTest(t)
    defer p.Close()

    // Simple table
    p.ExecuteAndCompare(`
        CREATE TABLE users (
            id serial PRIMARY KEY,
            name varchar(100) NOT NULL,
            email text UNIQUE,
            created_at timestamp DEFAULT now()
        )
    `)

    // Table with various constraints
    p.ExecuteAndCompare(`
        CREATE TABLE orders (
            id bigserial PRIMARY KEY,
            user_id integer REFERENCES users(id) ON DELETE CASCADE,
            total numeric(10,2) CHECK (total >= 0),
            status text DEFAULT 'pending'
        )
    `)

    // Table with composite primary key
    p.ExecuteAndCompare(`
        CREATE TABLE order_items (
            order_id bigint REFERENCES orders(id),
            product_id integer,
            quantity integer NOT NULL DEFAULT 1,
            PRIMARY KEY (order_id, product_id)
        )
    `)
}

func TestAlterTable(t *testing.T) {
    p := NewPGComparisonTest(t)
    defer p.Close()

    // Setup
    p.ExecuteAndCompare(`CREATE TABLE test (id serial PRIMARY KEY, name text)`)

    // ADD COLUMN
    p.ExecuteAndCompare(`ALTER TABLE test ADD COLUMN email text`)

    // ADD COLUMN with DEFAULT
    p.ExecuteAndCompare(`ALTER TABLE test ADD COLUMN active boolean DEFAULT true`)

    // DROP COLUMN
    p.ExecuteAndCompare(`ALTER TABLE test DROP COLUMN name`)

    // ALTER COLUMN TYPE
    p.ExecuteAndCompare(`ALTER TABLE test ALTER COLUMN email TYPE varchar(255)`)

    // SET NOT NULL
    p.ExecuteAndCompare(`ALTER TABLE test ALTER COLUMN email SET NOT NULL`)

    // ADD CONSTRAINT
    p.ExecuteAndCompare(`ALTER TABLE test ADD CONSTRAINT email_unique UNIQUE (email)`)
}

func TestCreateView(t *testing.T) {
    p := NewPGComparisonTest(t)
    defer p.Close()

    // Setup
    p.ExecuteAndCompare(`CREATE TABLE products (id serial PRIMARY KEY, name text, price numeric)`)
    p.ExecuteAndCompare(`CREATE TABLE orders (id serial PRIMARY KEY, product_id int, quantity int)`)

    // Simple view
    p.ExecuteAndCompare(`
        CREATE VIEW expensive_products AS
        SELECT id, name, price FROM products WHERE price > 100
    `)
    p.CompareViewDefinition("expensive_products")

    // View with JOIN
    p.ExecuteAndCompare(`
        CREATE VIEW order_details AS
        SELECT o.id, p.name, o.quantity, p.price * o.quantity AS total
        FROM orders o
        JOIN products p ON o.product_id = p.id
    `)
    p.CompareViewDefinition("order_details")
}

func TestExpressionDeparsing(t *testing.T) {
    p := NewPGComparisonTest(t)
    defer p.Close()

    // Test operator precedence
    p.ExecuteAndCompare(`CREATE VIEW expr_test AS SELECT 1 + 2 * 3 AS a`)
    p.CompareViewDefinition("expr_test")

    p.ExecuteAndCompare(`CREATE VIEW expr_test2 AS SELECT (1 + 2) * 3 AS a`)
    p.CompareViewDefinition("expr_test2")

    // Test type casts
    p.ExecuteAndCompare(`CREATE VIEW cast_test AS SELECT '123'::integer AS a`)
    p.CompareViewDefinition("cast_test")

    // Test negative numbers
    p.ExecuteAndCompare(`CREATE VIEW neg_test AS SELECT -5 AS a, '-5'::integer AS b`)
    p.CompareViewDefinition("neg_test")
}
```

### PG Regression Test Integration

```go
// RunPGRegressionTests runs PostgreSQL's own regression tests
func RunPGRegressionTests(t *testing.T) {
    // Parse and run PG's regression test SQL files
    testFiles := []string{
        "sql/create_table.sql",
        "sql/alter_table.sql",
        "sql/constraints.sql",
        "sql/views.sql",
        "sql/triggers.sql",
    }

    for _, file := range testFiles {
        t.Run(file, func(t *testing.T) {
            p := NewPGComparisonTest(t)
            defer p.Close()

            statements := parseTestFile(file)
            for _, stmt := range statements {
                p.ExecuteAndCompare(stmt)
            }
        })
    }
}
```

---

## Part 7: Project Structure and Implementation Roadmap

### Project Structure

```
pgddl/
├── cmd/
│   └── pgddl/
│       └── main.go              # CLI tool
├── pkg/
│   ├── catalog/
│   │   ├── catalog.go           # Main catalog struct
│   │   ├── pg_class.go          # PgClass operations
│   │   ├── pg_attribute.go      # PgAttribute operations
│   │   ├── pg_type.go           # PgType operations
│   │   ├── pg_namespace.go      # PgNamespace operations
│   │   ├── pg_constraint.go     # PgConstraint operations
│   │   ├── pg_index.go          # PgIndex operations
│   │   ├── pg_depend.go         # PgDepend operations
│   │   ├── pg_attrdef.go        # PgAttrdef operations
│   │   ├── pg_proc.go           # PgProc operations
│   │   ├── pg_trigger.go        # PgTrigger operations
│   │   ├── pg_rewrite.go        # PgRewrite operations
│   │   ├── bootstrap.go         # Bootstrap catalog data
│   │   └── oid.go               # OID allocation
│   ├── executor/
│   │   ├── executor.go          # Main executor
│   │   ├── create_table.go      # CREATE TABLE
│   │   ├── alter_table.go       # ALTER TABLE
│   │   ├── drop_table.go        # DROP TABLE
│   │   ├── create_index.go      # CREATE INDEX
│   │   ├── create_view.go       # CREATE VIEW
│   │   ├── create_function.go   # CREATE FUNCTION
│   │   ├── create_trigger.go    # CREATE TRIGGER
│   │   ├── create_type.go       # CREATE TYPE
│   │   ├── create_domain.go     # CREATE DOMAIN
│   │   └── create_schema.go     # CREATE SCHEMA
│   ├── deparse/
│   │   ├── context.go           # Deparse context
│   │   ├── expr.go              # Expression deparsing
│   │   ├── query.go             # Query deparsing
│   │   ├── const.go             # Constant formatting
│   │   ├── identifier.go        # Identifier quoting
│   │   ├── type.go              # Type formatting
│   │   └── precedence.go        # Operator precedence
│   ├── nodes/
│   │   ├── nodes.go             # Node definitions
│   │   ├── serialize.go         # nodeToString
│   │   └── deserialize.go       # stringToNode
│   ├── parser/
│   │   └── adapter.go           # Adapter for bytebase/parser/pg
│   └── query/
│       ├── information_schema.go # information_schema queries
│       └── pg_catalog.go        # pg_catalog queries
├── internal/
│   ├── btree/
│   │   └── btree.go             # Generic B-tree index
│   └── keywords/
│       └── keywords.go          # PostgreSQL keywords
├── test/
│   ├── comparison_test.go       # Comparison tests
│   ├── create_table_test.go
│   ├── alter_table_test.go
│   ├── view_test.go
│   └── expression_test.go
└── testdata/
    └── pg_regress/              # PG regression test files
```

### Implementation Phases

#### Phase 1: Foundation (3-4 weeks)
- System table Go structs
- Catalog storage with SysCache-style indexing
- Bootstrap catalog data (built-in types, namespaces)
- OID allocation
- Parser adapter for bytebase/parser/pg

#### Phase 2: Basic DDL (3-4 weeks)
- CREATE TABLE (basic)
- DROP TABLE
- CREATE SCHEMA
- Type resolution
- Basic dependency tracking

#### Phase 3: Complete DDL (3-4 weeks)
- CREATE TABLE (full: constraints, defaults, inheritance)
- ALTER TABLE (all subcommands)
- CREATE INDEX
- CREATE TYPE
- CREATE DOMAIN

#### Phase 4: Views and Functions (2-3 weeks)
- CREATE VIEW
- CREATE FUNCTION (metadata only)
- Expression serialization (nodeToString)
- Expression deserialization (stringToNode)

#### Phase 5: Deparsing (2-3 weeks)
- Complete ruleutils.c port
- View definition reconstruction
- Constraint definition reconstruction
- Index definition reconstruction
- Query reconstruction

#### Phase 6: Polish (2 weeks)
- information_schema interface
- Comprehensive test coverage
- PG regression test integration
- Documentation

### Success Criteria

1. All comparison tests pass against real PostgreSQL
2. System table contents match PostgreSQL exactly
3. Deparsed expressions match `pg_get_viewdef()`, `pg_get_constraintdef()`, `pg_get_indexdef()` output
4. PG regression tests (DDL subset) pass

---

## Conclusion

This design provides a complete blueprint for reimplementing PostgreSQL's DDL layer in Golang. Key principles:

1. **Exact PG Compatibility**: Every behavior follows PostgreSQL source code
2. **In-Memory Efficiency**: SysCache-style indexing for fast lookups
3. **Complete Expression Handling**: Full nodeToString/stringToNode/deparse support
4. **Testability**: Testcontainers-based comparison testing ensures correctness

Estimated total implementation time: 12-18 weeks.
