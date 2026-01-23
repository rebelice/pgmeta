// pkg/executor/drop_table_test.go
package executor

import (
	"testing"

	"github.com/pgmeta/pgddl/pkg/catalog"
)

// TestDropTable tests basic DROP TABLE functionality.
// It verifies:
// - Table is removed from pg_class
// - Row type is removed from pg_type
// - Array type is removed from pg_type
// - Attributes are removed from pg_attribute
// - Primary key index and constraint are removed
func TestDropTable(t *testing.T) {
	cat := catalog.NewCatalog()
	exec := NewExecutor(cat)

	// Create a table with a primary key
	err := exec.Execute("CREATE TABLE users (id int PRIMARY KEY, name text)")
	if err != nil {
		t.Fatalf("CREATE TABLE failed: %v", err)
	}

	// Verify table exists
	cls, found := cat.GetClassByName(catalog.PublicNamespaceOid, "users")
	if !found {
		t.Fatal("users table not found after creation")
	}
	tableOid := cls.Oid
	rowTypeOid := cls.Reltype

	// Verify row type exists
	rowType, found := cat.GetTypeByOid(rowTypeOid)
	if !found {
		t.Fatal("row type not found after table creation")
	}
	arrayTypeOid := rowType.Typarray

	// Verify array type exists
	_, found = cat.GetTypeByOid(arrayTypeOid)
	if !found {
		t.Fatal("array type not found after table creation")
	}

	// Verify attributes exist
	attrs := cat.GetAttributesByRelid(tableOid)
	if len(attrs) != 2 {
		t.Fatalf("expected 2 attributes, got %d", len(attrs))
	}

	// Verify index exists (for primary key)
	indexes := cat.GetIndexesByRelid(tableOid)
	if len(indexes) != 1 {
		t.Fatalf("expected 1 index for primary key, got %d", len(indexes))
	}

	// Now DROP the table
	err = exec.Execute("DROP TABLE users")
	if err != nil {
		t.Fatalf("DROP TABLE failed: %v", err)
	}

	// Verify table is gone
	_, found = cat.GetClassByName(catalog.PublicNamespaceOid, "users")
	if found {
		t.Error("users table should not exist after DROP TABLE")
	}

	// Verify row type is gone
	_, found = cat.GetTypeByOid(rowTypeOid)
	if found {
		t.Error("row type should not exist after DROP TABLE")
	}

	// Verify array type is gone
	_, found = cat.GetTypeByOid(arrayTypeOid)
	if found {
		t.Error("array type should not exist after DROP TABLE")
	}

	// Verify attributes are gone
	attrs = cat.GetAttributesByRelid(tableOid)
	if len(attrs) != 0 {
		t.Errorf("expected 0 attributes after DROP, got %d", len(attrs))
	}

	// Verify index is gone
	indexes = cat.GetIndexesByRelid(tableOid)
	if len(indexes) != 0 {
		t.Errorf("expected 0 indexes after DROP, got %d", len(indexes))
	}
}

// TestDropTableIfExists tests the IF EXISTS behavior.
// It verifies:
// - DROP nonexistent table fails without IF EXISTS
// - DROP IF EXISTS succeeds silently on nonexistent table
// - DROP IF EXISTS also works on existing tables
func TestDropTableIfExists(t *testing.T) {
	cat := catalog.NewCatalog()
	exec := NewExecutor(cat)

	// DROP nonexistent table should fail
	err := exec.Execute("DROP TABLE nonexistent")
	if err == nil {
		t.Fatal("DROP TABLE on nonexistent table should have failed")
	}

	// DROP IF EXISTS on nonexistent table should succeed silently
	err = exec.Execute("DROP TABLE IF EXISTS nonexistent")
	if err != nil {
		t.Fatalf("DROP TABLE IF EXISTS on nonexistent table failed: %v", err)
	}

	// Create a table
	err = exec.Execute("CREATE TABLE test_table (id int)")
	if err != nil {
		t.Fatalf("CREATE TABLE failed: %v", err)
	}

	// Verify it exists
	_, found := cat.GetClassByName(catalog.PublicNamespaceOid, "test_table")
	if !found {
		t.Fatal("test_table not found after creation")
	}

	// DROP IF EXISTS on existing table should work
	err = exec.Execute("DROP TABLE IF EXISTS test_table")
	if err != nil {
		t.Fatalf("DROP TABLE IF EXISTS on existing table failed: %v", err)
	}

	// Verify it's gone
	_, found = cat.GetClassByName(catalog.PublicNamespaceOid, "test_table")
	if found {
		t.Error("test_table should not exist after DROP TABLE IF EXISTS")
	}
}
