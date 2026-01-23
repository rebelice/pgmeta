// pkg/catalog/attribute_table.go
package catalog

import (
	"fmt"
	"sync"

	"github.com/pgmeta/pgddl/internal/btree"
)

// AttributeTable provides specialized storage for pg_attribute.
// It maintains indexes for efficient lookup by:
// - (relid, attnum) - primary key lookup
// - (relid, name) - name lookup within a relation
// - relid - all attributes for a relation
type AttributeTable struct {
	mu sync.RWMutex

	// Primary storage: (relid, attnum) -> attribute
	// Using string key format "relid:attnum" for B-tree ordering
	byRelidAttnum *btree.BTree[string, *PgAttribute]

	// Secondary index: (relid, name) -> attribute
	byRelidName *btree.BTree[string, *PgAttribute]

	// Tertiary index: relid -> list of attributes
	// We use a btree to store the first attribute, then scan for the rest
	byRelid *btree.BTree[Oid, []*PgAttribute]
}

// NewAttributeTable creates a new AttributeTable.
func NewAttributeTable() *AttributeTable {
	return &AttributeTable{
		byRelidAttnum: btree.New[string, *PgAttribute](16),
		byRelidName:   btree.New[string, *PgAttribute](16),
		byRelid:       btree.New[Oid, []*PgAttribute](16),
	}
}

// makeRelidAttnumKey creates a key for (relid, attnum) lookup.
func makeRelidAttnumKey(relid Oid, attnum int16) string {
	return fmt.Sprintf("%010d:%06d", relid, attnum)
}

// makeRelidNameKey creates a key for (relid, name) lookup.
func makeRelidNameKey(relid Oid, name string) string {
	return fmt.Sprintf("%010d:%s", relid, name)
}

// Insert adds an attribute to the table.
func (t *AttributeTable) Insert(attr *PgAttribute) {
	t.mu.Lock()
	defer t.mu.Unlock()

	// Insert into (relid, attnum) index
	key1 := makeRelidAttnumKey(attr.Attrelid, attr.Attnum)
	t.byRelidAttnum.Insert(key1, attr)

	// Insert into (relid, name) index
	key2 := makeRelidNameKey(attr.Attrelid, attr.Attname)
	t.byRelidName.Insert(key2, attr)

	// Update relid index
	attrs, _ := t.byRelid.Get(attr.Attrelid)
	attrs = append(attrs, attr)
	t.byRelid.Insert(attr.Attrelid, attrs)
}

// GetByNum retrieves an attribute by relid and attnum.
func (t *AttributeTable) GetByNum(relid Oid, attnum int16) (*PgAttribute, bool) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.byRelidAttnum.Get(makeRelidAttnumKey(relid, attnum))
}

// GetByName retrieves an attribute by relid and name.
func (t *AttributeTable) GetByName(relid Oid, name string) (*PgAttribute, bool) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.byRelidName.Get(makeRelidNameKey(relid, name))
}

// GetByRelid retrieves all attributes for a relation.
func (t *AttributeTable) GetByRelid(relid Oid) []*PgAttribute {
	t.mu.RLock()
	defer t.mu.RUnlock()
	attrs, _ := t.byRelid.Get(relid)
	// Return a copy to prevent external modification
	result := make([]*PgAttribute, len(attrs))
	copy(result, attrs)
	return result
}

// Delete removes an attribute by relid and attnum.
func (t *AttributeTable) Delete(relid Oid, attnum int16) (*PgAttribute, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()

	key1 := makeRelidAttnumKey(relid, attnum)
	attr, found := t.byRelidAttnum.Delete(key1)
	if !found {
		return nil, false
	}

	// Remove from name index
	key2 := makeRelidNameKey(relid, attr.Attname)
	t.byRelidName.Delete(key2)

	// Update relid index
	attrs, _ := t.byRelid.Get(relid)
	for i, a := range attrs {
		if a.Attnum == attnum {
			attrs = append(attrs[:i], attrs[i+1:]...)
			break
		}
	}
	if len(attrs) > 0 {
		t.byRelid.Insert(relid, attrs)
	} else {
		t.byRelid.Delete(relid)
	}

	return attr, true
}

// DeleteByRelid removes all attributes for a relation.
func (t *AttributeTable) DeleteByRelid(relid Oid) []*PgAttribute {
	t.mu.Lock()
	defer t.mu.Unlock()

	attrs, found := t.byRelid.Delete(relid)
	if !found {
		return nil
	}

	// Remove from other indexes
	for _, attr := range attrs {
		key1 := makeRelidAttnumKey(relid, attr.Attnum)
		t.byRelidAttnum.Delete(key1)
		key2 := makeRelidNameKey(relid, attr.Attname)
		t.byRelidName.Delete(key2)
	}

	return attrs
}

// Len returns the total number of attributes.
func (t *AttributeTable) Len() int {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.byRelidAttnum.Len()
}

// UpdateName updates an attribute's name in the name index.
// This is used when renaming a column (e.g., for dropped columns).
func (t *AttributeTable) UpdateName(relid Oid, attnum int16, oldName, newName string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()

	// Get the attribute
	attr, found := t.byRelidAttnum.Get(makeRelidAttnumKey(relid, attnum))
	if !found {
		return false
	}

	// Remove old name index entry
	t.byRelidName.Delete(makeRelidNameKey(relid, oldName))

	// Update the attribute's name
	attr.Attname = newName

	// Add new name index entry
	t.byRelidName.Insert(makeRelidNameKey(relid, newName), attr)

	return true
}
