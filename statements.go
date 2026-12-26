package storage

import (
	"github.com/virtual-db/vdb-mysql-storage/internal/statements"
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

// The kinds of change.
const (
	DDLCreate   = statements.Create
	DDLDrop     = statements.Drop
	DDLTruncate = statements.Truncate
	DDLRename   = statements.Rename
	DDLAlter    = statements.Alter
)
