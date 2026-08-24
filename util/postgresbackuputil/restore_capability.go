package postgresbackuputil

import "jarmaster-go/util/dbutil"

// RestoreCapability describes whether JarMaster may replace the connected
// PostgreSQL cluster automatically.
type RestoreCapability struct {
	Available   bool
	Reason      string
	ServiceName string
	DataPath    string
}

// AutomaticRestoreCapability is implemented per platform because only the
// Windows native-service path needs the extra out-of-band checks.
func AutomaticRestoreCapability(target dbutil.Target) RestoreCapability {
	return automaticRestoreCapability(target)
}

// ValidateAutomaticRestoreSource verifies that a backup belongs to the same
// controlled local Windows instance before a physical replacement.
func ValidateAutomaticRestoreSource(setRoot string, target dbutil.Target) error {
	return validateAutomaticRestoreSource(setRoot, target)
}
