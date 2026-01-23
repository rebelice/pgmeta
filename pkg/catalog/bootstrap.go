// pkg/catalog/bootstrap.go
package catalog

// bootstrap loads initial catalog data (namespaces, built-in types).
// This is called automatically by NewCatalog.
func (c *Catalog) bootstrap() {
	c.loadNamespaces()
	c.loadBuiltinTypes()
}

// loadNamespaces loads the standard PostgreSQL namespaces.
func (c *Catalog) loadNamespaces() {
	namespaces := []*PgNamespace{
		{
			Oid:     PgCatalogNamespaceOid,
			Nspname: "pg_catalog",
		},
		{
			Oid:     PublicNamespaceOid,
			Nspname: "public",
		},
		{
			Oid:     InformationSchemaNamespaceOid,
			Nspname: "information_schema",
		},
	}

	for _, ns := range namespaces {
		c.InsertNamespace(ns)
	}
}

// loadBuiltinTypes loads the standard PostgreSQL built-in types.
func (c *Catalog) loadBuiltinTypes() {
	types := []*PgType{
		// bool - boolean type
		{
			Oid:          BoolOid,
			Typname:      "bool",
			Typnamespace: PgCatalogNamespaceOid,
			Typlen:       1,
			Typbyval:     true,
			Typtype:      TypeTypeBase,
			Typcategory:  'B',
			Typisdefined: true,
			Typalign:     'c',
			Typstorage:   'p',
		},
		// bytea - variable-length binary data
		{
			Oid:          ByteaOid,
			Typname:      "bytea",
			Typnamespace: PgCatalogNamespaceOid,
			Typlen:       -1, // varlena
			Typbyval:     false,
			Typtype:      TypeTypeBase,
			Typcategory:  'U', // User-defined (binary)
			Typisdefined: true,
			Typalign:     'i',
			Typstorage:   'x', // extended storage
		},
		// int2 - 16-bit integer
		{
			Oid:          Int2Oid,
			Typname:      "int2",
			Typnamespace: PgCatalogNamespaceOid,
			Typlen:       2,
			Typbyval:     true,
			Typtype:      TypeTypeBase,
			Typcategory:  'N',
			Typisdefined: true,
			Typalign:     's',
			Typstorage:   'p',
		},
		// int4 - 32-bit integer
		{
			Oid:          Int4Oid,
			Typname:      "int4",
			Typnamespace: PgCatalogNamespaceOid,
			Typlen:       4,
			Typbyval:     true,
			Typtype:      TypeTypeBase,
			Typcategory:  'N',
			Typisdefined: true,
			Typalign:     'i',
			Typstorage:   'p',
		},
		// int8 - 64-bit integer
		{
			Oid:          Int8Oid,
			Typname:      "int8",
			Typnamespace: PgCatalogNamespaceOid,
			Typlen:       8,
			Typbyval:     true,
			Typtype:      TypeTypeBase,
			Typcategory:  'N',
			Typisdefined: true,
			Typalign:     'd',
			Typstorage:   'p',
		},
		// float4 - 32-bit floating point
		{
			Oid:          Float4Oid,
			Typname:      "float4",
			Typnamespace: PgCatalogNamespaceOid,
			Typlen:       4,
			Typbyval:     true,
			Typtype:      TypeTypeBase,
			Typcategory:  'N',
			Typisdefined: true,
			Typalign:     'i',
			Typstorage:   'p',
		},
		// float8 - 64-bit floating point
		{
			Oid:          Float8Oid,
			Typname:      "float8",
			Typnamespace: PgCatalogNamespaceOid,
			Typlen:       8,
			Typbyval:     true,
			Typtype:      TypeTypeBase,
			Typcategory:  'N',
			Typisdefined: true,
			Typalign:     'd',
			Typstorage:   'p',
		},
		// text - variable-length string
		{
			Oid:          TextOid,
			Typname:      "text",
			Typnamespace: PgCatalogNamespaceOid,
			Typlen:       -1, // varlena
			Typbyval:     false,
			Typtype:      TypeTypeBase,
			Typcategory:  'S',
			Typisdefined: true,
			Typalign:     'i',
			Typstorage:   'x', // extended storage
		},
		// varchar - variable-length string with limit
		{
			Oid:          VarcharOid,
			Typname:      "varchar",
			Typnamespace: PgCatalogNamespaceOid,
			Typlen:       -1, // varlena
			Typbyval:     false,
			Typtype:      TypeTypeBase,
			Typcategory:  'S',
			Typisdefined: true,
			Typalign:     'i',
			Typstorage:   'x',
		},
		// numeric - arbitrary precision number
		{
			Oid:          NumericOid,
			Typname:      "numeric",
			Typnamespace: PgCatalogNamespaceOid,
			Typlen:       -1, // varlena
			Typbyval:     false,
			Typtype:      TypeTypeBase,
			Typcategory:  'N',
			Typisdefined: true,
			Typalign:     'i',
			Typstorage:   'm', // main storage
		},
		// date - calendar date
		{
			Oid:          DateOid,
			Typname:      "date",
			Typnamespace: PgCatalogNamespaceOid,
			Typlen:       4,
			Typbyval:     true,
			Typtype:      TypeTypeBase,
			Typcategory:  'D',
			Typisdefined: true,
			Typalign:     'i',
			Typstorage:   'p',
		},
		// timestamp - timestamp without time zone
		{
			Oid:          TimestampOid,
			Typname:      "timestamp",
			Typnamespace: PgCatalogNamespaceOid,
			Typlen:       8,
			Typbyval:     true,
			Typtype:      TypeTypeBase,
			Typcategory:  'D',
			Typisdefined: true,
			Typalign:     'd',
			Typstorage:   'p',
		},
		// timestamptz - timestamp with time zone
		{
			Oid:          TimestampTzOid,
			Typname:      "timestamptz",
			Typnamespace: PgCatalogNamespaceOid,
			Typlen:       8,
			Typbyval:     true,
			Typtype:      TypeTypeBase,
			Typcategory:  'D',
			Typisdefined: true,
			Typalign:     'd',
			Typstorage:   'p',
		},
	}

	for _, typ := range types {
		c.InsertType(typ)
	}
}
