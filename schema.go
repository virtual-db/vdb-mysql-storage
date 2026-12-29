// Package storage — schema.go: the vdb schema's tables and the figures they
// show. Storage serves the tables; each part supplies its own rows.
package storage

import (
	"strconv"
	"time"

	"github.com/virtual-db/vdb-mysql-storage/host"
	"github.com/virtual-db/vdb-mysql-storage/internal/deltasql"
	"github.com/virtual-db/vdb-mysql-storage/internal/vdbschema"
	"github.com/virtual-db/vdb-mysql-storage/mysqldef"
)

// NULL is the marker for a NULL value in a row of the vdb schema.
const NULL = vdbschema.NULL

// Time renders a time for a datetime(6) column of the vdb schema.
func Time(t time.Time) string { return vdbschema.Time(t) }

// SchemaTables returns the CREATE TABLE statements of the vdb schema.
func SchemaTables(engine string) []string { return vdbschema.Tables(engine) }

// Rows produces a vdb table's full rows for a reader.
type Rows = vdbschema.Rows

// Product is what the product adds to the vdb schema.
type Product struct {
	// HasProcess reports whether an account may see other accounts' rows.
	HasProcess func(account string) bool
	// LastChange is when a table last changed on the Source.
	LastChange func(t host.TableID) time.Time
	// The product's own tables.
	Status, Accounts, CatalogErrors, SchemaChanges, Metrics Rows
}

// Figures are storage's numbers for the status table.
type Figures struct {
	SourceVersion          string
	LockEntries, LockBytes uint64
	Pushdown               bool
}

// Figures returns storage's numbers.
func (s *Storage) Figures() Figures {
	ls := s.locks.Stats()
	return Figures{SourceVersion: s.src.Version(), LockEntries: ls.Entries, LockBytes: ls.Bytes, Pushdown: s.cfg.Source.Pushdown}
}

func u(n uint64) string  { return strconv.FormatUint(n, 10) }
func i64(n int64) string { return strconv.FormatInt(n, 10) }

// RegisterSchema installs every vdb table's rows.
func (s *Storage) RegisterSchema(p Product) {
	vdbschema.Register(s.host.Catalog(), map[string]vdbschema.Rows{
		"status": p.Status, "accounts": p.Accounts, "catalog_errors": p.CatalogErrors,
		"schema_changes": p.SchemaChanges, "metrics": p.Metrics,
		"tables":          s.tablesRows(p),
		"sessions":        s.sessionsRows(p),
		"source_requests": s.sourceRequestsRows(p),
		"delta_sql":       s.deltaSQLRows,
	})
}

func (s *Storage) tablesRows(p Product) vdbschema.Rows {
	return func(host.SessionInfo) [][]string {
		figures := map[host.TableID]host.TableStats{}
		for _, t := range s.host.DeltaStats().Tables {
			figures[t.Table] = t
		}
		var rows [][]string
		for _, d := range s.host.Catalog().Tables() {
			if d.Kind == host.Provided {
				continue
			}
			st := figures[d.ID]
			last := NULL
			if p.LastChange != nil {
				last = vdbschema.Time(p.LastChange(d.ID))
			}
			rows = append(rows, []string{mysqldef.DB(&d), d.Name, d.Kind.String(), u(st.DeltaRows), u(st.TouchedKeys), u(st.Bytes), s.Table(&d).UnprovenCollations, last})
		}
		return rows
	}
}

