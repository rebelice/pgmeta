// pkg/catalog/catalog.go
package catalog

import (
	"fmt"
	"sync"

	"github.com/pgmeta/pgddl/internal/btree"
)

// Well-known namespace OIDs
const (
	PgCatalogNamespaceOid         Oid = 11
	PublicNamespaceOid            Oid = 2200
	InformationSchemaNamespaceOid Oid = 13136
)

// Well-known type OIDs
const (
	BoolOid        Oid = 16
	ByteaOid       Oid = 17
	Int2Oid        Oid = 21
	Int4Oid        Oid = 23
	Int8Oid        Oid = 20
	Float4Oid      Oid = 700
	Float8Oid      Oid = 701
	TextOid        Oid = 25
	VarcharOid     Oid = 1043
	NumericOid     Oid = 1700
	DateOid        Oid = 1082
	TimestampOid   Oid = 1114
	TimestampTzOid Oid = 1184
)

// Well-known catalog table OIDs
const (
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

// Catalog is the central storage for all DDL metadata.
// It provides thread-safe access to all system catalog tables.
type Catalog struct {
	mu sync.RWMutex

	// OID allocator for new objects
	oidAllocator *OidAllocator

	// Catalog tables
	namespaces  *CatalogTable[PgNamespace]                    // pg_namespace
	types       *NamespacedCatalogTable[PgType]               // pg_type
	classes     *NamespacedCatalogTable[PgClass]              // pg_class
	attributes  *AttributeTable                               // pg_attribute
	constraints *NamespacedCatalogTable[PgConstraint]         // pg_constraint
	indexes     *IndexTable                                   // pg_index
	depends     *DependTable                                  // pg_depend
	attrdefs    *AttrdefTable                                 // pg_attrdef
}

// IndexTable provides storage for pg_index with indexes by indexrelid and indrelid.
type IndexTable struct {
	mu        sync.RWMutex
	byOid     *btree.BTree[Oid, *PgIndex]   // by indexrelid
	byRelid   *btree.BTree[Oid, []*PgIndex] // by indrelid (table OID)
}

// NewIndexTable creates a new IndexTable.
func NewIndexTable() *IndexTable {
	return &IndexTable{
		byOid:   btree.New[Oid, *PgIndex](16),
		byRelid: btree.New[Oid, []*PgIndex](16),
	}
}

// Insert adds an index to the table.
func (t *IndexTable) Insert(idx *PgIndex) {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.byOid.Insert(idx.Indexrelid, idx)

	indexes, _ := t.byRelid.Get(idx.Indrelid)
	indexes = append(indexes, idx)
	t.byRelid.Insert(idx.Indrelid, indexes)
}

// GetByOid retrieves an index by its indexrelid.
func (t *IndexTable) GetByOid(indexrelid Oid) (*PgIndex, bool) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.byOid.Get(indexrelid)
}

// GetByRelid retrieves all indexes for a table.
func (t *IndexTable) GetByRelid(indrelid Oid) []*PgIndex {
	t.mu.RLock()
	defer t.mu.RUnlock()
	indexes, _ := t.byRelid.Get(indrelid)
	result := make([]*PgIndex, len(indexes))
	copy(result, indexes)
	return result
}

// Delete removes an index by its indexrelid.
func (t *IndexTable) Delete(indexrelid Oid) (*PgIndex, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()

	idx, found := t.byOid.Delete(indexrelid)
	if !found {
		return nil, false
	}

	indexes, _ := t.byRelid.Get(idx.Indrelid)
	for i, index := range indexes {
		if index.Indexrelid == indexrelid {
			indexes = append(indexes[:i], indexes[i+1:]...)
			break
		}
	}
	if len(indexes) > 0 {
		t.byRelid.Insert(idx.Indrelid, indexes)
	} else {
		t.byRelid.Delete(idx.Indrelid)
	}

	return idx, true
}

// AttrdefTable provides storage for pg_attrdef with indexes by OID and (adrelid, adnum).
type AttrdefTable struct {
	mu          sync.RWMutex
	byOid       *btree.BTree[Oid, *PgAttrdef]
	byRelidNum  *btree.BTree[string, *PgAttrdef]
}

// NewAttrdefTable creates a new AttrdefTable.
func NewAttrdefTable() *AttrdefTable {
	return &AttrdefTable{
		byOid:      btree.New[Oid, *PgAttrdef](16),
		byRelidNum: btree.New[string, *PgAttrdef](16),
	}
}

// makeAttrdefKey creates a key for (adrelid, adnum) lookup.
func makeAttrdefKey(adrelid Oid, adnum int16) string {
	return fmt.Sprintf("%010d:%06d", adrelid, adnum)
}

// Insert adds an attrdef to the table.
func (t *AttrdefTable) Insert(def *PgAttrdef) {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.byOid.Insert(def.Oid, def)
	t.byRelidNum.Insert(makeAttrdefKey(def.Adrelid, def.Adnum), def)
}

// GetByOid retrieves an attrdef by its OID.
func (t *AttrdefTable) GetByOid(oid Oid) (*PgAttrdef, bool) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.byOid.Get(oid)
}

