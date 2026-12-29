// Package storage is VDB's storage library for MySQL and MariaDB: it answers
// vdb.so's row requests (rows, locks, isolation, foreign keys,
// auto-increment, statistics, a client's table DDL) and reads the Source.
// MariaDB uses it too.
//
// It imports nothing else of VDB. What it needs from whatever runs it is in
// package host; what differs between databases is the Dialect. Only an engine
// imports it.
package storage

import (
	"context"
	"crypto/tls"
	"net"
	"strconv"
	"time"

	"vitess.io/vitess/go/vt/sqlparser"

	"github.com/virtual-db/vdb-mysql-storage/host"
	"github.com/virtual-db/vdb-mysql-storage/internal/collations"
	"github.com/virtual-db/vdb-mysql-storage/internal/engine"
	"github.com/virtual-db/vdb-mysql-storage/internal/innodb"
	"github.com/virtual-db/vdb-mysql-storage/internal/lock"
	"github.com/virtual-db/vdb-mysql-storage/internal/pushdown"
	"github.com/virtual-db/vdb-mysql-storage/internal/rewrite"
	"github.com/virtual-db/vdb-mysql-storage/internal/settings"
	"github.com/virtual-db/vdb-mysql-storage/internal/source"
	"github.com/virtual-db/vdb-mysql-storage/internal/sourcetls"
	"github.com/virtual-db/vdb-mysql-storage/internal/stats"
	"github.com/virtual-db/vdb-mysql-storage/mysqldef"
	"github.com/virtual-db/vdb-mysql-storage/protocol"
)

// SourceSettings are the Source connection settings.
type SourceSettings = settings.Source

// FKAction is a foreign key's referential action.
type FKAction = mysqldef.FKAction

// The referential actions.
const (
	FKRestrict = mysqldef.FKRestrict
	FKNoAction = mysqldef.FKNoAction
	FKCascade  = mysqldef.FKCascade
	FKSetNull  = mysqldef.FKSetNull
)

// Range is a part of a statement to remove, in bytes.
type Range = rewrite.Range

// Settings are what storage is built from.
type Settings struct {
	Source SourceSettings
	// CollationsUnderTest are treated as proven; for the proof suite only.
	CollationsUnderTest []string
	InsertBatch         int
	WriteBatch          int
	AutoIncrementGap    uint64
}

// Dialect is what differs between databases where rows are served.
type Dialect interface {
	Statements
	// SessionParams are the Source connection's session settings beyond the
	// common ones.
	SessionParams(s SourceSettings) map[string]string
	// ExplainRows reads the row estimate of an EXPLAIN FORMAT=JSON document.
	ExplainRows(doc []byte) (uint64, error)
	// ForeignKeyAction is what a foreign-key error says after ON DELETE and
	// ON UPDATE; "" leaves the clause out.
	ForeignKeyAction(a FKAction) string
	// ProvenCollations are the server's collations proven for order and for
	// equality.
	ProvenCollations() (order, equality []string)
	// PushdownConditions are the operators and functions a Source of that
	// version may evaluate beyond the comparisons.
	PushdownConditions(sourceVersion string) (operators, functions []string)
	// LockRules are the server's InnoDB rules for locking reads where the
	// servers differ. The zero value is MySQL's.
	LockRules() LockRules
}

// LockRules is where MariaDB's InnoDB differs from MySQL's.
type LockRules = engine.LockRules

// Storage serves rows. Build with New, then Connect.
type Storage struct {
	cfg     Settings
	host    host.DriverAPI
	dialect Dialect
	src     *source.Adapter
	proven  *collations.Proven
	locks   *lock.Manager
	stats   *stats.Stats
	handler *engine.Handler
	parser  *sqlparser.Parser
	tlsCfg  *tls.Config
	pushed  bool
}

// New builds storage and installs its hook on the end of every transaction.
// Nothing connects until Connect.
func New(cfg Settings, h host.DriverAPI, d Dialect) (*Storage, error) {
	parser, err := sqlparser.New(sqlparser.Options{MySQLServerVersion: "8.4.0"})
	if err != nil {
		return nil, err
	}
	order, equality := d.ProvenCollations()
	proven := collations.New(order, equality).Assume(cfg.CollationsUnderTest)
	locks := lock.New(h)
	locks.Define(innodb.Modes())
	h.OnTransactionEnd(locks.ReleaseAll)
	src := source.New(cfg.Source)
	src.SetDialect(d)
	return &Storage{cfg: cfg, host: h, dialect: d, src: src, locks: locks, proven: proven, parser: parser}, nil
}

