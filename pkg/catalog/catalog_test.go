// pkg/catalog/catalog_test.go
package catalog

import "testing"

func TestCatalogInsertAndGet(t *testing.T) {
	cat := NewCatalog()
	ns := &PgNamespace{Oid: 16385, Nspname: "test_schema"}
	cat.InsertNamespace(ns)

	found, ok := cat.GetNamespaceByOid(16385)
	if !ok {
		t.Fatal("namespace not found by OID")
	}
	if found.Nspname != "test_schema" {
		t.Errorf("expected test_schema, got %s", found.Nspname)
	}

	found, ok = cat.GetNamespaceByName("test_schema")
	if !ok {
		t.Fatal("namespace not found by name")
	}
	if found.Oid != 16385 {
		t.Errorf("expected OID 16385, got %d", found.Oid)
	}
}

func TestCatalogBootstrap(t *testing.T) {
	cat := NewCatalog()

	pgCatalog, ok := cat.GetNamespaceByName("pg_catalog")
	if !ok {
		t.Fatal("pg_catalog namespace not found")
	}
	if pgCatalog.Oid != PgCatalogNamespaceOid {
		t.Errorf("pg_catalog has wrong OID")
	}

	public, ok := cat.GetNamespaceByName("public")
	if !ok {
		t.Fatal("public namespace not found")
	}
	if public.Oid != PublicNamespaceOid {
		t.Errorf("public has wrong OID")
	}

	int4, ok := cat.GetTypeByName(PgCatalogNamespaceOid, "int4")
	if !ok {
		t.Fatal("int4 type not found")
	}
	if int4.Typlen != 4 {
		t.Errorf("int4 should have length 4")
	}
}

func TestCatalogClasses(t *testing.T) {
	cat := NewCatalog()

	// Insert a class
	cls := &PgClass{
		Oid:          16400,
		Relname:      "users",
		Relnamespace: PublicNamespaceOid,
		Relkind:      RelKindRelation,
	}
	cat.InsertClass(cls)

	// Get by OID
	found, ok := cat.GetClassByOid(16400)
	if !ok {
		t.Fatal("class not found by OID")
	}
	if found.Relname != "users" {
		t.Errorf("expected users, got %s", found.Relname)
	}

	// Get by name
	found, ok = cat.GetClassByName(PublicNamespaceOid, "users")
	if !ok {
		t.Fatal("class not found by name")
	}
	if found.Oid != 16400 {
		t.Errorf("expected OID 16400, got %d", found.Oid)
	}
}

func TestCatalogAttributes(t *testing.T) {
	cat := NewCatalog()

	// Insert attributes for a table
	relid := Oid(16400)
	attrs := []*PgAttribute{
		{Attrelid: relid, Attnum: 1, Attname: "id", Atttypid: Int4Oid},
		{Attrelid: relid, Attnum: 2, Attname: "name", Atttypid: TextOid},
		{Attrelid: relid, Attnum: 3, Attname: "email", Atttypid: VarcharOid},
	}
	for _, attr := range attrs {
		cat.InsertAttribute(attr)
	}

	// Get by relid and attnum
	found, ok := cat.GetAttributeByNum(relid, 2)
	if !ok {
		t.Fatal("attribute not found by num")
	}
	if found.Attname != "name" {
		t.Errorf("expected name, got %s", found.Attname)
	}

	// Get by relid and name
	found, ok = cat.GetAttributeByName(relid, "email")
	if !ok {
		t.Fatal("attribute not found by name")
	}
	if found.Attnum != 3 {
		t.Errorf("expected attnum 3, got %d", found.Attnum)
	}

	// Get all attributes for a relation
	all := cat.GetAttributesByRelid(relid)
	if len(all) != 3 {
		t.Errorf("expected 3 attributes, got %d", len(all))
	}
}

func TestCatalogConstraints(t *testing.T) {
	cat := NewCatalog()

	// Insert a constraint
	con := &PgConstraint{
		Oid:          16500,
		Conname:      "users_pkey",
		Connamespace: PublicNamespaceOid,
		Contype:      ConstraintPrimaryKey,
		Conrelid:     16400,
	}
	cat.InsertConstraint(con)

	// Get by OID
	found, ok := cat.GetConstraintByOid(16500)
	if !ok {
		t.Fatal("constraint not found by OID")
	}
	if found.Conname != "users_pkey" {
		t.Errorf("expected users_pkey, got %s", found.Conname)
	}

	// Get by name
	found, ok = cat.GetConstraintByName(PublicNamespaceOid, "users_pkey")
	if !ok {
		t.Fatal("constraint not found by name")
	}
	if found.Oid != 16500 {
		t.Errorf("expected OID 16500, got %d", found.Oid)
	}
}

