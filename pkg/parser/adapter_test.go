package parser

import "testing"

func TestParseCreateTable(t *testing.T) {
	p := NewParser()

	stmts, err := p.Parse("CREATE TABLE users (id int, name text)")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	if len(stmts) != 1 {
		t.Fatalf("expected 1 statement, got %d", len(stmts))
	}

	create, ok := stmts[0].(*CreateTableStmt)
	if !ok {
		t.Fatalf("expected CreateTableStmt, got %T", stmts[0])
	}

	if create.TableName != "users" {
		t.Errorf("expected users, got %s", create.TableName)
	}

	if len(create.Columns) != 2 {
		t.Errorf("expected 2 columns, got %d", len(create.Columns))
	}
}

func TestParseCreateTableWithSchema(t *testing.T) {
	p := NewParser()

	stmts, err := p.Parse("CREATE TABLE myschema.users (id int)")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	if len(stmts) != 1 {
		t.Fatalf("expected 1 statement, got %d", len(stmts))
	}

	create, ok := stmts[0].(*CreateTableStmt)
	if !ok {
		t.Fatalf("expected CreateTableStmt, got %T", stmts[0])
	}

	if create.SchemaName != "myschema" {
		t.Errorf("expected myschema, got %s", create.SchemaName)
	}

	if create.TableName != "users" {
		t.Errorf("expected users, got %s", create.TableName)
	}
}

func TestParseCreateTableIfNotExists(t *testing.T) {
	p := NewParser()

	stmts, err := p.Parse("CREATE TABLE IF NOT EXISTS users (id int)")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	create, ok := stmts[0].(*CreateTableStmt)
	if !ok {
		t.Fatalf("expected CreateTableStmt, got %T", stmts[0])
	}

	if !create.IfNotExists {
		t.Error("expected IfNotExists to be true")
	}
}

func TestParseCreateTableUnlogged(t *testing.T) {
	p := NewParser()

	stmts, err := p.Parse("CREATE UNLOGGED TABLE logs (id int)")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	create, ok := stmts[0].(*CreateTableStmt)
	if !ok {
		t.Fatalf("expected CreateTableStmt, got %T", stmts[0])
	}

	if !create.Unlogged {
		t.Error("expected Unlogged to be true")
	}
}

func TestParseCreateTableTemporary(t *testing.T) {
	p := NewParser()

	stmts, err := p.Parse("CREATE TEMP TABLE temp_data (id int)")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	create, ok := stmts[0].(*CreateTableStmt)
	if !ok {
		t.Fatalf("expected CreateTableStmt, got %T", stmts[0])
	}

	if !create.Temporary {
		t.Error("expected Temporary to be true")
	}
}

func TestParseColumnTypes(t *testing.T) {
	p := NewParser()

	stmts, err := p.Parse("CREATE TABLE t (a int, b varchar(100), c numeric(10,2), d int[])")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	create := stmts[0].(*CreateTableStmt)

	if len(create.Columns) != 4 {
		t.Fatalf("expected 4 columns, got %d", len(create.Columns))
	}

	// Check column a
	if create.Columns[0].Name != "a" {
		t.Errorf("expected column name 'a', got '%s'", create.Columns[0].Name)
	}
	if create.Columns[0].TypeName.Name != "int4" && create.Columns[0].TypeName.Name != "int" {
		t.Errorf("expected type int or int4, got %s", create.Columns[0].TypeName.Name)
	}

	// Check column b (varchar with length)
	if create.Columns[1].Name != "b" {
		t.Errorf("expected column name 'b', got '%s'", create.Columns[1].Name)
	}

	// Check column d (array type)
	if create.Columns[3].Name != "d" {
		t.Errorf("expected column name 'd', got '%s'", create.Columns[3].Name)
	}
	if !create.Columns[3].TypeName.IsArray {
		t.Error("expected column d to be an array type")
	}
}

func TestParseColumnConstraints(t *testing.T) {
	p := NewParser()

	stmts, err := p.Parse("CREATE TABLE t (id int PRIMARY KEY, name text NOT NULL, email text UNIQUE)")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	create := stmts[0].(*CreateTableStmt)

	if len(create.Columns) != 3 {
		t.Fatalf("expected 3 columns, got %d", len(create.Columns))
	}

	// Check that id has PRIMARY KEY constraint
	foundPK := false
	for _, c := range create.Columns[0].Constraints {
		if c.Type == ConstraintPrimaryKey {
			foundPK = true
			break
		}
	}
	if !foundPK {
		t.Error("expected id to have PRIMARY KEY constraint")
	}

	// Check that name has NOT NULL constraint
	if !create.Columns[1].NotNull {
		t.Error("expected name to have NOT NULL")
	}

	// Check that email has UNIQUE constraint
	foundUnique := false
	for _, c := range create.Columns[2].Constraints {
		if c.Type == ConstraintUnique {
			foundUnique = true
			break
		}
	}
	if !foundUnique {
		t.Error("expected email to have UNIQUE constraint")
	}
}

