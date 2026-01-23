// Package test provides integration testing utilities for comparing
// our DDL implementation against a real PostgreSQL instance.
package test

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/pgmeta/pgddl/pkg/catalog"
	"github.com/pgmeta/pgddl/pkg/executor"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

// pgClassRow represents a row from pg_class for comparison.
type pgClassRow struct {
	Relname        string
	Relkind        string
	Relnatts       int16
	Relchecks      int16
	Relhasindex    bool
	Relhastriggers bool
	Relpersistence string
}

// pgAttributeRow represents a row from pg_attribute for comparison.
type pgAttributeRow struct {
	Attname    string
	Atttypid   uint32
	Attnum     int16
	Attnotnull bool
	Atthasdef  bool
	Attlen     int16
	Atttypmod  int32
}

// PGComparisonTest provides a framework for comparing DDL execution
// between a real PostgreSQL instance and our implementation.
type PGComparisonTest struct {
	container testcontainers.Container
	db        *sql.DB
	catalog   *catalog.Catalog
	executor  *executor.Executor
	t         *testing.T
	ctx       context.Context
}

// NewPGComparisonTest creates a new comparison test with a PostgreSQL container.
func NewPGComparisonTest(t *testing.T) *PGComparisonTest {
	t.Helper()

	ctx := context.Background()

	// Start PostgreSQL container
	pgContainer, err := postgres.Run(ctx,
		"postgres:16-alpine",
		postgres.WithDatabase("testdb"),
		postgres.WithUsername("testuser"),
		postgres.WithPassword("testpass"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(5*time.Minute),
		),
	)
	if err != nil {
		t.Fatalf("failed to start postgres container: %v", err)
	}

	// Get connection string
	connStr, err := pgContainer.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		pgContainer.Terminate(ctx)
		t.Fatalf("failed to get connection string: %v", err)
	}

	// Connect to the database
	db, err := sql.Open("postgres", connStr)
	if err != nil {
		pgContainer.Terminate(ctx)
		t.Fatalf("failed to connect to postgres: %v", err)
	}

	// Wait for the database to be ready
	for i := 0; i < 30; i++ {
		if err := db.Ping(); err == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}

	if err := db.Ping(); err != nil {
		db.Close()
		pgContainer.Terminate(ctx)
		t.Fatalf("database not ready: %v", err)
	}

	// Create our catalog and executor
	cat := catalog.NewCatalog()
	exec := executor.NewExecutor(cat)

	return &PGComparisonTest{
		container: pgContainer,
		db:        db,
		catalog:   cat,
		executor:  exec,
		t:         t,
		ctx:       ctx,
	}
}

// Close cleans up the test resources.
func (p *PGComparisonTest) Close() {
	if p.db != nil {
		p.db.Close()
	}
	if p.container != nil {
		p.container.Terminate(p.ctx)
	}
}

// ExecuteAndCompare executes DDL in both PostgreSQL and our implementation,
// then compares the resulting catalog entries.
func (p *PGComparisonTest) ExecuteAndCompare(ddl string) {
	p.t.Helper()

	// Execute in real PostgreSQL
	_, err := p.db.Exec(ddl)
	if err != nil {
		p.t.Fatalf("PostgreSQL execution failed: %v", err)
	}

	// Execute in our implementation
	err = p.executor.Execute(ddl)
	if err != nil {
		p.t.Fatalf("Our execution failed: %v", err)
	}

	// Compare results
	p.comparePgClass()
	p.comparePgAttribute()
}

