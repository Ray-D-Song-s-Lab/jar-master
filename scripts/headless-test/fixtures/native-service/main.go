package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log"
	"net"
	"net/http"
	"os"
)

var version = "fixture-v1"

func main() {
	if os.Getenv("FIXTURE_MODE") == "exit" {
		log.Fatal("injected fixture startup exit")
	}
	token, err := os.ReadFile("native-token")
	if os.IsNotExist(err) {
		var entropy [12]byte
		_, _ = rand.Read(entropy[:])
		token = []byte(hex.EncodeToString(entropy[:]))
		err = os.WriteFile("native-token", token, 0600)
	}
	if err != nil {
		log.Fatal(err)
	}
	cwd, err := os.Getwd()
	if err != nil {
		log.Fatal(err)
	}
	other := os.Getenv("FIXTURE_OTHER_DATA")
	program := os.Getenv("FIXTURE_PROTECTED_PROGRAM")
	out := map[string]any{
		"version": version, "cwd": cwd, "token": string(token), "args": os.Args[1:], "env": os.Getenv("FIXTURE_ENV"),
	}
	if other != "" {
		_, err := os.ReadFile(other)
		out["otherDataDenied"] = os.IsPermission(err)
	}
	if program != "" {
		file, err := os.OpenFile(program, os.O_WRONLY, 0)
		if err == nil {
			_ = file.Close()
		}
		out["programWriteDenied"] = os.IsPermission(err)
	}
	log.Println("native service fixture", version)
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		if os.Getenv("FIXTURE_MODE") == "unhealthy" {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/report", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(out)
	})
	log.Fatal(http.ListenAndServe(net.JoinHostPort("127.0.0.1", os.Getenv("FIXTURE_PORT")), mux))
}
