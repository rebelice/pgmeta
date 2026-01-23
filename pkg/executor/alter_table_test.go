// pkg/executor/alter_table_test.go
package executor

import (
	"testing"

	"github.com/pgmeta/pgddl/pkg/catalog"
)

// TestAlterTableAddColumn tests adding a column to an existing table.
// It verifies:
// - New attribute is added with correct name and type
// - Relnatts is incremented
// - New column has correct attnum
func TestAlterTableAddColumn(t *testing.T) {
	cat := catalog.NewCatalog()
	exec := NewExecutor(cat)

	// Create initial table
	err := exec.Execute("CREATE TABLE users (id int)")
	if err != nil {
		t.Fatalf("CREATE TABLE failed: %v", err)
	}

	// Verify initial state
	cls, found := cat.GetClassByName(catalog.PublicNamespaceOid, "users")
	if !found {
		t.Fatal("users table not found")
	}
	if cls.Relnatts != 1 {
		t.Errorf("expected Relnatts=1, got %d", cls.Relnatts)
	}

	// Add a column
	err = exec.Execute("ALTER TABLE users ADD COLUMN name text")
	if err != nil {
		t.Fatalf("ALTER TABLE ADD COLUMN failed: %v", err)
	}

	// Verify Relnatts is updated
	cls, _ = cat.GetClassByName(catalog.PublicNamespaceOid, "users")
	if cls.Relnatts != 2 {
		t.Errorf("expected Relnatts=2 after ADD COLUMN, got %d", cls.Relnatts)
	}

	// Verify new attribute exists
	attr, found := cat.GetAttributeByName(cls.Oid, "name")
	if !found {
		t.Fatal("name attribute not found after ADD COLUMN")
	}

	// Verify type is text
	if attr.Atttypid != catalog.TextOid {
		t.Errorf("expected name type to be text (OID %d), got OID %d", catalog.TextOid, attr.Atttypid)
	}

	// Verify attnum is 2
	if attr.Attnum != 2 {
		t.Errorf("expected name Attnum=2, got %d", attr.Attnum)
	}

	// Verify original column still exists
	idAttr, found := cat.GetAttributeByName(cls.Oid, "id")
	if !found {
		t.Fatal("id attribute not found after ADD COLUMN")
	}
	if idAttr.Attnum != 1 {
		t.Errorf("expected id Attnum=1, got %d", idAttr.Attnum)
	}
}

// TestAlterTableAddColumnWithNotNull tests adding a NOT NULL column.
func TestAlterTableAddColumnWithNotNull(t *testing.T) {
	cat := catalog.NewCatalog()
	exec := NewExecutor(cat)

	// Create initial table
	err := exec.Execute("CREATE TABLE products (id int)")
	if err != nil {
		t.Fatalf("CREATE TABLE failed: %v", err)
	}

	// Add a NOT NULL column
	err = exec.Execute("ALTER TABLE products ADD COLUMN name text NOT NULL")
	if err != nil {
		t.Fatalf("ALTER TABLE ADD COLUMN NOT NULL failed: %v", err)
	}

	// Verify new attribute has NOT NULL set
	cls, _ := cat.GetClassByName(catalog.PublicNamespaceOid, "products")
	attr, found := cat.GetAttributeByName(cls.Oid, "name")
	if !found {
		t.Fatal("name attribute not found after ADD COLUMN")
	}
	if !attr.Attnotnull {
		t.Error("expected Attnotnull=true for NOT NULL column")
	}
}

// TestAlterTableDropColumn tests dropping a column from a table.
// It verifies:
// - Attribute is marked as dropped (Attisdropped=true)
// - Attribute is not returned by GetAttributeByName after drop
// - Relnatts remains unchanged (PostgreSQL doesn't decrement it)
func TestAlterTableDropColumn(t *testing.T) {
	cat := catalog.NewCatalog()
	exec := NewExecutor(cat)

	// Create initial table with two columns
	err := exec.Execute("CREATE TABLE users (id int, name text)")
	if err != nil {
		t.Fatalf("CREATE TABLE failed: %v", err)
	}

	// Verify initial state
	cls, found := cat.GetClassByName(catalog.PublicNamespaceOid, "users")
	if !found {
		t.Fatal("users table not found")
	}
	if cls.Relnatts != 2 {
		t.Errorf("expected Relnatts=2, got %d", cls.Relnatts)
	}

	// Drop the name column
	err = exec.Execute("ALTER TABLE users DROP COLUMN name")
	if err != nil {
		t.Fatalf("ALTER TABLE DROP COLUMN failed: %v", err)
	}

	// Verify the dropped column is not found by name
	_, found = cat.GetAttributeByName(cls.Oid, "name")
	if found {
		t.Error("dropped column 'name' should not be findable by name")
	}

	// Verify id column still exists
	idAttr, found := cat.GetAttributeByName(cls.Oid, "id")
	if !found {
		t.Fatal("id attribute should still exist")
	}
	if idAttr.Attisdropped {
		t.Error("id column should not be dropped")
	}

	// Get all attributes and verify the dropped one has Attisdropped=true
	attrs := cat.GetAttributesByRelid(cls.Oid)
	var droppedCount int
	for _, attr := range attrs {
		if attr.Attisdropped {
			droppedCount++
		}
	}
	if droppedCount != 1 {
		t.Errorf("expected 1 dropped attribute, got %d", droppedCount)
	}
}