// GetByRelidNum retrieves an attrdef by relid and column number.
func (t *AttrdefTable) GetByRelidNum(adrelid Oid, adnum int16) (*PgAttrdef, bool) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.byRelidNum.Get(makeAttrdefKey(adrelid, adnum))
}

// Delete removes an attrdef by its OID.
func (t *AttrdefTable) Delete(oid Oid) (*PgAttrdef, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()

	def, found := t.byOid.Delete(oid)
	if found {
		t.byRelidNum.Delete(makeAttrdefKey(def.Adrelid, def.Adnum))
	}
	return def, found
}

// NewCatalog creates a new Catalog with all tables initialized.
// Bootstrap data (namespaces, built-in types) is loaded automatically.
func NewCatalog() *Catalog {
	c := &Catalog{
		oidAllocator: NewOidAllocator(),
		namespaces: NewCatalogTableWithNameIndex(func(ns *PgNamespace) string {
			return ns.Nspname
		}),
		types: NewNamespacedCatalogTable(
			func(t *PgType) Oid { return t.Typnamespace },
			func(t *PgType) string { return t.Typname },
		),
		classes: NewNamespacedCatalogTable(
			func(c *PgClass) Oid { return c.Relnamespace },
			func(c *PgClass) string { return c.Relname },
		),
		attributes: NewAttributeTable(),
		constraints: NewNamespacedCatalogTable(
			func(c *PgConstraint) Oid { return c.Connamespace },
			func(c *PgConstraint) string { return c.Conname },
		),
		indexes:  NewIndexTable(),
		depends:  NewDependTable(),
		attrdefs: NewAttrdefTable(),
	}

	// Load bootstrap data
	c.bootstrap()

	return c
}

// AllocateOid allocates a new OID.
func (c *Catalog) AllocateOid() Oid {
	return c.oidAllocator.Allocate()
}

// AllocateOids allocates N consecutive OIDs, returning the first.
func (c *Catalog) AllocateOids(n int) Oid {
	return c.oidAllocator.AllocateN(n)
}

// --- Namespace methods ---

// InsertNamespace adds a namespace to the catalog.
func (c *Catalog) InsertNamespace(ns *PgNamespace) {
	c.namespaces.Insert(ns.Oid, ns)
}

// GetNamespaceByOid retrieves a namespace by OID.
func (c *Catalog) GetNamespaceByOid(oid Oid) (*PgNamespace, bool) {
	return c.namespaces.GetByOid(oid)
}

// GetNamespaceByName retrieves a namespace by name.
func (c *Catalog) GetNamespaceByName(name string) (*PgNamespace, bool) {
	return c.namespaces.GetByName(name)
}

// --- Type methods ---

// InsertType adds a type to the catalog.
func (c *Catalog) InsertType(typ *PgType) {
	c.types.Insert(typ.Oid, typ)
}

// GetTypeByOid retrieves a type by OID.
func (c *Catalog) GetTypeByOid(oid Oid) (*PgType, bool) {
	return c.types.GetByOid(oid)
}

// GetTypeByName retrieves a type by namespace and name.
func (c *Catalog) GetTypeByName(namespace Oid, name string) (*PgType, bool) {
	return c.types.GetByName(namespace, name)
}

// --- Class methods ---

// InsertClass adds a class (table/view/etc) to the catalog.
func (c *Catalog) InsertClass(cls *PgClass) {
	c.classes.Insert(cls.Oid, cls)
}

// GetClassByOid retrieves a class by OID.
func (c *Catalog) GetClassByOid(oid Oid) (*PgClass, bool) {
	return c.classes.GetByOid(oid)
}

// GetClassByName retrieves a class by namespace and name.
func (c *Catalog) GetClassByName(namespace Oid, name string) (*PgClass, bool) {
	return c.classes.GetByName(namespace, name)
}

// GetClassesByNamespace retrieves all tables (relkind='r') in a namespace.
func (c *Catalog) GetClassesByNamespace(nsOid Oid) []*PgClass {
	return c.classes.Scan(func(cls *PgClass) bool {
		return cls.Relnamespace == nsOid && cls.Relkind == RelKindRelation
	})
}

// --- Attribute methods ---

// InsertAttribute adds an attribute to the catalog.
func (c *Catalog) InsertAttribute(attr *PgAttribute) {
	c.attributes.Insert(attr)
}

// GetAttributeByNum retrieves an attribute by relid and attnum.
func (c *Catalog) GetAttributeByNum(relid Oid, attnum int16) (*PgAttribute, bool) {
	return c.attributes.GetByNum(relid, attnum)
}

// GetAttributeByName retrieves an attribute by relid and name.
func (c *Catalog) GetAttributeByName(relid Oid, name string) (*PgAttribute, bool) {
	return c.attributes.GetByName(relid, name)
}

// GetAttributesByRelid retrieves all attributes for a relation.
func (c *Catalog) GetAttributesByRelid(relid Oid) []*PgAttribute {
	return c.attributes.GetByRelid(relid)
}