func TestParseTableConstraints(t *testing.T) {
	p := NewParser()

	sql := `CREATE TABLE orders (
		id int,
		user_id int,
		CONSTRAINT pk_orders PRIMARY KEY (id),
		CONSTRAINT fk_user FOREIGN KEY (user_id) REFERENCES users(id)
	)`

	stmts, err := p.Parse(sql)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	create := stmts[0].(*CreateTableStmt)

	if len(create.Constraints) < 2 {
		t.Fatalf("expected at least 2 table constraints, got %d", len(create.Constraints))
	}

	// Check PRIMARY KEY constraint
	foundPK := false
	for _, c := range create.Constraints {
		if c.Type == ConstraintPrimaryKey && c.Name == "pk_orders" {
			foundPK = true
			if len(c.Columns) != 1 || c.Columns[0] != "id" {
				t.Errorf("expected PK columns [id], got %v", c.Columns)
			}
		}
	}
	if !foundPK {
		t.Error("expected to find PRIMARY KEY constraint pk_orders")
	}

	// Check FOREIGN KEY constraint
	foundFK := false
	for _, c := range create.Constraints {
		if c.Type == ConstraintForeignKey && c.Name == "fk_user" {
			foundFK = true
			if c.RefTable != "users" {
				t.Errorf("expected FK to reference users, got %s", c.RefTable)
			}
		}
	}
	if !foundFK {
		t.Error("expected to find FOREIGN KEY constraint fk_user")
	}
}

func TestParseDropTable(t *testing.T) {
	p := NewParser()

	stmts, err := p.Parse("DROP TABLE IF EXISTS users CASCADE")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	if len(stmts) != 1 {
		t.Fatalf("expected 1 statement, got %d", len(stmts))
	}

	drop, ok := stmts[0].(*DropTableStmt)
	if !ok {
		t.Fatalf("expected DropTableStmt, got %T", stmts[0])
	}

	if !drop.IfExists {
		t.Error("expected IfExists to be true")
	}

	if !drop.Cascade {
		t.Error("expected Cascade to be true")
	}

	if len(drop.Tables) != 1 || drop.Tables[0].TableName != "users" {
		t.Errorf("expected to drop table 'users', got %v", drop.Tables)
	}
}

func TestParseAlterTable(t *testing.T) {
	p := NewParser()

	stmts, err := p.Parse("ALTER TABLE users ADD COLUMN email text NOT NULL")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	if len(stmts) != 1 {
		t.Fatalf("expected 1 statement, got %d", len(stmts))
	}

	alter, ok := stmts[0].(*AlterTableStmt)
	if !ok {
		t.Fatalf("expected AlterTableStmt, got %T", stmts[0])
	}

	if alter.TableName != "users" {
		t.Errorf("expected table users, got %s", alter.TableName)
	}

	if len(alter.Commands) != 1 {
		t.Fatalf("expected 1 command, got %d", len(alter.Commands))
	}

	cmd := alter.Commands[0]
	if cmd.Type != ATAddColumn {
		t.Errorf("expected ATAddColumn, got %v", cmd.Type)
	}

	if cmd.NewColumn == nil || cmd.NewColumn.Name != "email" {
		t.Error("expected new column 'email'")
	}
}

func TestParseAlterTableDropColumn(t *testing.T) {
	p := NewParser()

	stmts, err := p.Parse("ALTER TABLE users DROP COLUMN IF EXISTS email CASCADE")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	alter := stmts[0].(*AlterTableStmt)

	if len(alter.Commands) != 1 {
		t.Fatalf("expected 1 command, got %d", len(alter.Commands))
	}

	cmd := alter.Commands[0]
	if cmd.Type != ATDropColumn {
		t.Errorf("expected ATDropColumn, got %v", cmd.Type)
	}

	if cmd.ColumnName != "email" {
		t.Errorf("expected column name 'email', got '%s'", cmd.ColumnName)
	}

	if !cmd.IfExists {
		t.Error("expected IfExists to be true")
	}

	if !cmd.Cascade {
		t.Error("expected Cascade to be true")
	}
}

func TestParseCreateIndex(t *testing.T) {
	p := NewParser()

	stmts, err := p.Parse("CREATE UNIQUE INDEX IF NOT EXISTS idx_users_email ON users (email)")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	if len(stmts) != 1 {
		t.Fatalf("expected 1 statement, got %d", len(stmts))
	}

	idx, ok := stmts[0].(*CreateIndexStmt)
	if !ok {
		t.Fatalf("expected CreateIndexStmt, got %T", stmts[0])
	}

	if idx.IndexName != "idx_users_email" {
		t.Errorf("expected idx_users_email, got %s", idx.IndexName)
	}

	if idx.TableName != "users" {
		t.Errorf("expected users, got %s", idx.TableName)
	}

	if !idx.Unique {
		t.Error("expected Unique to be true")
	}

	if !idx.IfNotExists {
		t.Error("expected IfNotExists to be true")
	}

	if len(idx.Columns) != 1 || idx.Columns[0].Name != "email" {
		t.Errorf("expected column email, got %v", idx.Columns)
	}
}

