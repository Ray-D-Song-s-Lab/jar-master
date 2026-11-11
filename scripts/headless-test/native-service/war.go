package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

func warSmoke() (resultErr error) {
	port := strconv.Itoa(freePort())
	name := fmt.Sprintf("headless-war-%d", os.Getpid())
	if err := post("/war/insert", map[string]string{
		"projectName": name, "serviceName": name, "warPort": port,
		"contextPath": "/", "javaRuntime": "embedded-17", "initMemorySize": "64", "maxMemorySize": "128",
	}, nil); err != nil {
		return err
	}
	var result struct{ Obj []struct{ ProjectID string } }
	if err := post("/war/list", map[string]string{"projectName": name}, &result); err != nil {
		return err
	}
	if len(result.Obj) != 1 || result.Obj[0].ProjectID == "" {
		return fmt.Errorf("WAR smoke project not found")
	}
	project := map[string]string{"projectID": result.Obj[0].ProjectID}
	defer func() {
		for _, endpoint := range []string{"/depoly/stop", "/depoly/uninstall", "/war/delete"} {
			if err := post(endpoint, project, nil); err != nil && resultErr == nil {
				resultErr = err
			}
		}
	}()

	const marker = "JarMaster WAR fixture"
	var archive bytes.Buffer
	war := zip.NewWriter(&archive)
	file, err := war.Create("index.html")
	if err != nil {
		return err
	}
	if _, err := io.WriteString(file, marker); err != nil {
		return err
	}
	if err := war.Close(); err != nil {
		return err
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	for field, value := range map[string]string{"projectID": project["projectID"], "chunkCount": "1", "chunkIndex": "0"} {
		if err := form.WriteField(field, value); err != nil {
			return err
		}
	}
	part, err := form.CreateFormFile("file", "smoke.war")
	if err != nil {
		return err
	}
	if _, err := archive.WriteTo(part); err != nil {
		return err
	}
	if err := form.Close(); err != nil {
		return err
	}
	if err := request("/depoly/upload", form.FormDataContentType(), &body, nil); err != nil {
		return err
	}
	for _, endpoint := range []string{"/depoly/install", "/depoly/start"} {
		if err := post(endpoint, project, nil); err != nil {
			return err
		}
	}
	probe := &http.Client{Timeout: time.Second}
	for deadline := time.Now().Add(45 * time.Second); time.Now().Before(deadline); {
		resp, err := probe.Get("http://127.0.0.1:" + port + "/index.html")
		if err == nil {
			content, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK && strings.Contains(string(content), marker) {
				log.Print("WAR smoke deployment passed")
				return nil
			}
		}
		time.Sleep(time.Second)
	}
	var running struct{ Obj string }
	_ = post("/depoly/getRunningLog", project, &running)
	if runtime.GOOS == "windows" {
		status, _ := exec.Command("sc.exe", "query", name).CombinedOutput()
		log.Printf("WAR service status:\n%s", status)
	}
	dir := filepath.Join(*install, "run", "depoly-war", name)
	for _, path := range []string{
		filepath.Join(dir, name+".xml"), filepath.Join(dir, name+".wrapper.log"),
		filepath.Join(dir, "deploylog", name+".wrapper.log"), filepath.Join(dir, "deploylog", name+".err.log"),
	} {
		data, err := os.ReadFile(path)
		if err != nil {
			log.Printf("WAR diagnostic %s: %v", path, err)
			continue
		}
		log.Printf("WAR diagnostic %s:\n%s", path, data[max(0, len(data)-8192):])
	}
	return fmt.Errorf("WAR service %s did not serve the fixture: %s", name, running.Obj)
}
