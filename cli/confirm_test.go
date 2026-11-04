package cli

import (
	"errors"
	"strings"
	"testing"

	"jarmaster-go/util/diskutil"
)

func TestConfirmYN(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    bool
		wantErr bool
	}{
		{name: "yes", input: "Y\n", want: true},
		{name: "yes lowercase", input: "y\n", want: true},
		{name: "no", input: "N\n", want: false},
		{name: "no lowercase", input: "n\n", want: false},
		{name: "retry then yes", input: "maybe\nY\n", want: true},
		{name: "eof is no", input: "", want: false},
		{name: "whitespace eof is no", input: "  ", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out strings.Builder
			got, err := ConfirmYN(strings.NewReader(tt.input), &out, "continue? [Y/N] ")
			if (err != nil) != tt.wantErr {
				t.Fatalf("ConfirmYN error = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Fatalf("ConfirmYN = %v, want %v", got, tt.want)
			}
			if tt.name == "retry then yes" && !strings.Contains(out.String(), "请输入 Y 或 N") {
				t.Fatalf("expected retry hint, got %q", out.String())
			}
		})
	}
}

func TestConfirmRootDiskSpace(t *testing.T) {
	low := diskutil.Space{FreeBytes: 100 << 30, Checked: true}
	enough := diskutil.Space{FreeBytes: 200 << 30, Checked: true}

	t.Run("skip when not checked", func(t *testing.T) {
		if err := confirmRootDiskSpace(diskutil.Space{}, nil, strings.NewReader(""), &strings.Builder{}, true); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("skip when enough space", func(t *testing.T) {
		if err := confirmRootDiskSpace(enough, nil, strings.NewReader(""), &strings.Builder{}, true); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("lookup error", func(t *testing.T) {
		err := confirmRootDiskSpace(diskutil.Space{}, errors.New("statfs"), strings.NewReader(""), &strings.Builder{}, true)
		if err == nil || err.Error() != "statfs" {
			t.Fatalf("error = %v", err)
		}
	})
	t.Run("interactive yes", func(t *testing.T) {
		if err := confirmRootDiskSpace(low, nil, strings.NewReader("Y\n"), &strings.Builder{}, true); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("interactive no", func(t *testing.T) {
		err := confirmRootDiskSpace(low, nil, strings.NewReader("n\n"), &strings.Builder{}, true)
		if !errors.Is(err, errInitCancelled) {
			t.Fatalf("error = %v, want cancelled", err)
		}
	})
	t.Run("non interactive continues", func(t *testing.T) {
		var out strings.Builder
		if err := confirmRootDiskSpace(low, nil, strings.NewReader(""), &out, false); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), "警告：根目录可用容量过小") {
			t.Fatalf("warning = %q", out.String())
		}
	})
}

func TestDirectRunWarning(t *testing.T) {
	if DirectRunWarning() == "" {
		t.Fatal("expected warning text")
	}
}