func TestCatalogIndexes(t *testing.T) {
	cat := NewCatalog()

	// Insert an index
	idx := &PgIndex{
		Indexrelid:  16501,
		Indrelid:    16400,
		Indisprimary: true,
		Indisunique: true,
	}
	cat.InsertIndex(idx)

	// Get by index OID
	found, ok := cat.GetIndexByOid(16501)
	if !ok {
		t.Fatal("index not found by OID")
	}
	if !found.Indisprimary {
		t.Error("expected index to be primary")
	}

	// Get indexes by table OID
	indexes := cat.GetIndexesByRelid(16400)
	if len(indexes) != 1 {
		t.Errorf("expected 1 index, got %d", len(indexes))
	}
}

func TestCatalogDepends(t *testing.T) {
	cat := NewCatalog()

	// Insert dependencies
	dep := &PgDepend{
		Classid:    PgConstraintOid,
		Objid:      16500,
		Objsubid:   0,
		Refclassid: PgClassOid,
		Refobjid:   16400,
		Refobjsubid: 0,
		Deptype:    DepAuto,
	}
	cat.InsertDepend(dep)

	// Get by depender
	deps := cat.GetDependsByDepender(PgConstraintOid, 16500)
	if len(deps) != 1 {
		t.Errorf("expected 1 depend, got %d", len(deps))
	}

	// Get by referenced
	refs := cat.GetDependsByReferenced(PgClassOid, 16400)
	if len(refs) != 1 {
		t.Errorf("expected 1 reference, got %d", len(refs))
	}
}

func TestCatalogAttrdefs(t *testing.T) {
	cat := NewCatalog()

	// Insert an attrdef
	def := &PgAttrdef{
		Oid:     16600,
		Adrelid: 16400,
		Adnum:   1,
		Adbin:   "nextval('users_id_seq')",
	}
	cat.InsertAttrdef(def)

	// Get by OID
	found, ok := cat.GetAttrdefByOid(16600)
	if !ok {
		t.Fatal("attrdef not found by OID")
	}
	if found.Adbin != "nextval('users_id_seq')" {
		t.Errorf("unexpected adbin: %s", found.Adbin)
	}

	// Get by relid and num
	found, ok = cat.GetAttrdefByRelidNum(16400, 1)
	if !ok {
		t.Fatal("attrdef not found by relid/num")
	}
	if found.Oid != 16600 {
		t.Errorf("expected OID 16600, got %d", found.Oid)
	}
}

func TestCatalogTypes(t *testing.T) {
	cat := NewCatalog()

	// Insert a custom type
	typ := &PgType{
		Oid:          16700,
		Typname:      "my_enum",
		Typnamespace: PublicNamespaceOid,
		Typtype:      TypeTypeEnum,
		Typlen:       4,
	}
	cat.InsertType(typ)

	// Get by OID
	found, ok := cat.GetTypeByOid(16700)
	if !ok {
		t.Fatal("type not found by OID")
	}
	if found.Typname != "my_enum" {
		t.Errorf("expected my_enum, got %s", found.Typname)
	}

	// Get by name
	found, ok = cat.GetTypeByName(PublicNamespaceOid, "my_enum")
	if !ok {
		t.Fatal("type not found by name")
	}
	if found.Oid != 16700 {
		t.Errorf("expected OID 16700, got %d", found.Oid)
	}
}

func TestBuiltinTypes(t *testing.T) {
	cat := NewCatalog()

	// Check all expected builtin types
	testCases := []struct {
		name   string
		oid    Oid
		typlen int16
	}{
		{"bool", BoolOid, 1},
		{"int2", Int2Oid, 2},
		{"int4", Int4Oid, 4},
		{"int8", Int8Oid, 8},
		{"float4", Float4Oid, 4},
		{"float8", Float8Oid, 8},
		{"text", TextOid, -1},
		{"varchar", VarcharOid, -1},
		{"numeric", NumericOid, -1},
		{"date", DateOid, 4},
		{"timestamp", TimestampOid, 8},
		{"timestamptz", TimestampTzOid, 8},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			typ, ok := cat.GetTypeByOid(tc.oid)
			if !ok {
				t.Fatalf("type %s (OID %d) not found", tc.name, tc.oid)
			}
			if typ.Typname != tc.name {
				t.Errorf("expected name %s, got %s", tc.name, typ.Typname)
			}
			if typ.Typlen != tc.typlen {
				t.Errorf("expected typlen %d, got %d", tc.typlen, typ.Typlen)
			}
			if typ.Typnamespace != PgCatalogNamespaceOid {
				t.Errorf("expected namespace %d, got %d", PgCatalogNamespaceOid, typ.Typnamespace)
			}
		})
	}
}

func TestOidAllocator(t *testing.T) {
	cat := NewCatalog()

	// Allocate some OIDs
	oid1 := cat.AllocateOid()
	oid2 := cat.AllocateOid()
	oid3 := cat.AllocateOid()

	if oid1 >= oid2 || oid2 >= oid3 {
		t.Errorf("OIDs should be monotonically increasing: %d, %d, %d", oid1, oid2, oid3)
	}

	if oid1 < FirstNormalObjectId {
		t.Errorf("allocated OID %d is below FirstNormalObjectId %d", oid1, FirstNormalObjectId)
	}
}
