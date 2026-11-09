//go:build !linux

package maintenance

func Check() error         { return nil }
func Job() (func(), error) { return func() {}, nil }
