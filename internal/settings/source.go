// Package settings holds the Source connection settings. The product that
// uses this library reads and checks them (vdb-mysql, internal/config).
package settings

import "time"

// Source holds the Source connection settings.
type Source struct {
	Host      string
	Port      int
	User      string
	Password  string
	Databases []string
	SSLCA     string // VDB_SOURCE_SSL_CA: PEM file; empty checks no certificate

	MaxConnections int
	ConnectWait    time.Duration
	RequestTimeout time.Duration
	MaxSourceRows  int64
	RetryWindow    time.Duration
	Snapshot       bool
	SnapshotIdle   time.Duration
	SnapshotMaxAge time.Duration
	SnapshotPolicy string // strict or relaxed
	BusyThreads    int
	LogSize        int
	LogFile        string
	Pushdown       bool
	BatchRows      int
	BatchBytes     int
	LookupBatch    int
	ReadAhead      bool // VDB_SOURCE_READ_AHEAD: send a cursor's next Source request while its last batch is used
	EnvID          string
}
