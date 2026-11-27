package mysqlbackuputil

import (
	"bufio"
	"io"
	"jarmaster-go/util/taskexec"
	"os"
	"strings"
)

func runCommand(logFn func(string), name string, args ...string) error {
	cmd := taskexec.Command(name, args...)
	reader, writer := io.Pipe()
	cmd.Stdout = writer
	cmd.Stderr = writer
	if err := cmd.Start(); err != nil {
		_ = writer.Close()
		return err
	}
	done := make(chan error, 1)
	go func() {
		waitErr := cmd.Wait()
		_ = writer.Close()
		done <- waitErr
	}()
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		if line := scanner.Text(); line != "" && logFn != nil {
			logFn(line)
		}
	}
	scanErr := scanner.Err()
	if scanErr != nil {
		_ = taskexec.Kill(cmd)
	}
	_ = reader.CloseWithError(io.EOF)
	waitErr := <-done
	if scanErr != nil {
		return scanErr
	}
	return waitErr
}

func mergeEnv(base, overrides []string) []string {
	result := append([]string(nil), base...)
	index := make(map[string]int, len(result))
	for i, item := range result {
		if name, _, ok := strings.Cut(item, "="); ok {
			index[name] = i
		}
	}
	for _, item := range overrides {
		name, _, ok := strings.Cut(item, "=")
		if !ok {
			continue
		}
		if i, exists := index[name]; exists {
			result[i] = item
			continue
		}
		index[name] = len(result)
		result = append(result, item)
	}
	return result
}

func runCommandEnv(logFn func(string), extraEnv []string, name string, args ...string) error {
	cmd := taskexec.Command(name, args...)
	if len(extraEnv) > 0 {
		cmd.Env = mergeEnv(os.Environ(), extraEnv)
	}
	reader, writer := io.Pipe()
	cmd.Stdout = writer
	cmd.Stderr = writer
	if err := cmd.Start(); err != nil {
		_ = writer.Close()
		return err
	}
	done := make(chan error, 1)
	go func() {
		waitErr := cmd.Wait()
		_ = writer.Close()
		done <- waitErr
	}()
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		if line := scanner.Text(); line != "" && logFn != nil {
			logFn(line)
		}
	}
	scanErr := scanner.Err()
	if scanErr != nil {
		_ = taskexec.Kill(cmd)
	}
	_ = reader.CloseWithError(io.EOF)
	waitErr := <-done
	if scanErr != nil {
		return scanErr
	}
	return waitErr
}
