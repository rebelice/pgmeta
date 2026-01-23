// pkg/executor/create_index_test.go
package executor

import (
	"testing"

	"github.com/pgmeta/pgddl/pkg/catalog"
)

// TestCreateIndex tests creating a simple index on a table column.
// It verifies:
// - pg_class entry with Relkind='i' for the index
// - pg_index entry with correct Indkey pointing to the column
// - Table's Relhasindex is set to true
// - Dependency is recorded from index to table
func TestCreateIndex(t *testing.T) {
	cat := catalog.NewCatalog()
	exec := NewExecutor(cat)

	// First create a table
	err := exec.Execute("CREATE TABLE users (id int, name text, email text)")
	if err != nil {
		t.Fatalf("CREATE TABLE failed: %v", err)
	}

	// Get the table to verify later
	tableCls, found := cat.GetClassByName(catalog.PublicNamespaceOid, "users")
	if !found {
		t.Fatal("users table not found")
	}

	// Create an index on the name column
	err = exec.Execute("CREATE INDEX idx_users_name ON users (name)")
	if err != nil {
		t.Fatalf("CREATE INDEX failed: %v", err)
	}

	// Verify pg_class entry for the index
	indexCls, found := cat.GetClassByName(catalog.PublicNamespaceOid, "idx_users_name")
	if !found {
		t.Fatal("idx_users_name index not found in pg_class")
	}

	// Verify Relkind is 'i' (index)
	if indexCls.Relkind != catalog.RelKindIndex {
		t.Errorf("expected index Relkind='i', got '%c'", indexCls.Relkind)
	}

	// Verify Relnatts is 1 (one column in the index)
	if indexCls.Relnatts != 1 {
		t.Errorf("expected index Relnatts=1, got %d", indexCls.Relnatts)
	}

	// Verify pg_index entry
	idx, found := cat.GetIndexByOid(indexCls.Oid)
	if !found {
		t.Fatal("pg_index entry not found for idx_users_name")
	}

	// Verify Indrelid points to the table
	if idx.Indrelid != tableCls.Oid {
		t.Errorf("expected Indrelid=%d (users table), got %d", tableCls.Oid, idx.Indrelid)
	}

	// Verify Indexrelid matches the index pg_class OID
	if idx.Indexrelid != indexCls.Oid {
		t.Errorf("expected Indexrelid=%d, got %d", indexCls.Oid, idx.Indexrelid)
	}

	// Verify Indkey points to the 'name' column (attnum=2)
	if len(idx.Indkey) != 1 {
		t.Fatalf("expected Indkey length=1, got %d", len(idx.Indkey))
	}
	// name is the second column, so attnum=2
	if idx.Indkey[0] != 2 {
		t.Errorf("expected Indkey[0]=2 (name column), got %d", idx.Indkey[0])
	}

	// Verify Indisunique is false (not a unique index)
	if idx.Indisunique {
		t.Error("expected Indisunique=false for non-unique index")
	}

	// Verify Indisprimary is false
	if idx.Indisprimary {
		t.Error("expected Indisprimary=false")
	}

	// Verify Indnatts and Indnkeyatts
	if idx.Indnatts != 1 {
		t.Errorf("expected Indnatts=1, got %d", idx.Indnatts)
	}
	if idx.Indnkeyatts != 1 {
		t.Errorf("expected Indnkeyatts=1, got %d", idx.Indnkeyatts)
	}

	// Verify table's Relhasindex is true
	tableCls, _ = cat.GetClassByOid(tableCls.Oid)
	if !tableCls.Relhasindex {
		t.Error("expected table Relhasindex=true after creating index")
	}

	// Verify dependency is recorded (index depends on table)
	deps := cat.GetDependsByDepender(catalog.PgClassOid, indexCls.Oid)
	foundTableDep := false
	for _, dep := range deps {
		if dep.Refclassid == catalog.PgClassOid && dep.Refobjid == tableCls.Oid {
			foundTableDep = true
			// Verify it's an auto dependency (dropped with table)
			if dep.Deptype != catalog.DepAuto {
				t.Errorf("expected DepAuto dependency type, got '%c'", dep.Deptype)
			}
			break
		}
	}
	if !foundTableDep {
		t.Error("expected dependency from index to table not found")
	}
}

// TestCreateUniqueIndex tests creating a UNIQUE index.
// It verifies:
// - Indisunique=true in pg_index
func TestCreateUniqueIndex(t *testing.T) {
	cat := catalog.NewCatalog()
	exec := NewExecutor(cat)

	// Create a table
	err := exec.Execute("CREATE TABLE products (id int, sku text)")
	if err != nil {
		t.Fatalf("CREATE TABLE failed: %v", err)
	}

	// Create a unique index
	err = exec.Execute("CREATE UNIQUE INDEX idx_products_sku ON products (sku)")
	if err != nil {
		t.Fatalf("CREATE UNIQUE INDEX failed: %v", err)
	}

	// Verify the index exists
	indexCls, found := cat.GetClassByName(catalog.PublicNamespaceOid, "idx_products_sku")
	if !found {
		t.Fatal("idx_products_sku index not found in pg_class")
	}

	// Verify pg_index entry
	idx, found := cat.GetIndexByOid(indexCls.Oid)
	if !found {
		t.Fatal("pg_index entry not found for idx_products_sku")
	}

	// Verify Indisunique is true
	if !idx.Indisunique {
		t.Error("expected Indisunique=true for UNIQUE index")
	}

	// Verify Indisprimary is false (it's not a primary key)
	if idx.Indisprimary {
		t.Error("expected Indisprimary=false for UNIQUE index (not PK)")
	}
}