// UpdateAttributeName updates an attribute's name in the name index.
// This is used when renaming a column (e.g., for dropped columns).
func (c *Catalog) UpdateAttributeName(relid Oid, attnum int16, oldName, newName string) bool {
	return c.attributes.UpdateName(relid, attnum, oldName, newName)
}

// --- Constraint methods ---

// InsertConstraint adds a constraint to the catalog.
func (c *Catalog) InsertConstraint(con *PgConstraint) {
	c.constraints.Insert(con.Oid, con)
}

// GetConstraintByOid retrieves a constraint by OID.
func (c *Catalog) GetConstraintByOid(oid Oid) (*PgConstraint, bool) {
	return c.constraints.GetByOid(oid)
}

// GetConstraintByName retrieves a constraint by namespace and name.
func (c *Catalog) GetConstraintByName(namespace Oid, name string) (*PgConstraint, bool) {
	return c.constraints.GetByName(namespace, name)
}

// --- Index methods ---

// InsertIndex adds an index to the catalog.
func (c *Catalog) InsertIndex(idx *PgIndex) {
	c.indexes.Insert(idx)
}

// GetIndexByOid retrieves an index by its indexrelid.
func (c *Catalog) GetIndexByOid(indexrelid Oid) (*PgIndex, bool) {
	return c.indexes.GetByOid(indexrelid)
}

// GetIndexesByRelid retrieves all indexes for a table.
func (c *Catalog) GetIndexesByRelid(indrelid Oid) []*PgIndex {
	return c.indexes.GetByRelid(indrelid)
}

// --- Depend methods ---

// InsertDepend adds a dependency to the catalog.
func (c *Catalog) InsertDepend(dep *PgDepend) {
	c.depends.Insert(dep)
}

// GetDependsByDepender retrieves dependencies by depender.
func (c *Catalog) GetDependsByDepender(classid, objid Oid) []*PgDepend {
	return c.depends.GetByDepender(classid, objid)
}

// GetDependsByReferenced retrieves dependencies by referenced object.
func (c *Catalog) GetDependsByReferenced(refclassid, refobjid Oid) []*PgDepend {
	return c.depends.GetByReferenced(refclassid, refobjid)
}

// GetDependencies returns all dependencies of an object (what it depends on).
// This is an alias for GetDependsByDepender for spec compliance.
func (c *Catalog) GetDependencies(classid, objid Oid) []*PgDepend {
	return c.depends.GetDependencies(classid, objid)
}

// GetDependents returns all objects that depend on a referenced object.
// This is an alias for GetDependsByReferenced for spec compliance.
func (c *Catalog) GetDependents(refclassid, refobjid Oid) []*PgDepend {
	return c.depends.GetDependents(refclassid, refobjid)
}

// --- Attrdef methods ---

// InsertAttrdef adds an attribute default to the catalog.
func (c *Catalog) InsertAttrdef(def *PgAttrdef) {
	c.attrdefs.Insert(def)
}

// GetAttrdefByOid retrieves an attrdef by OID.
func (c *Catalog) GetAttrdefByOid(oid Oid) (*PgAttrdef, bool) {
	return c.attrdefs.GetByOid(oid)
}

// GetAttrdefByRelidNum retrieves an attrdef by relid and column number.
func (c *Catalog) GetAttrdefByRelidNum(adrelid Oid, adnum int16) (*PgAttrdef, bool) {
	return c.attrdefs.GetByRelidNum(adrelid, adnum)
}

// --- Delete methods ---

// DeleteType removes a type from the catalog by OID.
func (c *Catalog) DeleteType(oid Oid) {
	c.types.Delete(oid)
}

// DeleteClass removes a class from the catalog by OID.
func (c *Catalog) DeleteClass(oid Oid) (*PgClass, bool) {
	return c.classes.Delete(oid)
}

// DeleteAttributesByRelid removes all attributes for a relation.
func (c *Catalog) DeleteAttributesByRelid(relid Oid) []*PgAttribute {
	return c.attributes.DeleteByRelid(relid)
}

// DeleteConstraint removes a constraint from the catalog by OID.
func (c *Catalog) DeleteConstraint(oid Oid) (*PgConstraint, bool) {
	return c.constraints.Delete(oid)
}

// DeleteIndex removes an index from the catalog by its indexrelid.
func (c *Catalog) DeleteIndex(indexrelid Oid) (*PgIndex, bool) {
	return c.indexes.Delete(indexrelid)
}

// DeleteDependsByDepender removes all dependencies where (classid, objid) is the depender.
func (c *Catalog) DeleteDependsByDepender(classid, objid Oid) []*PgDepend {
	return c.depends.DeleteByDepender(classid, objid)
}

// DeleteDependsByReferenced removes all dependencies where (refclassid, refobjid) is referenced.
func (c *Catalog) DeleteDependsByReferenced(refclassid, refobjid Oid) []*PgDepend {
	return c.depends.DeleteByReferenced(refclassid, refobjid)
}

// DeleteAttrdef removes an attrdef by OID.
func (c *Catalog) DeleteAttrdef(oid Oid) (*PgAttrdef, bool) {
	return c.attrdefs.Delete(oid)
}
