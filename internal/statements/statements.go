// Package statements holds the questions storage asks the engine about a
// client's DDL and about lookups, where servers differ.
package statements

import (
	"github.com/virtual-db/vdb-mysql-storage/host"
	"github.com/virtual-db/vdb-mysql-storage/mysqldef"
	"github.com/virtual-db/vdb-mysql-storage/protocol"
)

// DDLKind is what a statement does to a table.
type DDLKind int

// The changes storage applies to the catalog.
const (
	Create DDLKind = iota
	Drop
	Truncate
	Rename
	Alter
)

// DDL is a client's change to a table, before storage applies it. Old is nil
// for Create; New is nil for Drop and Truncate.
type DDL struct {
	Kind             DDLKind
	Old, New         *host.TableDef
	ForeignKeyChecks bool // the session's foreign_key_checks
	// WholeDatabase names the database a Drop is part of dropping; "" when
	// only the table is dropped.
	WholeDatabase string
}

// Reference is a foreign key that points at a table.
type Reference struct {
	Table      host.TableDef
	ForeignKey mysqldef.ForeignKey
}

// Tables reads the catalog of record.
type Tables interface {
	Table(id host.TableID) (host.TableDef, bool)
	TableByName(namespace []string, name string) (host.TableDef, bool)
	Referencing(t *host.TableDef) []Reference
}

// Lookup is how to look keys up on an index.
type Lookup struct {
	// Columns are the columns a key's values are for; nil: the index's own.
	Columns []uint16
	// Lock is the lock the read takes.
	Lock protocol.LockMode
	// LockKeys locks each key exclusively first, as for a write of a UNIQUE
	// value, so a second writer of the same value waits.
	LockKeys bool
}

// Statements is the engine's answers.
type Statements interface {
	// BeforeDDL refuses a client's change the server does not check itself.
	BeforeDDL(change DDL, tables Tables) error
	// Lookup says how to read an index, given the lock the statement wants.
	Lookup(t *host.TableDef, index host.IndexID, lock protocol.LockMode) Lookup
	// TableData is what the database's plug-in is told about a table when it
	// opens it, besides what storage tells it; nil: nothing.
	TableData(t *host.TableDef) []byte
}
