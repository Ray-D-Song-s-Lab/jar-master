package postgresbackuputil

type BackupResult struct {
	Path             string
	SizeBytes        int64
	ManifestPath     string
	BackupStartLSN   string
	BackupEndLSN     string
	SystemIdentifier string
	ReplicationSlot  string
}
