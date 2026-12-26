// Package storage — tables.go: the catalog entries. The product reads a
// server's tables and objects; this is where the details vdb-core keeps for
// them are written and read.
package storage

import (
	"strings"

	"github.com/virtual-db/vdb-mysql-storage/host"
	"github.com/virtual-db/vdb-mysql-storage/mysqldef"
)

// ColumnInfo is one column as the Source describes it.
type ColumnInfo struct {
	Name, Type, Charset, Collation string
	Nullable, Timestamp, Float     bool
	AutoIncrement, Virtual         bool
	Default                        host.Value
}

// IndexInfo is one index. Columns names its key columns in order; a name that
// is not a column of the table (a functional key part) is left out.
type IndexInfo struct {
	Name            string
	Primary, Unique bool
	Columns         []string
}

// ForeignKeyInfo is one foreign key.
type ForeignKeyInfo struct {
	Name, ParentDB, ParentTable string
	OnUpdate, OnDelete          FKAction
	Columns, ParentColumns      []string
}

// TableInfo is one Source table as the product read it.
type TableInfo struct {
	Database, Name string
	// SourceDefinition is the Source's CREATE TABLE, Definition the one the
	// server is given.
	SourceDefinition, Definition string
	Fingerprint                  string
	Columns                      []ColumnInfo
	Indexes                      []IndexInfo // PRIMARY, unique NOT NULL, other unique, the rest
	ForeignKeys                  []ForeignKeyInfo
	AutoIncrement, RowsEstimate  uint64
}

// DescribeTable turns a table the product read into its catalog entry, with
// the proven index orders.
func (s *Storage) DescribeTable(t TableInfo) *host.TableDef {
	ns := mysqldef.NS(t.Database)
	def := &host.TableDef{Namespace: ns, Name: t.Name, Kind: host.Mirrored,
		Source: &host.SourceMapping{Namespace: mysqldef.NS(t.Database), Table: t.Name, Fingerprint: t.Fingerprint}}
	for i, c := range t.Columns {
		col := host.ColumnDef{Name: c.Name, Pos: uint16(i), Nullable: c.Nullable, Default: c.Default,
			Engine: mysqldef.Encode(mysqldef.Column{Type: c.Type, Charset: c.Charset, Collation: c.Collation,
				Timestamp: c.Timestamp, Float: c.Float, AutoIncrement: c.AutoIncrement})}
		if c.Virtual {
			col.Fetch = host.Virtual
		}
		def.Columns = append(def.Columns, col)
	}
	def.Identity = host.WholeRow
	for i, ix := range t.Indexes {
		var cols []uint16
		notNull := true
		for _, n := range ix.Columns {
			if c := def.ColumnByName(n); c >= 0 {
				cols = append(cols, uint16(c))
				notNull = notNull && !def.Columns[c].Nullable
			}
		}
		order, eq := true, true
		for k, c := range cols {
			coll := mysqldef.ColOf(def.Columns[c]).Collation
			if k == 0 && !s.proven.Order(coll) {
				order = false
			}
			if !s.proven.Equality(coll) {
				eq = false
			}
		}
		def.Indexes = append(def.Indexes, host.IndexDef{ID: host.IndexID(i), Name: ix.Name, Primary: ix.Primary, Unique: ix.Unique || ix.Primary,
			Columns: cols, OrderProven: order, EqualityProven: eq})
		if i == 0 && (ix.Primary || (ix.Unique && notNull)) {
			def.Identity = 0
		}
	}
	var fks []mysqldef.ForeignKey
	for _, f := range t.ForeignKeys {
		fk := mysqldef.ForeignKey{Name: f.Name, ParentDB: f.ParentDB, ParentTable: f.ParentTable, OnUpdate: f.OnUpdate, OnDelete: f.OnDelete,
			ParentColumns: f.ParentColumns}
		for _, n := range f.Columns {
			if c := def.ColumnByName(n); c >= 0 {
				fk.Columns = append(fk.Columns, uint16(c))
			}
		}
		fk.ChildIndex = supportingIndex(def, fk.Columns)
		fks = append(fks, fk)
	}
	def.Engine = mysqldef.Encode(mysqldef.Table{Definition: t.Definition, ForeignKeys: fks})
	def.Source.Engine = mysqldef.Encode(mysqldef.Source{Definition: t.SourceDefinition, AutoInc: t.AutoIncrement, RowsEst: t.RowsEstimate})
	def.KeyNeedsShadows = mysqldef.KeyNeedsShadows(def)
	return def
}

// supportingIndex returns the first index whose leading columns are cols.
func supportingIndex(def *host.TableDef, cols []uint16) host.IndexID {
	for _, ix := range def.Indexes {
		if len(ix.Columns) < len(cols) {
			continue
		}
		ok := true
		for i, c := range cols {
			if ix.Columns[i] != c {
				ok = false
				break
			}
		}
		if ok {
			return ix.ID
		}
	}
	return 0
}

// TableText is what a catalog entry keeps as text.
type TableText struct {
	Database, Definition, SourceDefinition string
	// UnprovenCollations of the table's indexed columns.
	UnprovenCollations string
}

// Table reads a catalog entry's details.
func (s *Storage) Table(d *host.TableDef) TableText {
	var unproven []string
	for _, ix := range d.Indexes {
		if ix.OrderProven && ix.EqualityProven {
			continue
		}
		for _, c := range ix.Columns {
			if coll := mysqldef.ColOf(d.Columns[c]).Collation; coll != "" && !contains(unproven, coll) {
				unproven = append(unproven, coll)
			}
		}
	}
	t := TableText{Database: mysqldef.DB(d), Definition: mysqldef.Tab(d).Definition, UnprovenCollations: strings.Join(unproven, ",")}
	if d.Source != nil {
		t.SourceDefinition = mysqldef.Src(d).Definition
	}
	return t
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}

// ObjectKind is a view, routine or trigger, as the catalog names it.
const (
	View      = mysqldef.View
	Procedure = mysqldef.Procedure
	Function  = mysqldef.Function
	Trigger   = mysqldef.Trigger
)

// ObjectText is what a catalog object keeps.
type ObjectText struct {
	Database, Statement, SQLMode, Definer string
}

// DescribeObject writes a view's, routine's or trigger's details.
func (s *Storage) DescribeObject(t ObjectText) []byte {
	return mysqldef.Encode(mysqldef.Object{Statement: t.Statement, SQLMode: t.SQLMode, Definer: t.Definer})
}

// Object reads a catalog object's details.
func (s *Storage) Object(o host.Object) ObjectText {
	x := mysqldef.Obj(o)
	return ObjectText{Database: mysqldef.ObjDB(o), Statement: x.Statement, SQLMode: x.SQLMode, Definer: x.Definer}
}

// Namespace is the catalog's namespace of a database.
func Namespace(db string) []string { return mysqldef.NS(db) }
