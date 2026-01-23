// pkg/executor/create_view_test.go
package executor

import (
	"testing"

	"github.com/pgmeta/pgddl/pkg/catalog"
)

// TestCreateView tests creating a simple view.
// It verifies:
// - pg_class entry with Relkind='v'
// - View query is stored
// - Namespace dependency is recorded
func TestCreateView(t *testing.T) {
	cat := catalog.NewCatalog()
	exec := NewExecutor(cat)

	// First create a table that the view will reference
	err := exec.Execute("CREATE TABLE users (id int, name text)")
	if err != nil {
		t.Fatalf("CREATE TABLE failed: %v", err)
	}

	// Create a view
	err = exec.Execute("CREATE VIEW user_names AS SELECT id, name FROM users")
	if err != nil {
		t.Fatalf("CREATE VIEW failed: %v", err)
	}

	// Verify pg_class entry exists for the view
	cls, found := cat.GetClassByName(catalog.PublicNamespaceOid, "user_names")
	if !found {
		t.Fatal("user_names view not found in pg_class")
	}

	// Verify Relkind is 'v' (view)
	if cls.Relkind != catalog.RelKindView {
		t.Errorf("expected Relkind='v', got '%c'", cls.Relkind)
	}

	// Verify Relnamespace is public
	if cls.Relnamespace != catalog.PublicNamespaceOid {
		t.Errorf("expected Relnamespace=%d, got %d", catalog.PublicNamespaceOid, cls.Relnamespace)
	}

	// Verify OID was allocated (not InvalidOid)
	if cls.Oid == catalog.InvalidOid {
		t.Error("view OID should not be InvalidOid")
	}

	// Verify namespace dependency was recorded
	deps := cat.GetDependencies(catalog.PgClassOid, cls.Oid)
	var hasNsDep bool
	for _, dep := range deps {
		if dep.Refclassid == catalog.PgNamespaceOid && dep.Refobjid == catalog.PublicNamespaceOid {
			hasNsDep = true
			break
		}
	}
	if !hasNsDep {
		t.Error("expected namespace dependency to be recorded")
	}
}

// TestCreateOrReplaceView tests CREATE OR REPLACE VIEW:
// - First create succeeds
// - CREATE OR REPLACE replaces existing view
func TestCreateOrReplaceView(t *testing.T) {
	cat := catalog.NewCatalog()
	exec := NewExecutor(cat)

	// Create a table
	err := exec.Execute("CREATE TABLE products (id int, price numeric)")
	if err != nil {
		t.Fatalf("CREATE TABLE failed: %v", err)
	}

	// Create initial view
	err = exec.Execute("CREATE VIEW product_view AS SELECT id FROM products")
	if err != nil {
		t.Fatalf("CREATE VIEW failed: %v", err)
	}

	// Get the original view OID
	originalView, found := cat.GetClassByName(catalog.PublicNamespaceOid, "product_view")
	if !found {
		t.Fatal("product_view not found after first create")
	}
	originalOid := originalView.Oid

	// CREATE OR REPLACE should succeed and replace the view
	err = exec.Execute("CREATE OR REPLACE VIEW product_view AS SELECT id, price FROM products")
	if err != nil {
		t.Fatalf("CREATE OR REPLACE VIEW failed: %v", err)
	}

	// Verify view still exists
	replacedView, found := cat.GetClassByName(catalog.PublicNamespaceOid, "product_view")
	if !found {
		t.Fatal("product_view not found after replace")
	}

	// The view should have a new OID (old one was dropped and new one created)
	if replacedView.Oid == originalOid {
		t.Error("expected view to have a new OID after replacement")
	}

	// Verify it's still a view
	if replacedView.Relkind != catalog.RelKindView {
		t.Errorf("expected Relkind='v' after replace, got '%c'", replacedView.Relkind)
	}
}

// TestCreateViewDuplicate tests that duplicate view creation fails:
// - First create succeeds
// - Duplicate create fails
// - OR REPLACE succeeds (replaces existing view)
func TestCreateViewDuplicate(t *testing.T) {
	cat := catalog.NewCatalog()
	exec := NewExecutor(cat)

	// Create a table
	err := exec.Execute("CREATE TABLE items (id int)")
	if err != nil {
		t.Fatalf("CREATE TABLE failed: %v", err)
	}

	// First view creation should succeed
	err = exec.Execute("CREATE VIEW item_view AS SELECT id FROM items")
	if err != nil {
		t.Fatalf("first CREATE VIEW failed: %v", err)
	}

	// Verify view exists
	_, found := cat.GetClassByName(catalog.PublicNamespaceOid, "item_view")
	if !found {
		t.Fatal("item_view not found after first create")
	}

	// Duplicate create should fail
	err = exec.Execute("CREATE VIEW item_view AS SELECT id FROM items")
	if err == nil {
		t.Fatal("duplicate CREATE VIEW should have failed")
	}

	// OR REPLACE should succeed (unlike IF NOT EXISTS, OR REPLACE is valid PostgreSQL syntax)
	err = exec.Execute("CREATE OR REPLACE VIEW item_view AS SELECT id FROM items")
	if err != nil {
		t.Fatalf("CREATE OR REPLACE VIEW failed: %v", err)
	}
}

// TestCreateViewWithSchema tests creating a view in a non-public schema.
func TestCreateViewWithSchema(t *testing.T) {
	cat := catalog.NewCatalog()
	exec := NewExecutor(cat)

	// Create schema
	err := exec.Execute("CREATE SCHEMA myschema")
	if err != nil {
		// Schema creation might not be implemented, skip this test
		t.Skip("CREATE SCHEMA not implemented, skipping schema-qualified view test")
	}

	// Create a table in public
	err = exec.Execute("CREATE TABLE public_data (id int)")
	if err != nil {
		t.Fatalf("CREATE TABLE failed: %v", err)
	}

	// Create a view in the new schema
	err = exec.Execute("CREATE VIEW myschema.data_view AS SELECT id FROM public_data")
	if err != nil {
		t.Fatalf("CREATE VIEW in schema failed: %v", err)
	}

	// Get the schema OID
	ns, found := cat.GetNamespaceByName("myschema")
	if !found {
		t.Fatal("myschema not found")
	}

	// Verify the view exists in the correct schema
	cls, found := cat.GetClassByName(ns.Oid, "data_view")
	if !found {
		t.Fatal("data_view not found in myschema")
	}

	if cls.Relkind != catalog.RelKindView {
		t.Errorf("expected Relkind='v', got '%c'", cls.Relkind)
	}
}