// TestCreateIndexIfNotExists tests the IF NOT EXISTS behavior:
// - First create succeeds
// - Duplicate create fails
// - IF NOT EXISTS succeeds silently
func TestCreateIndexIfNotExists(t *testing.T) {
	cat := catalog.NewCatalog()
	exec := NewExecutor(cat)

	// Create a table
	err := exec.Execute("CREATE TABLE items (id int, name text)")
	if err != nil {
		t.Fatalf("CREATE TABLE failed: %v", err)
	}

	// First create should succeed
	err = exec.Execute("CREATE INDEX idx_items_name ON items (name)")
	if err != nil {
		t.Fatalf("first CREATE INDEX failed: %v", err)
	}

	// Verify index exists
	_, found := cat.GetClassByName(catalog.PublicNamespaceOid, "idx_items_name")
	if !found {
		t.Fatal("idx_items_name not found after first create")
	}

	// Duplicate create should fail
	err = exec.Execute("CREATE INDEX idx_items_name ON items (name)")
	if err == nil {
		t.Fatal("duplicate CREATE INDEX should have failed")
	}

	// IF NOT EXISTS should succeed silently
	err = exec.Execute("CREATE INDEX IF NOT EXISTS idx_items_name ON items (name)")
	if err != nil {
		t.Fatalf("CREATE INDEX IF NOT EXISTS failed: %v", err)
	}
}

// TestCreateIndexMultiColumn tests creating an index on multiple columns.
func TestCreateIndexMultiColumn(t *testing.T) {
	cat := catalog.NewCatalog()
	exec := NewExecutor(cat)

	// Create a table
	err := exec.Execute("CREATE TABLE orders (id int, customer_id int, order_date text)")
	if err != nil {
		t.Fatalf("CREATE TABLE failed: %v", err)
	}

	// Create an index on multiple columns
	err = exec.Execute("CREATE INDEX idx_orders_customer_date ON orders (customer_id, order_date)")
	if err != nil {
		t.Fatalf("CREATE INDEX failed: %v", err)
	}

	// Verify the index exists
	indexCls, found := cat.GetClassByName(catalog.PublicNamespaceOid, "idx_orders_customer_date")
	if !found {
		t.Fatal("idx_orders_customer_date index not found in pg_class")
	}

	// Verify Relnatts is 2
	if indexCls.Relnatts != 2 {
		t.Errorf("expected index Relnatts=2, got %d", indexCls.Relnatts)
	}

	// Verify pg_index entry
	idx, found := cat.GetIndexByOid(indexCls.Oid)
	if !found {
		t.Fatal("pg_index entry not found")
	}

	// Verify Indkey has two entries
	if len(idx.Indkey) != 2 {
		t.Fatalf("expected Indkey length=2, got %d", len(idx.Indkey))
	}

	// customer_id is attnum=2, order_date is attnum=3
	if idx.Indkey[0] != 2 {
		t.Errorf("expected Indkey[0]=2 (customer_id), got %d", idx.Indkey[0])
	}
	if idx.Indkey[1] != 3 {
		t.Errorf("expected Indkey[1]=3 (order_date), got %d", idx.Indkey[1])
	}

	// Verify Indnatts
	if idx.Indnatts != 2 {
		t.Errorf("expected Indnatts=2, got %d", idx.Indnatts)
	}
}

// TestCreateIndexOnNonexistentTable tests that CREATE INDEX fails on a nonexistent table.
func TestCreateIndexOnNonexistentTable(t *testing.T) {
	cat := catalog.NewCatalog()
	exec := NewExecutor(cat)

	// Try to create an index on a nonexistent table
	err := exec.Execute("CREATE INDEX idx_test ON nonexistent_table (col)")
	if err == nil {
		t.Fatal("CREATE INDEX on nonexistent table should have failed")
	}
}

// TestCreateIndexOnNonexistentColumn tests that CREATE INDEX fails on a nonexistent column.
func TestCreateIndexOnNonexistentColumn(t *testing.T) {
	cat := catalog.NewCatalog()
	exec := NewExecutor(cat)

	// Create a table
	err := exec.Execute("CREATE TABLE test_table (id int)")
	if err != nil {
		t.Fatalf("CREATE TABLE failed: %v", err)
	}

	// Try to create an index on a nonexistent column
	err = exec.Execute("CREATE INDEX idx_test ON test_table (nonexistent_col)")
	if err == nil {
		t.Fatal("CREATE INDEX on nonexistent column should have failed")
	}
}
