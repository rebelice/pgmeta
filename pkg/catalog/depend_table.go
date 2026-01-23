// pkg/catalog/depend_table.go
package catalog

import (
	"fmt"
	"sync"

	"github.com/pgmeta/pgddl/internal/btree"
)

// DependTable provides specialized storage for pg_depend.
// It maintains indexes for efficient lookup by:
// - depender object (classid, objid) - what does this object depend on?
// - referenced object (refclassid, refobjid) - what depends on this object?
type DependTable struct {
	mu sync.RWMutex

	// All dependencies stored as a slice (pg_depend has no OID, uses row position)
	deps []*PgDepend

	// Index by depender: (classid, objid) -> list of dependencies
	byDepender *btree.BTree[string, []*PgDepend]

	// Index by referenced: (refclassid, refobjid) -> list of dependencies
	byReferenced *btree.BTree[string, []*PgDepend]
}

// NewDependTable creates a new DependTable.
func NewDependTable() *DependTable {
	return &DependTable{
		deps:         make([]*PgDepend, 0),
		byDepender:   btree.New[string, []*PgDepend](16),
		byReferenced: btree.New[string, []*PgDepend](16),
	}
}

// makeDependerKey creates a key for depender lookup.
func makeDependerKey(classid, objid Oid) string {
	return fmt.Sprintf("%010d:%010d", classid, objid)
}

// makeReferencedKey creates a key for referenced lookup.
func makeReferencedKey(refclassid, refobjid Oid) string {
	return fmt.Sprintf("%010d:%010d", refclassid, refobjid)
}

// Insert adds a dependency to the table.
func (t *DependTable) Insert(dep *PgDepend) {
	t.mu.Lock()
	defer t.mu.Unlock()

	// Add to main storage
	t.deps = append(t.deps, dep)

	// Update depender index
	depKey := makeDependerKey(dep.Classid, dep.Objid)
	deps, _ := t.byDepender.Get(depKey)
	deps = append(deps, dep)
	t.byDepender.Insert(depKey, deps)

	// Update referenced index
	refKey := makeReferencedKey(dep.Refclassid, dep.Refobjid)
	refs, _ := t.byReferenced.Get(refKey)
	refs = append(refs, dep)
	t.byReferenced.Insert(refKey, refs)
}

// GetByDepender retrieves all dependencies where (classid, objid) is the depender.
// This answers: "what objects does this object depend on?"
func (t *DependTable) GetByDepender(classid, objid Oid) []*PgDepend {
	t.mu.RLock()
	defer t.mu.RUnlock()

	deps, _ := t.byDepender.Get(makeDependerKey(classid, objid))
	// Return a copy to prevent external modification
	result := make([]*PgDepend, len(deps))
	copy(result, deps)
	return result
}

// GetByReferenced retrieves all dependencies where (refclassid, refobjid) is referenced.
// This answers: "what objects depend on this object?"
func (t *DependTable) GetByReferenced(refclassid, refobjid Oid) []*PgDepend {
	t.mu.RLock()
	defer t.mu.RUnlock()

	refs, _ := t.byReferenced.Get(makeReferencedKey(refclassid, refobjid))
	// Return a copy to prevent external modification
	result := make([]*PgDepend, len(refs))
	copy(result, refs)
	return result
}

// GetDependencies returns all dependencies of an object (what it depends on).
// This is an alias for GetByDepender for spec compliance.
func (t *DependTable) GetDependencies(classid, objid Oid) []*PgDepend {
	return t.GetByDepender(classid, objid)
}

// GetDependents returns all objects that depend on a referenced object.
// This is an alias for GetByReferenced for spec compliance.
func (t *DependTable) GetDependents(refclassid, refobjid Oid) []*PgDepend {
	return t.GetByReferenced(refclassid, refobjid)
}

// DeleteByDepender removes all dependencies where (classid, objid) is the depender.
func (t *DependTable) DeleteByDepender(classid, objid Oid) []*PgDepend {
	t.mu.Lock()
	defer t.mu.Unlock()

	depKey := makeDependerKey(classid, objid)
	deps, found := t.byDepender.Delete(depKey)
	if !found {
		return nil
	}

	// Remove from main storage and referenced index
	for _, dep := range deps {
		// Remove from deps slice
		for i, d := range t.deps {
			if d == dep {
				t.deps = append(t.deps[:i], t.deps[i+1:]...)
				break
			}
		}

		// Update referenced index
		refKey := makeReferencedKey(dep.Refclassid, dep.Refobjid)
		refs, _ := t.byReferenced.Get(refKey)
		for i, r := range refs {
			if r == dep {
				refs = append(refs[:i], refs[i+1:]...)
				break
			}
		}
		if len(refs) > 0 {
			t.byReferenced.Insert(refKey, refs)
		} else {
			t.byReferenced.Delete(refKey)
		}
	}

	return deps
}

// DeleteByReferenced removes all dependencies where (refclassid, refobjid) is referenced.
func (t *DependTable) DeleteByReferenced(refclassid, refobjid Oid) []*PgDepend {
	t.mu.Lock()
	defer t.mu.Unlock()

	refKey := makeReferencedKey(refclassid, refobjid)
	refs, found := t.byReferenced.Delete(refKey)
	if !found {
		return nil
	}

	// Remove from main storage and depender index
	for _, dep := range refs {
		// Remove from deps slice
		for i, d := range t.deps {
			if d == dep {
				t.deps = append(t.deps[:i], t.deps[i+1:]...)
				break
			}
		}

		// Update depender index
		depKey := makeDependerKey(dep.Classid, dep.Objid)
		deps, _ := t.byDepender.Get(depKey)
		for i, d := range deps {
			if d == dep {
				deps = append(deps[:i], deps[i+1:]...)
				break
			}
		}
		if len(deps) > 0 {
			t.byDepender.Insert(depKey, deps)
		} else {
			t.byDepender.Delete(depKey)
		}
	}

	return refs
}

// Len returns the total number of dependencies.
func (t *DependTable) Len() int {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return len(t.deps)
}

// Range iterates over all dependencies.
func (t *DependTable) Range(fn func(dep *PgDepend) bool) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	for _, dep := range t.deps {
		if !fn(dep) {
			return
		}
	}
}