func TestParseCreateIndexWithOptions(t *testing.T) {
	p := NewParser()

	stmts, err := p.Parse("CREATE INDEX idx_name ON users USING btree (last_name DESC NULLS FIRST)")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	idx := stmts[0].(*CreateIndexStmt)

	if idx.AccessMethod != "btree" {
		t.Errorf("expected btree, got %s", idx.AccessMethod)
	}

	if len(idx.Columns) != 1 {
		t.Fatalf("expected 1 column, got %d", len(idx.Columns))
	}

	col := idx.Columns[0]
	if col.Name != "last_name" {
		t.Errorf("expected last_name, got %s", col.Name)
	}
	if !col.Descending {
		t.Error("expected Descending to be true")
	}
	if !col.NullsFirst {
		t.Error("expected NullsFirst to be true")
	}
}

func TestParseCreateView(t *testing.T) {
	p := NewParser()

	stmts, err := p.Parse("CREATE OR REPLACE VIEW active_users AS SELECT * FROM users WHERE active = true")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	if len(stmts) != 1 {
		t.Fatalf("expected 1 statement, got %d", len(stmts))
	}

	view, ok := stmts[0].(*CreateViewStmt)
	if !ok {
		t.Fatalf("expected CreateViewStmt, got %T", stmts[0])
	}

	if view.ViewName != "active_users" {
		t.Errorf("expected active_users, got %s", view.ViewName)
	}

	if !view.Replace {
		t.Error("expected Replace to be true")
	}

	if view.Query == "" {
		t.Error("expected Query to be non-empty")
	}
}

func TestParseCreateSchema(t *testing.T) {
	p := NewParser()

	stmts, err := p.Parse("CREATE SCHEMA IF NOT EXISTS myschema")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	if len(stmts) != 1 {
		t.Fatalf("expected 1 statement, got %d", len(stmts))
	}

	schema, ok := stmts[0].(*CreateSchemaStmt)
	if !ok {
		t.Fatalf("expected CreateSchemaStmt, got %T", stmts[0])
	}

	if schema.SchemaName != "myschema" {
		t.Errorf("expected myschema, got %s", schema.SchemaName)
	}

	if !schema.IfNotExists {
		t.Error("expected IfNotExists to be true")
	}
}

func TestParseMultipleStatements(t *testing.T) {
	p := NewParser()

	sql := `
		CREATE TABLE t1 (id int);
		CREATE TABLE t2 (id int);
		DROP TABLE t1;
	`

	stmts, err := p.Parse(sql)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	if len(stmts) != 3 {
		t.Fatalf("expected 3 statements, got %d", len(stmts))
	}

	if _, ok := stmts[0].(*CreateTableStmt); !ok {
		t.Errorf("expected CreateTableStmt at index 0, got %T", stmts[0])
	}
	if _, ok := stmts[1].(*CreateTableStmt); !ok {
		t.Errorf("expected CreateTableStmt at index 1, got %T", stmts[1])
	}
	if _, ok := stmts[2].(*DropTableStmt); !ok {
		t.Errorf("expected DropTableStmt at index 2, got %T", stmts[2])
	}
}

func TestParseWithDefaultValue(t *testing.T) {
	p := NewParser()

	stmts, err := p.Parse("CREATE TABLE t (created_at timestamp DEFAULT now())")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	create := stmts[0].(*CreateTableStmt)

	if len(create.Columns) != 1 {
		t.Fatalf("expected 1 column, got %d", len(create.Columns))
	}

	col := create.Columns[0]
	if col.Default == nil {
		t.Error("expected Default to be non-nil")
	}
}

func TestParseSyntaxError(t *testing.T) {
	p := NewParser()

	_, err := p.Parse("CREATE TABL users (id int)")
	if err == nil {
		t.Error("expected syntax error, got nil")
	}
}

func TestParseInheritance(t *testing.T) {
	p := NewParser()

	stmts, err := p.Parse("CREATE TABLE child (extra int) INHERITS (parent)")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	create := stmts[0].(*CreateTableStmt)

	if len(create.Inherits) != 1 {
		t.Fatalf("expected 1 parent table, got %d", len(create.Inherits))
	}

	if create.Inherits[0] != "parent" {
		t.Errorf("expected parent table 'parent', got '%s'", create.Inherits[0])
	}
}
