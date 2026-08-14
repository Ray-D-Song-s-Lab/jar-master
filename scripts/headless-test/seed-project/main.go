package main

import (
	"database/sql"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

func main() {
	installDir := flag.String("install-dir", "", "jarmaster install directory")
	jarDir := flag.String("jar-dir", "", "directory containing the jar")
	serviceName := flag.String("service", "", "service / jar base name")
	deployPort := flag.String("port", "", "application listen port")
	flag.Parse()
	if *installDir == "" || *jarDir == "" || *serviceName == "" || *deployPort == "" {
		fmt.Fprintln(os.Stderr, "usage: headless-seed-project -install-dir DIR -jar-dir DIR -service NAME -port PORT")
		os.Exit(2)
	}

	dbPath := filepath.Join(*installDir, "run", "database", "manage.db")
	db, err := sql.Open("sqlite", dbPath+"?_journal_mode=WAL&_foreign_keys=on")
	if err != nil {
		fail(err)
	}
	defer db.Close()

	projectID := fmt.Sprintf("headless%d%d", time.Now().Unix(), os.Getpid())
	createDate := time.Now().Format("2006-01-02 15:04:05")
	_, err = db.Exec(`INSERT INTO DepolyProject (
		ProjectID, ProjectName, ServiceName, JarPackagePath, DepolyPort,
		DepolyBeforeParam, DepolyAfterParam, CreateDate, LastDepolyDate,
		DependService, DepolyRemark, DepolyType, SortNum, GroupGuid,
		JavaHome, JavaRuntime, NeedWatch
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		projectID, "Headless CI", *serviceName, *jarDir, *deployPort,
		"-Djava.awt.headless=true", "", createDate, "",
		"", "headless-test", "", 0, "",
		"", "embedded-8", "false",
	)
	if err != nil {
		fail(err)
	}
	fmt.Println(projectID)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
