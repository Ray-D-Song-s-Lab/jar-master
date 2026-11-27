//go:build !linux

package appservice

func recoverBackupResources(engine string) error { return nil }