// comparePgClass compares pg_class entries between PostgreSQL and our implementation.
func (p *PGComparisonTest) comparePgClass() {
	p.t.Helper()

	// Query PostgreSQL pg_class for user tables in public schema
	rows, err := p.db.Query(`
		SELECT c.relname, c.relkind::text, c.relnatts, c.relchecks,
		       c.relhasindex, c.relhastriggers, c.relpersistence::text
		FROM pg_class c
		JOIN pg_namespace n ON c.relnamespace = n.oid
		WHERE n.nspname = 'public' AND c.relkind = 'r'
		ORDER BY c.relname
	`)
	if err != nil {
		p.t.Fatalf("Failed to query pg_class: %v", err)
	}
	defer rows.Close()

	var pgRows []pgClassRow
	for rows.Next() {
		var row pgClassRow
		if err := rows.Scan(&row.Relname, &row.Relkind, &row.Relnatts,
			&row.Relchecks, &row.Relhasindex, &row.Relhastriggers,
			&row.Relpersistence); err != nil {
			p.t.Fatalf("Failed to scan pg_class row: %v", err)
		}
		pgRows = append(pgRows, row)
	}

	// Get our catalog's classes in public namespace
	ourClasses := p.catalog.GetClassesByNamespace(catalog.PublicNamespaceOid)

	// Sort our classes by name for comparison
	sort.Slice(ourClasses, func(i, j int) bool {
		return ourClasses[i].Relname < ourClasses[j].Relname
	})

	// Compare counts
	if len(pgRows) != len(ourClasses) {
		p.t.Errorf("pg_class count mismatch: PostgreSQL has %d, we have %d",
			len(pgRows), len(ourClasses))
		p.t.Logf("PostgreSQL tables: %v", getTableNames(pgRows))
		p.t.Logf("Our tables: %v", getOurTableNames(ourClasses))
		return
	}

	// Compare each entry
	for i, pgRow := range pgRows {
		ourClass := ourClasses[i]

		if pgRow.Relname != ourClass.Relname {
			p.t.Errorf("Table name mismatch at index %d: PostgreSQL=%q, ours=%q",
				i, pgRow.Relname, ourClass.Relname)
			continue
		}

		// Compare relnatts (number of user columns)
		if pgRow.Relnatts != ourClass.Relnatts {
			p.t.Errorf("Table %q relnatts mismatch: PostgreSQL=%d, ours=%d",
				pgRow.Relname, pgRow.Relnatts, ourClass.Relnatts)
		}

		// Compare relchecks
		if pgRow.Relchecks != ourClass.Relchecks {
			p.t.Errorf("Table %q relchecks mismatch: PostgreSQL=%d, ours=%d",
				pgRow.Relname, pgRow.Relchecks, ourClass.Relchecks)
		}

		// Compare relhasindex
		if pgRow.Relhasindex != ourClass.Relhasindex {
			p.t.Errorf("Table %q relhasindex mismatch: PostgreSQL=%v, ours=%v",
				pgRow.Relname, pgRow.Relhasindex, ourClass.Relhasindex)
		}

		// Compare relpersistence
		expectedPersistence := string(ourClass.Relpersistence)
		if pgRow.Relpersistence != expectedPersistence {
			p.t.Errorf("Table %q relpersistence mismatch: PostgreSQL=%q, ours=%q",
				pgRow.Relname, pgRow.Relpersistence, expectedPersistence)
		}
	}
}

// comparePgAttribute compares pg_attribute entries between PostgreSQL and our implementation.
func (p *PGComparisonTest) comparePgAttribute() {
	p.t.Helper()

	// Query PostgreSQL pg_attribute for user columns in public schema tables
	rows, err := p.db.Query(`
		SELECT c.relname, a.attname, a.atttypid::int, a.attnum,
		       a.attnotnull, a.atthasdef, a.attlen, a.atttypmod
		FROM pg_attribute a
		JOIN pg_class c ON a.attrelid = c.oid
		JOIN pg_namespace n ON c.relnamespace = n.oid
		WHERE n.nspname = 'public'
		  AND c.relkind = 'r'
		  AND a.attnum > 0
		  AND NOT a.attisdropped
		ORDER BY c.relname, a.attnum
	`)
	if err != nil {
		p.t.Fatalf("Failed to query pg_attribute: %v", err)
	}
	defer rows.Close()

	// Group by table name
	pgAttrsByTable := make(map[string][]pgAttributeRow)
	for rows.Next() {
		var tableName string
		var row pgAttributeRow
		if err := rows.Scan(&tableName, &row.Attname, &row.Atttypid, &row.Attnum,
			&row.Attnotnull, &row.Atthasdef, &row.Attlen, &row.Atttypmod); err != nil {
			p.t.Fatalf("Failed to scan pg_attribute row: %v", err)
		}
		pgAttrsByTable[tableName] = append(pgAttrsByTable[tableName], row)
	}

	// Get our catalog's classes in public namespace
	ourClasses := p.catalog.GetClassesByNamespace(catalog.PublicNamespaceOid)

	// Compare attributes for each table
	for _, ourClass := range ourClasses {
		pgAttrs, ok := pgAttrsByTable[ourClass.Relname]
		if !ok {
			p.t.Errorf("Table %q exists in our catalog but not in PostgreSQL pg_attribute query",
				ourClass.Relname)
			continue
		}

		ourAttrs := p.catalog.GetAttributesByRelid(ourClass.Oid)

		// Filter out system columns (attnum < 0) and dropped columns
		var userAttrs []*catalog.PgAttribute
		for _, attr := range ourAttrs {
			if attr.Attnum > 0 && !attr.Attisdropped {
				userAttrs = append(userAttrs, attr)
			}
		}

		// Sort by attnum
		sort.Slice(userAttrs, func(i, j int) bool {
			return userAttrs[i].Attnum < userAttrs[j].Attnum
		})

		if len(pgAttrs) != len(userAttrs) {
			p.t.Errorf("Table %q attribute count mismatch: PostgreSQL=%d, ours=%d",
				ourClass.Relname, len(pgAttrs), len(userAttrs))
			continue
		}

		for i, pgAttr := range pgAttrs {
			ourAttr := userAttrs[i]

			if pgAttr.Attname != ourAttr.Attname {
				p.t.Errorf("Table %q column %d name mismatch: PostgreSQL=%q, ours=%q",
					ourClass.Relname, i+1, pgAttr.Attname, ourAttr.Attname)
				continue
			}

			if pgAttr.Attnum != ourAttr.Attnum {
				p.t.Errorf("Table %q column %q attnum mismatch: PostgreSQL=%d, ours=%d",
					ourClass.Relname, pgAttr.Attname, pgAttr.Attnum, ourAttr.Attnum)
			}

			if pgAttr.Attnotnull != ourAttr.Attnotnull {
				p.t.Errorf("Table %q column %q attnotnull mismatch: PostgreSQL=%v, ours=%v",
					ourClass.Relname, pgAttr.Attname, pgAttr.Attnotnull, ourAttr.Attnotnull)
			}

			if pgAttr.Atthasdef != ourAttr.Atthasdef {
				p.t.Errorf("Table %q column %q atthasdef mismatch: PostgreSQL=%v, ours=%v",
					ourClass.Relname, pgAttr.Attname, pgAttr.Atthasdef, ourAttr.Atthasdef)
			}

			// Note: We don't compare atttypid directly because OIDs may differ
			// between PostgreSQL and our implementation. Instead, we compare
			// type properties through attlen and atttypmod.
			if pgAttr.Attlen != ourAttr.Attlen {
				p.t.Errorf("Table %q column %q attlen mismatch: PostgreSQL=%d, ours=%d",
					ourClass.Relname, pgAttr.Attname, pgAttr.Attlen, ourAttr.Attlen)
			}

			if pgAttr.Atttypmod != ourAttr.Atttypmod {
				p.t.Errorf("Table %q column %q atttypmod mismatch: PostgreSQL=%d, ours=%d",
					ourClass.Relname, pgAttr.Attname, pgAttr.Atttypmod, ourAttr.Atttypmod)
			}
		}
	}
}