func (s *Storage) sessionsRows(p Product) vdbschema.Rows {
	return func(reader host.SessionInfo) [][]string {
		ages := s.src.Snapshots()
		// The environment's oldest open snapshot: what holds back purge on the
		// Source (S3). Every row carries it; NULL when no snapshot is open.
		oldest := NULL
		var max time.Duration
		for _, a := range ages {
			if a >= max {
				max = a
				oldest = i64(a.Milliseconds())
			}
		}
		reqs := map[uint64][2]int64{}
		for _, r := range s.src.Log.Records() {
			x := reqs[r.ConnID]
			x[0]++
			x[1] += r.Rows
			reqs[r.ConnID] = x
		}
		var rows [][]string
		for _, c := range s.handler.Sessions() {
			if !vdbschema.Visible(reader, c.Account, p.HasProcess) {
				continue
			}
			age := NULL
			if a, ok := ages[c.ConnID]; ok {
				age = i64(a.Milliseconds())
			}
			rows = append(rows, []string{u(c.ConnID), c.Account, age, i64(reqs[c.ConnID][0]), i64(reqs[c.ConnID][1]), i64(c.StatementsNoBKA), oldest})
		}
		return rows
	}
}

func (s *Storage) sourceRequestsRows(p Product) vdbschema.Rows {
	return func(reader host.SessionInfo) [][]string {
		accounts := map[uint64]string{}
		for _, c := range s.handler.Sessions() {
			accounts[c.ConnID] = c.Account
		}
		var rows [][]string
		for _, r := range s.src.Log.Records() {
			if r.ConnID != 0 && !vdbschema.Visible(reader, accounts[r.ConnID], p.HasProcess) {
				continue
			}
			if r.ConnID == 0 && !reader.Control && !p.HasProcess(reader.Account) {
				continue
			}
			e := NULL
			if r.Error != "" {
				e = r.Error
			}
			rows = append(rows, []string{u(r.ConnID), r.Digest, r.Shape, r.Schema, r.Table, vdbschema.Time(r.Started), i64(r.Duration.Microseconds()), i64(r.Rows), i64(r.Bytes), e})
		}
		return rows
	}
}

func (s *Storage) deltaSQLRows(host.SessionInfo) [][]string {
	var rows [][]string
	for _, st := range deltasql.Render(s.host) {
		rows = append(rows, []string{u(st.Seq), st.Kind, st.Schema, st.Name, st.SQL})
	}
	return rows
}

// SessionIDs lists the row connections.
func (s *Storage) SessionIDs() []uint64 {
	var out []uint64
	for _, c := range s.handler.Sessions() {
		out = append(out, c.ConnID)
	}
	return out
}

// Metrics reports the Source, lock and change metrics.
func (s *Storage) Metrics(set func(name, labels string, v float64)) {
	l := s.src.Log
	set("vdb_source_requests_total", "", float64(l.Count.Load()))
	set("vdb_source_rows_total", "", float64(l.RowsN.Load()))
	set("vdb_source_bytes_total", "", float64(l.BytesN.Load()))
	set("vdb_source_errors_total", "", float64(l.Errors.Load()))
	set("vdb_source_request_seconds_total", "", float64(l.TotalUs.Load())/1e6)
	perShape := map[string]float64{}
	for _, r := range l.Records() {
		perShape[r.Shape]++
	}
	for shape, n := range perShape {
		set("vdb_source_requests_recent", "shape="+shape, n)
	}
	ds := s.host.DeltaStats()
	set("vdb_delta_bytes", "", float64(ds.Bytes))
	names := map[host.TableID]string{}
	for _, d := range s.host.Catalog().Tables() {
		names[d.ID] = mysqldef.DB(&d) + "." + d.Name
	}
	for _, t := range ds.Tables {
		set("vdb_delta_rows", "table="+names[t.Table], float64(t.DeltaRows))
		set("vdb_delta_table_bytes", "table="+names[t.Table], float64(t.Bytes))
	}
	ls := s.locks.Stats()
	set("vdb_lock_entries", "", float64(ls.Entries))
	set("vdb_lock_bytes", "", float64(ls.Bytes))
	set("vdb_lock_waits_total", "", float64(ls.Waits))
	set("vdb_deadlocks_total", "", float64(ls.Deadlocks))
	set("vdb_lock_wait_timeouts_total", "", float64(ls.Timeouts))
	var oldest time.Duration
	for _, a := range s.src.Snapshots() {
		if a > oldest {
			oldest = a
		}
	}
	set("vdb_snapshot_age_max_seconds", "", oldest.Seconds())
}
