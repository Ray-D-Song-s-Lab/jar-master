//go:build !linux

package installlayout

func validateRoot(string) error                                { return nil }
func validateOwnedFile(string, bool) error                     { return nil }
func Prepare(string, bool) error                               { return nil }
func CheckService(string, string, ...string) error             { return nil }
func serviceInstalled(string, string, ...string) (bool, error) { return false, nil }
func Relabel(string, bool) error                               { return nil }
