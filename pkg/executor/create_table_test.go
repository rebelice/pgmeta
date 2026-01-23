// pkg/executor/create_table_test.go
package executor

import (
	"testing"

	"github.com/pgmeta/pgddl/pkg/catalog"
)

// TestCreateSimpleTable tests creating a simple table "users (id int, name text)".
// It verifies:
// - pg_class entry with Relkind='r' and Relnatts=2
// - 2 attributes with correct names and types
// - Row type created for the table
func TestCreateSimpleTable(t *testing.T) {
	cat := catalog.NewCatalog()
	exec := NewExecutor(cat)

	// Execute CREATE TABLE
	err := exec.Execute("CREATE TABLE users (id int, name text)")
	if err != nil {
		t.Fatalf("CREATE TABLE failed: %v", err)
	}

	// Verify pg_class entry exists
	cls, found := cat.GetClassByName(catalog.PublicNamespaceOid, "users")
	if !found {
		t.Fatal("users table not found in pg_class")
	}

	// Verify Relkind is 'r' (ordinary table)
	if cls.Relkind != catalog.RelKindRelation {
		t.Errorf("expected Relkind='r', got '%c'", cls.Relkind)
	}

	// Verify Relnatts is 2
	if cls.Relnatts != 2 {
		t.Errorf("expected Relnatts=2, got %d", cls.Relnatts)
	}

	// Verify attributes
	attrs := cat.GetAttributesByRelid(cls.Oid)
	if len(attrs) != 2 {
		t.Fatalf("expected 2 attributes, got %d", len(attrs))
	}

	// Find id and name attributes
	var idAttr, nameAttr *catalog.PgAttribute
	for _, attr := range attrs {
		if attr.Attname == "id" {
			idAttr = attr
		}
		if attr.Attname == "name" {
			nameAttr = attr
		}
	}

	if idAttr == nil {
		t.Fatal("id attribute not found")
	}
	if nameAttr == nil {
		t.Fatal("name attribute not found")
	}

	// Verify id is int4 type
	if idAttr.Atttypid != catalog.Int4Oid {
		t.Errorf("expected id type to be int4 (OID %d), got OID %d", catalog.Int4Oid, idAttr.Atttypid)
	}

	// Verify name is text type
	if nameAttr.Atttypid != catalog.TextOid {
		t.Errorf("expected name type to be text (OID %d), got OID %d", catalog.TextOid, nameAttr.Atttypid)
	}

	// Verify attribute numbers
	if idAttr.Attnum != 1 {
		t.Errorf("expected id Attnum=1, got %d", idAttr.Attnum)
	}
	if nameAttr.Attnum != 2 {
		t.Errorf("expected name Attnum=2, got %d", nameAttr.Attnum)
	}

	// Verify row type was created (Reltype should point to a valid type)
	if cls.Reltype == catalog.InvalidOid {
		t.Error("Reltype should not be InvalidOid - row type not created")
	}

	// Verify the row type exists in pg_type
	rowType, found := cat.GetTypeByOid(cls.Reltype)
	if !found {
		t.Fatalf("row type (OID %d) not found in pg_type", cls.Reltype)
	}

	// Verify row type properties
	if rowType.Typtype != catalog.TypeTypeComposite {
		t.Errorf("expected row type Typtype='c', got '%c'", rowType.Typtype)
	}
	if rowType.Typcategory != 'C' {
		t.Errorf("expected row type Typcategory='C', got '%c'", rowType.Typcategory)
	}
	if rowType.Typname != "users" {
		t.Errorf("expected row type Typname='users', got '%s'", rowType.Typname)
	}
}

// TestCreateTableIfNotExists tests the IF NOT EXISTS behavior:
// - First create succeeds
// - Duplicate create fails
// - IF NOT EXISTS succeeds silently
func TestCreateTableIfNotExists(t *testing.T) {
	cat := catalog.NewCatalog()
	exec := NewExecutor(cat)

	// First create should succeed
	err := exec.Execute("CREATE TABLE test_table (id int)")
	if err != nil {
		t.Fatalf("first CREATE TABLE failed: %v", err)
	}

	// Verify table exists
	_, found := cat.GetClassByName(catalog.PublicNamespaceOid, "test_table")
	if !found {
		t.Fatal("test_table not found after first create")
	}

	// Duplicate create should fail
	err = exec.Execute("CREATE TABLE test_table (id int)")
	if err == nil {
		t.Fatal("duplicate CREATE TABLE should have failed")
	}

	// IF NOT EXISTS should succeed silently
	err = exec.Execute("CREATE TABLE IF NOT EXISTS test_table (id int)")
	if err != nil {
		t.Fatalf("CREATE TABLE IF NOT EXISTS failed: %v", err)
	}
}
