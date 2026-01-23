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