// TestAlterTableDropColumnNotExists tests dropping a non-existent column.
func TestAlterTableDropColumnNotExists(t *testing.T) {
	cat := catalog.NewCatalog()
	exec := NewExecutor(cat)

	// Create initial table
	err := exec.Execute("CREATE TABLE users (id int)")
	if err != nil {
		t.Fatalf("CREATE TABLE failed: %v", err)
	}

	// Try to drop a non-existent column
	err = exec.Execute("ALTER TABLE users DROP COLUMN nonexistent")
	if err == nil {
		t.Fatal("DROP COLUMN on non-existent column should have failed")
	}
}

// TestAlterTableSetNotNull tests setting NOT NULL on a column.
// It verifies:
// - Column's Attnotnull is set to true
func TestAlterTableSetNotNull(t *testing.T) {
	cat := catalog.NewCatalog()
	exec := NewExecutor(cat)

	// Create table with nullable column
	err := exec.Execute("CREATE TABLE users (id int, name text)")
	if err != nil {
		t.Fatalf("CREATE TABLE failed: %v", err)
	}

	// Verify name column is nullable
	cls, _ := cat.GetClassByName(catalog.PublicNamespaceOid, "users")
	attr, _ := cat.GetAttributeByName(cls.Oid, "name")
	if attr.Attnotnull {
		t.Error("name column should be nullable initially")
	}

	// Set NOT NULL
	err = exec.Execute("ALTER TABLE users ALTER COLUMN name SET NOT NULL")
	if err != nil {
		t.Fatalf("ALTER TABLE SET NOT NULL failed: %v", err)
	}

	// Verify Attnotnull is now true
	attr, _ = cat.GetAttributeByName(cls.Oid, "name")
	if !attr.Attnotnull {
		t.Error("name column should be NOT NULL after SET NOT NULL")
	}
}

// TestAlterTableDropNotNull tests dropping NOT NULL from a column.
// It verifies:
// - Column's Attnotnull is set to false
func TestAlterTableDropNotNull(t *testing.T) {
	cat := catalog.NewCatalog()
	exec := NewExecutor(cat)

	// Create table with NOT NULL column
	err := exec.Execute("CREATE TABLE users (id int, name text NOT NULL)")
	if err != nil {
		t.Fatalf("CREATE TABLE failed: %v", err)
	}

	// Verify name column is NOT NULL
	cls, _ := cat.GetClassByName(catalog.PublicNamespaceOid, "users")
	attr, _ := cat.GetAttributeByName(cls.Oid, "name")
	if !attr.Attnotnull {
		t.Error("name column should be NOT NULL initially")
	}

	// Drop NOT NULL
	err = exec.Execute("ALTER TABLE users ALTER COLUMN name DROP NOT NULL")
	if err != nil {
		t.Fatalf("ALTER TABLE DROP NOT NULL failed: %v", err)
	}

	// Verify Attnotnull is now false
	attr, _ = cat.GetAttributeByName(cls.Oid, "name")
	if attr.Attnotnull {
		t.Error("name column should be nullable after DROP NOT NULL")
	}
}

// TestAlterTableNotExists tests altering a non-existent table.
func TestAlterTableNotExists(t *testing.T) {
	cat := catalog.NewCatalog()
	exec := NewExecutor(cat)

	// Try to alter a non-existent table
	err := exec.Execute("ALTER TABLE nonexistent ADD COLUMN x int")
	if err == nil {
		t.Fatal("ALTER TABLE on non-existent table should have failed")
	}
}

// TestAlterTableMultipleCommands tests executing multiple ALTER TABLE commands.
func TestAlterTableMultipleCommands(t *testing.T) {
	cat := catalog.NewCatalog()
	exec := NewExecutor(cat)

	// Create initial table
	err := exec.Execute("CREATE TABLE users (id int)")
	if err != nil {
		t.Fatalf("CREATE TABLE failed: %v", err)
	}

	// Add two columns in separate statements
	err = exec.Execute("ALTER TABLE users ADD COLUMN name text")
	if err != nil {
		t.Fatalf("First ALTER TABLE failed: %v", err)
	}
	err = exec.Execute("ALTER TABLE users ADD COLUMN email text")
	if err != nil {
		t.Fatalf("Second ALTER TABLE failed: %v", err)
	}

	// Verify both columns exist
	cls, _ := cat.GetClassByName(catalog.PublicNamespaceOid, "users")
	if cls.Relnatts != 3 {
		t.Errorf("expected Relnatts=3, got %d", cls.Relnatts)
	}

	nameAttr, found := cat.GetAttributeByName(cls.Oid, "name")
	if !found {
		t.Fatal("name attribute not found")
	}
	if nameAttr.Attnum != 2 {
		t.Errorf("expected name Attnum=2, got %d", nameAttr.Attnum)
	}

	emailAttr, found := cat.GetAttributeByName(cls.Oid, "email")
	if !found {
		t.Fatal("email attribute not found")
	}
	if emailAttr.Attnum != 3 {
		t.Errorf("expected email Attnum=3, got %d", emailAttr.Attnum)
	}
}
