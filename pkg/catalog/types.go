// pkg/catalog/types.go
package catalog

// Oid represents PostgreSQL's Object Identifier
type Oid uint32

const (
	InvalidOid          Oid = 0
	FirstNormalObjectId Oid = 16384 // User objects start here
)

// RelKind represents pg_class.relkind
type RelKind byte

const (
	RelKindRelation         RelKind = 'r' // ordinary table
	RelKindIndex            RelKind = 'i' // index
	RelKindSequence         RelKind = 'S' // sequence
	RelKindToastTable       RelKind = 't' // TOAST table
	RelKindView             RelKind = 'v' // view
	RelKindMaterializedView RelKind = 'm' // materialized view
	RelKindCompositeType    RelKind = 'c' // composite type
	RelKindForeignTable     RelKind = 'f' // foreign table
	RelKindPartitionedTable RelKind = 'p' // partitioned table
	RelKindPartitionedIndex RelKind = 'I' // partitioned index
)

// TypeType represents pg_type.typtype
type TypeType byte

const (
	TypeTypeBase       TypeType = 'b' // base type
	TypeTypeComposite  TypeType = 'c' // composite type (row type)
	TypeTypeDomain     TypeType = 'd' // domain
	TypeTypeEnum       TypeType = 'e' // enum type
	TypeTypePseudo     TypeType = 'p' // pseudo type
	TypeTypeRange      TypeType = 'r' // range type
	TypeTypeMultiRange TypeType = 'm' // multirange type
)

// DepType represents pg_depend.deptype
type DepType byte

const (
	DepNormal    DepType = 'n' // normal dependency
	DepAuto      DepType = 'a' // auto dependency (dropped with dependent)
	DepInternal  DepType = 'i' // internal dependency
	DepExtension DepType = 'e' // extension dependency
	DepPin       DepType = 'p' // pinned (never drop)
)

// ConstraintType represents pg_constraint.contype
type ConstraintType byte

const (
	ConstraintCheck      ConstraintType = 'c'
	ConstraintForeignKey ConstraintType = 'f'
	ConstraintPrimaryKey ConstraintType = 'p'
	ConstraintUnique     ConstraintType = 'u'
	ConstraintTrigger    ConstraintType = 't'
	ConstraintExclusion  ConstraintType = 'x'
)

// AclItem represents an access control list entry
type AclItem struct {
	Grantee    Oid
	Grantor    Oid
	Privileges uint32
}