// Connect sets up TLS to the Source and the service-account pools.
func (s *Storage) Connect(ctx context.Context) error {
	c := s.cfg.Source
	tlsCfg, err := sourcetls.Register(c.Host, c.SSLCA)
	if err != nil {
		return err
	}
	s.tlsCfg = tlsCfg
	s.src.SetCatalog(s.host.Catalog())
	s.src.SetEmitter(s.host.Emit)
	if err := s.src.Connect(ctx); err != nil {
		return err
	}
	ops, funcs := s.dialect.PushdownConditions(s.src.Version())
	pd, err := pushdown.New(pushdown.Entry{Operators: ops, Functions: funcs}, s.host.Transforms())
	if err != nil {
		return err
	}
	if !c.Pushdown {
		pd.Disable()
	}
	s.src.SetPushdown(pd)
	s.stats = stats.New(s.src, s.host, c.BusyThreads)
	s.src.SetRowLength(func(d *host.TableDef) uint64 {
		if d.Source == nil {
			return 0
		}
		if ts, ok := s.stats.Table(mysqldef.SourceDB(d.Source), d.Source.Table); ok {
			return ts.AvgRowLen
		}
		return 0
	})
	s.handler = engine.New(s.host, s.locks, s.stats, s.proven, engine.Config{BatchRows: c.BatchRows, BatchBytes: c.BatchBytes,
		InsertBatch: s.cfg.InsertBatch, WriteBatch: s.cfg.WriteBatch, AutoIncrementGap: s.cfg.AutoIncrementGap,
		StatementStarted: s.src.StatementStarted, ConnectionEnded: s.src.ConnectionEnded, ForeignKeyAction: s.dialect.ForeignKeyAction, Statements: s.dialect, Rules: s.dialect.LockRules()})
	return nil
}

// Serve answers one row connection from vdb.so until it closes.
func (s *Storage) Serve(c net.Conn, connID uint64) { s.handler.Serve(protocol.NewConn(c), connID) }

// ServeKill answers vdb.so's kill connection until it closes.
func (s *Storage) ServeKill(c net.Conn, _ uint64) { s.handler.ServeKill(protocol.NewConn(c)) }

// DropSessions ends every row connection's session (the server crashed).
func (s *Storage) DropSessions() {
	if s.handler != nil {
		s.handler.DropAllConnections()
	}
}

// Close closes the Source pools.
func (s *Storage) Close() error { return s.src.Close() }

// RefreshStatistics reads a database's statistics from the Source.
func (s *Storage) RefreshStatistics(ctx context.Context, db string) error {
	return s.stats.Refresh(ctx, db)
}

// RemoveEngineClause returns the parts of a statement that name a storage
// engine, which the server must not see.
func (s *Storage) RemoveEngineClause(statement string) []Range {
	return rewrite.EngineClauses(s.parser, statement)
}

// Source is the Source as the product and vdb-core read it.
type Source struct{ s *Storage }

// Source returns the reader.
func (s *Storage) Source() Source { return Source{s} }

// Reserve opens a snapshot for a statement (host.Source).
func (r Source) Reserve(info host.SessionInfo, ctx host.StmtContext) (host.SourceSnapshot, error) {
	return r.s.src.Reserve(info, ctx)
}

// Query runs one read-only statement of the product's on the background pool.
func (r Source) Query(ctx context.Context, sql string) ([][]host.Value, error) {
	return r.s.src.Background(ctx, source.RenderCatalog(sql))
}

// Version is the Source server's version.
func (r Source) Version() string { return r.s.src.Version() }

// TLS is the TLS configuration to the Source.
func (r Source) TLS() *tls.Config { return r.s.tlsCfg }

// TLSRequired reports whether a Source without TLS is refused: it is when a CA
// file is set.
func (r Source) TLSRequired() bool { return r.s.cfg.Source.SSLCA != "" }

// Addr is the Source's host:port.
func (r Source) Addr() string {
	return r.s.cfg.Source.Host + ":" + strconv.Itoa(r.s.cfg.Source.Port)
}

// SnapshotAges returns the age of each connection's open snapshot.
func (r Source) SnapshotAges() map[uint64]time.Duration { return r.s.src.Snapshots() }

var _ host.Source = Source{}
