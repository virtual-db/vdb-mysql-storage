# vdb-mysql-storage

VDB's storage library for MySQL. MariaDB uses it too. It answers `vdb.so`'s row requests and reads the Source.

It imports nothing else of VDB, and only an engine (`vdb-mysql-engine`) imports it.
