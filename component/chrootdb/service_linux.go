//go:build linux

package chrootdb

// ServiceActive uses the bundle's systemd unit on Linux. Defining the method
// on Kind lets Windows use the configured native service name without changing
// callers such as the database API and the backup restore path.
func (k Kind) ServiceActive() bool { return k.Bundle.ServiceActive() }

func (k Kind) ControlService(action string) (string, error) {
	return k.Bundle.ControlService(action)
}
