// Package fk_test — tests/detail_test.go
//
// The text inside InnoDB's foreign-key error messages.
package fk_test

import (
	"testing"

	core "github.com/virtual-db/vdb-mysql-storage/host"

	. "github.com/virtual-db/vdb-mysql-storage/internal/fk"
	"github.com/virtual-db/vdb-mysql-storage/mysqldef"
)

func TestDetail(t *testing.T) {
	child := &core.TableDef{Name: "child", Namespace: []string{"db"},
		Columns: []core.ColumnDef{{Name: "id", Pos: 0}, {Name: "pid", Pos: 1}, {Name: "p`2", Pos: 2}}}
	for _, c := range []struct {
		f    mysqldef.ForeignKey
		want string
	}{
		{mysqldef.ForeignKey{Name: "fk_c", Columns: []uint16{1}, ParentDB: "db", ParentTable: "parent", ParentColumns: []string{"id"},
			OnDelete: mysqldef.FKRestrict, OnUpdate: mysqldef.FKNoAction},
			"`db`.`child`, CONSTRAINT `fk_c` FOREIGN KEY (`pid`) REFERENCES `parent` (`id`) ON DELETE RESTRICT"},
		{mysqldef.ForeignKey{Name: "fk2", Columns: []uint16{1, 2}, ParentDB: "other", ParentTable: "p", ParentColumns: []string{"a", "b"},
			OnDelete: mysqldef.FKCascade, OnUpdate: mysqldef.FKSetNull},
			"`db`.`child`, CONSTRAINT `fk2` FOREIGN KEY (`pid`, `p``2`) REFERENCES `other`.`p` (`a`, `b`) ON DELETE CASCADE ON UPDATE SET NULL"},
		{mysqldef.ForeignKey{Name: "fk3", Columns: []uint16{1}, ParentDB: "db", ParentTable: "parent", ParentColumns: []string{"id"},
			OnDelete: mysqldef.FKNoAction, OnUpdate: mysqldef.FKRestrict},
			"`db`.`child`, CONSTRAINT `fk3` FOREIGN KEY (`pid`) REFERENCES `parent` (`id`) ON UPDATE RESTRICT"},
	} {
		if got := Detail(child, c.f, words); got != c.want {
			t.Errorf("\n got %s\nwant %s", got, c.want)
		}
	}
}

func words(a mysqldef.FKAction) string {
	switch a {
	case mysqldef.FKCascade:
		return "CASCADE"
	case mysqldef.FKSetNull:
		return "SET NULL"
	case mysqldef.FKNoAction:
		return ""
	}
	return "RESTRICT"
}
