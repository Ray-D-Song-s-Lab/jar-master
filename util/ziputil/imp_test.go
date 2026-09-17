package ziputil

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAsyncZipFinalizerRunsBeforeCompletion(t *testing.T) {
	t.Chdir(t.TempDir())
	source := "source.apk"
	destination := "archive.zip"
	if err := os.WriteFile(source, []byte("apk"), 0600); err != nil {
		t.Fatal(err)
	}

	started := make(chan error, 1)
	release := make(chan struct{})
	AsyncZipWithFinalizer(source, destination, "zip-finalizer", func() error {
		_, err := os.Stat(destination)
		started <- err
		<-release
		return nil
	})
	waitForFinalizer(t, started)
	if got := GetProgress("zip-finalizer"); got >= 100 {
		t.Fatalf("progress reached %d before zip finalizer completed", got)
	}
	close(release)
	waitForProgress(t, "zip-finalizer", 100)
}

func TestAsyncUnzipFinalizerRunsBeforeCompletion(t *testing.T) {
	t.Chdir(t.TempDir())
	archive := "source.zip"
	createTestZip(t, archive, "nested/app.apk", "apk")
	destination := "unpacked"

	started := make(chan error, 1)
	release := make(chan struct{})
	AsyncUnzipWithFinalizer(archive, destination, "unzip-finalizer", func() error {
		_, err := os.Stat(filepath.Join(destination, "nested", "app.apk"))
		started <- err
		<-release
		return nil
	})
	waitForFinalizer(t, started)
	if got := GetProgress("unzip-finalizer"); got >= 100 {
		t.Fatalf("progress reached %d before unzip finalizer completed", got)
	}
	close(release)
	waitForProgress(t, "unzip-finalizer", 100)
}

func waitForFinalizer(t *testing.T, started <-chan error) {
	t.Helper()
	select {
	case err := <-started:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("finalizer did not start")
	}
}

func waitForProgress(t *testing.T, guid string, want int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if GetProgress(guid) == want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("progress for %s did not reach %d", guid, want)
}

func createTestZip(t *testing.T, path, name, content string) {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	entry, err := writer.Create(name)
	if err == nil {
		_, err = entry.Write([]byte(content))
	}
	if closeErr := writer.Close(); err == nil {
		err = closeErr
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		t.Fatal(err)
	}
}
