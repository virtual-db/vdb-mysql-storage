package host

type Config struct {
	PluginDir        string
	MemoryReserve    float64
	DeltaMaxBytes    uint64
	CountDeclineKeys int
	LookupBatch      int
}
type Server interface {
	Run() error
	Stop() error
}
type SourceProvider interface{ Source() Source }
type MemoryProber interface {
	MemoryProbe() (rss uint64, err error)
}
