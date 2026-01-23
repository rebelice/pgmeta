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
