package rabbitmqinstall

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
)

// extractBundle unpacks the RabbitMQ bundle. The generic ziputil helper walks
// entries one by one, which costs minutes here because the Erlang tree holds
// thousands of small files and inflate is CPU bound; spreading files across
// workers cuts that down on multi-core hosts and degrades to the sequential
// behaviour on single-core ones.
func extractBundle(zipPath, destPath string) error {
	reader, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer reader.Close()

	if err := os.MkdirAll(destPath, 0755); err != nil {
		return err
	}

	prefix := filepath.Clean(destPath) + string(os.PathSeparator)
	files := make([]*zip.File, 0, len(reader.File))
	for _, file := range reader.File {
		if strings.HasPrefix(filepath.Base(file.Name), ".") {
			continue
		}
		target := filepath.Join(destPath, filepath.FromSlash(file.Name))
		if !strings.HasPrefix(filepath.Clean(target)+string(os.PathSeparator), prefix) {
			continue
		}
		if file.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return err
		}
		files = append(files, file)
	}

	workers := runtime.NumCPU()
	if workers > 8 {
		workers = 8
	}
	if workers < 1 {
		workers = 1
	}

	queue := make(chan *zip.File)
	var wg sync.WaitGroup
	var once sync.Once
	var aborted atomic.Bool
	var failure error

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for file := range queue {
				if aborted.Load() {
					continue
				}
				if err := writeZipEntry(file, filepath.Join(destPath, filepath.FromSlash(file.Name))); err != nil {
					once.Do(func() { failure = err })
					aborted.Store(true)
				}
			}
		}()
	}
	for _, file := range files {
		queue <- file
	}
	close(queue)
	wg.Wait()

	return failure
}

func writeZipEntry(file *zip.File, target string) error {
	rc, err := file.Open()
	if err != nil {
		return err
	}
	defer rc.Close()

	out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, file.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, rc); err != nil {
		out.Close()
		return fmt.Errorf("解压 %s 失败: %w", file.Name, err)
	}
	return out.Close()
}
