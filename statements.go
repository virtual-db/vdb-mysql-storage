package storage

import (
	"github.com/virtual-db/vdb-mysql-storage/host"
	"github.com/virtual-db/vdb-mysql-storage/internal/fk"
	"github.com/virtual-db/vdb-mysql-storage/internal/statements"
	"github.com/virtual-db/vdb-mysql-storage/mysqldef"
	"github.com/virtual-db/vdb-mysql-storage/protocol"
)

// Statements is the engine's answers about a client's DDL and lookups.
type Statements = statements.Statements

// The types of those answers.
type (
	DDL        = statements.DDL
	DDLKind    = statements.DDLKind
	Tables     = statements.Tables
	Reference  = statements.Reference
	LookupPlan = statements.Lookup
	LockMode   = protocol.LockMode
)

// ForeignKeyError refuses a change for a foreign key, as the client sees it
// from InnoDB; an engine's BeforeDDL returns one.
type ForeignKeyError = fk.Error

// RowIsReferenced is the code of a change to a referenced table.
const RowIsReferenced = fk.RowIsReferenced

// ForeignKeyDetail writes a foreign key as InnoDB's error messages do; words
// are Dialect.ForeignKeyAction.
func ForeignKeyDetail(child *host.TableDef, f mysqldef.ForeignKey, words func(FKAction) string) string {
	return fk.Detail(child, f, words)
}

// The kinds of change.
const (
	DDLCreate   = statements.Create
	DDLDrop     = statements.Drop
	DDLTruncate = statements.Truncate
	DDLRename   = statements.Rename
	DDLAlter    = statements.Alter
)
