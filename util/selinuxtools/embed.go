// Package selinuxtools supplies the Linux installer with SELinux commands.
package selinuxtools

import "io/fs"

var resources fs.FS
var helperPath string

// SetEmbeddedHelper registers the release resource before handling commands.
func SetEmbeddedHelper(files fs.FS, path string) {
	resources, helperPath = files, path
}
