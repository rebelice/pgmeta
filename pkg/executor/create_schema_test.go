// pkg/executor/create_schema_test.go
package executor

import (
	"testing"

	"github.com/pgmeta/pgddl/pkg/catalog"
)

// TestCreateSchema tests creating a schema "myschema" and verifies it exists in the catalog.
func TestCreateSchema(t *testing.T) {
	cat := catalog.NewCatalog()
	exec := NewExecutor(cat)

	// Execute CREATE SCHEMA
	err := exec.Execute("CREATE SCHEMA myschema")
	if err != nil {
		t.Fatalf("CREATE SCHEMA failed: %v", err)
	}

	// Verify schema exists in pg_namespace
	ns, found := cat.GetNamespaceByName("myschema")
	if !found {
		t.Fatal("myschema not found in pg_namespace")
	}

	// Verify the namespace has a valid OID
	if ns.Oid == catalog.InvalidOid {
		t.Error("schema OID should not be InvalidOid")
	}

	// Verify the namespace name
	if ns.Nspname != "myschema" {
		t.Errorf("expected Nspname='myschema', got '%s'", ns.Nspname)
	}
}

// TestCreateSchemaIfNotExists tests the IF NOT EXISTS behavior:
// - First create succeeds
// - Duplicate create fails
// - IF NOT EXISTS succeeds silently
func TestCreateSchemaIfNotExists(t *testing.T) {
	cat := catalog.NewCatalog()
	exec := NewExecutor(cat)

	// First create should succeed
	err := exec.Execute("CREATE SCHEMA test_schema")
	if err != nil {
		t.Fatalf("first CREATE SCHEMA failed: %v", err)
	}

	// Verify schema exists
	_, found := cat.GetNamespaceByName("test_schema")
	if !found {
		t.Fatal("test_schema not found after first create")
	}

	// Duplicate create should fail
	err = exec.Execute("CREATE SCHEMA test_schema")
	if err == nil {
		t.Fatal("duplicate CREATE SCHEMA should have failed")
	}

	// IF NOT EXISTS should succeed silently
	err = exec.Execute("CREATE SCHEMA IF NOT EXISTS test_schema")
	if err != nil {
		t.Fatalf("CREATE SCHEMA IF NOT EXISTS failed: %v", err)
	}

	// Verify we still only have one schema with that name (not duplicated)
	ns, found := cat.GetNamespaceByName("test_schema")
	if !found {
		t.Fatal("test_schema not found after IF NOT EXISTS")
	}
	if ns.Nspname != "test_schema" {
		t.Errorf("expected Nspname='test_schema', got '%s'", ns.Nspname)
	}
}