// Helper functions

func getTableNames(rows []pgClassRow) []string {
	names := make([]string, len(rows))
	for i, row := range rows {
		names[i] = row.Relname
	}
	return names
}

func getOurTableNames(classes []*catalog.PgClass) []string {
	names := make([]string, len(classes))
	for i, c := range classes {
		names[i] = c.Relname
	}
	return names
}

// DB returns the database connection for custom queries.
func (p *PGComparisonTest) DB() *sql.DB {
	return p.db
}

// Catalog returns our catalog for custom assertions.
func (p *PGComparisonTest) Catalog() *catalog.Catalog {
	return p.catalog
}

// Executor returns our executor for custom operations.
func (p *PGComparisonTest) Executor() *executor.Executor {
	return p.executor
}

// ExecuteSQL executes SQL only in PostgreSQL (for setup).
func (p *PGComparisonTest) ExecuteSQL(sql string) error {
	_, err := p.db.Exec(sql)
	return err
}

// ExecuteOurs executes DDL only in our implementation (for setup).
func (p *PGComparisonTest) ExecuteOurs(ddl string) error {
	return p.executor.Execute(ddl)
}

// CompareResult holds comparison results for more detailed analysis.
type CompareResult struct {
	TableName   string
	Differences []string
}

// DetailedCompare performs a detailed comparison and returns structured results.
func (p *PGComparisonTest) DetailedCompare() []CompareResult {
	var results []CompareResult

	// Get our catalog's classes in public namespace
	ourClasses := p.catalog.GetClassesByNamespace(catalog.PublicNamespaceOid)

	for _, ourClass := range ourClasses {
		result := CompareResult{TableName: ourClass.Relname}

		// Query PostgreSQL for this specific table
		row := p.db.QueryRow(`
			SELECT c.relnatts, c.relchecks, c.relhasindex
			FROM pg_class c
			JOIN pg_namespace n ON c.relnamespace = n.oid
			WHERE n.nspname = 'public' AND c.relname = $1 AND c.relkind = 'r'
		`, ourClass.Relname)

		var pgRelnatts int16
		var pgRelchecks int16
		var pgRelhasindex bool

		if err := row.Scan(&pgRelnatts, &pgRelchecks, &pgRelhasindex); err != nil {
			if err == sql.ErrNoRows {
				result.Differences = append(result.Differences,
					fmt.Sprintf("table exists in our catalog but not in PostgreSQL"))
			} else {
				result.Differences = append(result.Differences,
					fmt.Sprintf("error querying PostgreSQL: %v", err))
			}
			results = append(results, result)
			continue
		}

		if pgRelnatts != ourClass.Relnatts {
			result.Differences = append(result.Differences,
				fmt.Sprintf("relnatts: pg=%d, ours=%d", pgRelnatts, ourClass.Relnatts))
		}

		if pgRelchecks != ourClass.Relchecks {
			result.Differences = append(result.Differences,
				fmt.Sprintf("relchecks: pg=%d, ours=%d", pgRelchecks, ourClass.Relchecks))
		}

		if pgRelhasindex != ourClass.Relhasindex {
			result.Differences = append(result.Differences,
				fmt.Sprintf("relhasindex: pg=%v, ours=%v", pgRelhasindex, ourClass.Relhasindex))
		}

		if len(result.Differences) > 0 {
			results = append(results, result)
		}
	}

	return results
}
