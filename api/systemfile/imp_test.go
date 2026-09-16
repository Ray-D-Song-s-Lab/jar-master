package systemfile

import "testing"

func TestNormalizeWindowsDrivePrefix(t *testing.T) {
	tests := map[string]string{
		`/C:\`:            `C:\`,
		`\D:\data\backup`: `D:\data\backup`,
		`C:\data`:         `C:\data`,
		`\\server\share`:  `\\server\share`,
		`/var/lib`:        `/var/lib`,
	}

	for input, want := range tests {
		if got := normalizeWindowsDrivePrefix(input); got != want {
			t.Errorf("normalizeWindowsDrivePrefix(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestIsWindowsPathWithin(t *testing.T) {
	tests := []struct {
		base   string
		target string
		want   bool
	}{
		{`C:\`, `C:\Windows`, true},
		{`C:\Data`, `c:\data\backups`, true},
		{`C:\Data`, `C:\Data`, true},
		{`C:\Data`, `C:\Database`, false},
		{`C:\Data`, `D:\Data`, false},
	}

	for _, test := range tests {
		if got := isWindowsPathWithin(test.base, test.target); got != test.want {
			t.Errorf("isWindowsPathWithin(%q, %q) = %v, want %v", test.base, test.target, got, test.want)
		}
	}
}
