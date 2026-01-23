// pkg/catalog/table.go
package catalog

import (
	"fmt"
	"sync"

	"github.com/pgmeta/pgddl/internal/btree"
)

// CatalogTable provides generic storage with OID and name indexing.
// T is the stored type, which must have an Oid field.
// This type is thread-safe using RWMutex.
type CatalogTable[T any] struct {
	mu      sync.RWMutex
	byOid   *btree.BTree[Oid, *T]
	byName  *btree.BTree[string, *T] // optional secondary index by name
	nameKey func(*T) string          // function to extract name key from T
}

// NewCatalogTable creates a new CatalogTable with OID indexing only.
func NewCatalogTable[T any]() *CatalogTable[T] {
	return &CatalogTable[T]{
		byOid: btree.New[Oid, *T](16),
	}
}

// NewCatalogTableWithNameIndex creates a new CatalogTable with both OID
// and name indexing. The nameKey function extracts the name key from the stored type.
func NewCatalogTableWithNameIndex[T any](nameKey func(*T) string) *CatalogTable[T] {
	return &CatalogTable[T]{
		byOid:   btree.New[Oid, *T](16),
		byName:  btree.New[string, *T](16),
		nameKey: nameKey,
	}
}

// Insert adds an item to the table, indexed by its OID and optionally by name.
func (t *CatalogTable[T]) Insert(oid Oid, item *T) {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.byOid.Insert(oid, item)
	if t.byName != nil && t.nameKey != nil {
		name := t.nameKey(item)
		t.byName.Insert(name, item)
	}
}

// GetByOid retrieves an item by its OID.
func (t *CatalogTable[T]) GetByOid(oid Oid) (*T, bool) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.byOid.Get(oid)
}

// GetByName retrieves an item by its name (only if name index is enabled).
func (t *CatalogTable[T]) GetByName(name string) (*T, bool) {
	t.mu.RLock()
	defer t.mu.RUnlock()

	if t.byName == nil {
		return nil, false
	}
	return t.byName.Get(name)
}

// Delete removes an item by its OID.
func (t *CatalogTable[T]) Delete(oid Oid) (*T, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()

	item, found := t.byOid.Delete(oid)
	if found && t.byName != nil && t.nameKey != nil {
		name := t.nameKey(item)
		t.byName.Delete(name)
	}
	return item, found
}

// Len returns the number of items in the table.
func (t *CatalogTable[T]) Len() int {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.byOid.Len()
}

// Range iterates over all items in OID order.
func (t *CatalogTable[T]) Range(fn func(oid Oid, item *T) bool) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	t.byOid.Ascend(fn)
}

// All returns all rows in the table.
func (t *CatalogTable[T]) All() []*T {
	t.mu.RLock()
	defer t.mu.RUnlock()
	result := make([]*T, 0)
	t.byOid.Ascend(func(oid Oid, row *T) bool {
		result = append(result, row)
		return true
	})
	return result
}

// makeNsNameKey creates a string key from namespace OID and name.
// Format: "oid:name" for efficient B-tree ordering.
func makeNsNameKey(namespace Oid, name string) string {
	return fmt.Sprintf("%010d:%s", namespace, name)
}

// NamespacedCatalogTable provides storage with OID and (namespace, name) indexing.
// This is useful for objects that are unique within a namespace (like types, classes).
type NamespacedCatalogTable[T any] struct {
	mu           sync.RWMutex
	byOid        *btree.BTree[Oid, *T]
	byNsName     *btree.BTree[string, *T] // indexed by makeNsNameKey(namespace, name)
	namespaceKey func(*T) Oid             // function to extract namespace OID
	nameKey      func(*T) string          // function to extract name
}

// NewNamespacedCatalogTable creates a table indexed by OID and (namespace, name).
func NewNamespacedCatalogTable[T any](namespaceKey func(*T) Oid, nameKey func(*T) string) *NamespacedCatalogTable[T] {
	return &NamespacedCatalogTable[T]{
		byOid:        btree.New[Oid, *T](16),
		byNsName:     btree.New[string, *T](16),
		namespaceKey: namespaceKey,
		nameKey:      nameKey,
	}
}

// Insert adds an item to the table.
func (t *NamespacedCatalogTable[T]) Insert(oid Oid, item *T) {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.byOid.Insert(oid, item)
	key := makeNsNameKey(t.namespaceKey(item), t.nameKey(item))
	t.byNsName.Insert(key, item)
}

// GetByOid retrieves an item by its OID.
func (t *NamespacedCatalogTable[T]) GetByOid(oid Oid) (*T, bool) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.byOid.Get(oid)
}

// GetByName retrieves an item by namespace and name.
func (t *NamespacedCatalogTable[T]) GetByName(namespace Oid, name string) (*T, bool) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.byNsName.Get(makeNsNameKey(namespace, name))
}

// Delete removes an item by its OID.
func (t *NamespacedCatalogTable[T]) Delete(oid Oid) (*T, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()

	item, found := t.byOid.Delete(oid)
	if found {
		key := makeNsNameKey(t.namespaceKey(item), t.nameKey(item))
		t.byNsName.Delete(key)
	}
	return item, found
}

// Len returns the number of items in the table.
func (t *NamespacedCatalogTable[T]) Len() int {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.byOid.Len()
}

// Range iterates over all items in OID order.
func (t *NamespacedCatalogTable[T]) Range(fn func(oid Oid, item *T) bool) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	t.byOid.Ascend(fn)
}

// Scan returns all items that match the predicate.
func (t *NamespacedCatalogTable[T]) Scan(predicate func(*T) bool) []*T {
	t.mu.RLock()
	defer t.mu.RUnlock()

	var result []*T
	t.byOid.Ascend(func(oid Oid, item *T) bool {
		if predicate(item) {
			result = append(result, item)
		}
		return true
	})
	return result
}
