//go:build integration

// Package test provides integration tests that compare our DDL implementation
// against a real PostgreSQL instance using testcontainers.
package test

import (
	"testing"
)

// TestCreateTableComparison tests a simple CREATE TABLE statement.
func TestCreateTableComparison(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	pct := NewPGComparisonTest(t)
	defer pct.Close()

	// Simple CREATE TABLE
	ddl := `CREATE TABLE users (
		id INTEGER NOT NULL,
		name TEXT,
		email VARCHAR(255)
	)`

	pct.ExecuteAndCompare(ddl)
}

// TestCreateTableWithConstraintsComparison tests CREATE TABLE with various constraints.
func TestCreateTableWithConstraintsComparison(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	pct := NewPGComparisonTest(t)
	defer pct.Close()

	// CREATE TABLE with constraints
	ddl := `CREATE TABLE products (
		id INTEGER NOT NULL,
		name TEXT NOT NULL,
		price NUMERIC(10, 2),
		description TEXT,
		created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		CHECK (price >= 0)
	)`

	pct.ExecuteAndCompare(ddl)
}

// TestCreateMultipleTablesComparison tests creating multiple tables.
func TestCreateMultipleTablesComparison(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	pct := NewPGComparisonTest(t)
	defer pct.Close()

	// Create first table
	ddl1 := `CREATE TABLE categories (
		id INTEGER NOT NULL,
		name VARCHAR(100) NOT NULL
	)`
	pct.ExecuteAndCompare(ddl1)

	// Create second table
	ddl2 := `CREATE TABLE items (
		id INTEGER NOT NULL,
		category_id INTEGER,
		title TEXT NOT NULL,
		active BOOLEAN DEFAULT true
	)`
	pct.ExecuteAndCompare(ddl2)
}

// TestCreateTableWithPrimaryKey tests CREATE TABLE with PRIMARY KEY constraint.
func TestCreateTableWithPrimaryKey(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	pct := NewPGComparisonTest(t)
	defer pct.Close()

	// CREATE TABLE with PRIMARY KEY
	ddl := `CREATE TABLE orders (
		id INTEGER PRIMARY KEY,
		customer_name TEXT NOT NULL,
		total NUMERIC(12, 2)
	)`

	pct.ExecuteAndCompare(ddl)
}

// TestCreateTableWithUnique tests CREATE TABLE with UNIQUE constraint.
func TestCreateTableWithUnique(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	pct := NewPGComparisonTest(t)
	defer pct.Close()

	// CREATE TABLE with UNIQUE constraint
	ddl := `CREATE TABLE accounts (
		id INTEGER NOT NULL,
		username VARCHAR(50) UNIQUE,
		email VARCHAR(255) NOT NULL
	)`

	pct.ExecuteAndCompare(ddl)
}

// TestCreateTableWithMultipleChecks tests CREATE TABLE with multiple CHECK constraints.
func TestCreateTableWithMultipleChecks(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	pct := NewPGComparisonTest(t)
	defer pct.Close()

	// CREATE TABLE with multiple CHECK constraints
	ddl := `CREATE TABLE inventory (
		id INTEGER NOT NULL,
		quantity INTEGER,
		min_quantity INTEGER,
		max_quantity INTEGER,
		CHECK (quantity >= 0),
		CHECK (min_quantity <= max_quantity)
	)`

	pct.ExecuteAndCompare(ddl)
}

// TestCreateTableWithAllTypes tests CREATE TABLE with various data types.
func TestCreateTableWithAllTypes(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	pct := NewPGComparisonTest(t)
	defer pct.Close()

	// CREATE TABLE with various column types
	ddl := `CREATE TABLE all_types (
		col_bool BOOLEAN,
		col_int2 SMALLINT,
		col_int4 INTEGER,
		col_int8 BIGINT,
		col_float4 REAL,
		col_float8 DOUBLE PRECISION,
		col_numeric NUMERIC(15, 4),
		col_text TEXT,
		col_varchar VARCHAR(200),
		col_date DATE,
		col_timestamp TIMESTAMP,
		col_timestamptz TIMESTAMPTZ
	)`

	pct.ExecuteAndCompare(ddl)
}

// TestDetailedComparison demonstrates using the DetailedCompare method.
func TestDetailedComparison(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	pct := NewPGComparisonTest(t)
	defer pct.Close()

	// Create a table
	ddl := `CREATE TABLE test_detailed (
		id INTEGER NOT NULL,
		value TEXT
	)`

	// Execute in both
	if err := pct.ExecuteSQL(ddl); err != nil {
		t.Fatalf("PostgreSQL execution failed: %v", err)
	}
	if err := pct.ExecuteOurs(ddl); err != nil {
		t.Fatalf("Our execution failed: %v", err)
	}

	// Get detailed comparison
	results := pct.DetailedCompare()
	for _, result := range results {
		t.Logf("Table %s has differences: %v", result.TableName, result.Differences)
	}
}
