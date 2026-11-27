package main

import (
	"context"
	"flag"
	"fmt"
	"github.com/kardianos/service"
	"jarmaster-go/appservice"
	"jarmaster-go/util/backupjobs"
	"jarmaster-go/util/backupservice"
	"jarmaster-go/util/configutil"
	"jarmaster-go/util/databaseutil"
	"jarmaster-go/util/installlayout"
	"jarmaster-go/util/maintenance"
	"jarmaster-go/util/taskexec"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
)

type program struct {
	engine string
	cancel context.CancelFunc
	done   chan struct{}
	logger service.Logger
}

func (p *program) Start(service.Service) error {
	ctx, cancel := context.WithCancel(context.Background())
	p.cancel = cancel
	p.done = make(chan struct{})
	go func() {
		defer close(p.done)
		if err := appservice.RunBackupWorker(ctx, p.engine); err != nil {
			fmt.Fprintln(os.Stderr, err)
			_ = backupjobs.Heartbeat(backupjobs.Worker{Engine: p.engine, Error: err.Error()})
			if p.logger != nil {
				_ = p.logger.Error(err)
			}
			os.Exit(1)
		}
	}()
	return nil
}
func (p *program) Stop(service.Service) error {
	p.cancel()
	select {
	case <-p.done:
		return nil
	case <-time.After(60 * time.Second):
		return fmt.Errorf("backup worker stop timed out")
	}
}
func main() {
	root := flag.String("root", "", "absolute JarMaster installation directory")
	engine := flag.String("engine", "", "mysql or postgres")
	console := flag.Bool("console", false, "run in foreground")
	flag.Parse()
	if !filepath.IsAbs(*root) || !backupjobs.ValidEngine(*engine) {
		fmt.Fprintln(os.Stderr, "--root and --engine are required")
		os.Exit(2)
	}
	if err := os.Chdir(*root); err != nil {
		panic(err)
	}
	if err := installlayout.Initialize(*root, false); err != nil {
		panic(err)
	}
	if err := taskexec.ProtectWorker(); err != nil {
		panic(err)
	}
	release, lockErr := maintenance.Job()
	if lockErr != nil {
		panic(lockErr)
	}
	defer release()
	configutil.Init()
	if err := databaseutil.InitDataBase(); err != nil {
		panic(err)
	}
	if err := backupjobs.Init(); err != nil {
		panic(err)
	}
	p := &program{engine: *engine}
	if *console {
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer cancel()
		if err := appservice.RunBackupWorker(ctx, *engine); err != nil {
			panic(err)
		}
		return
	}
	s, err := service.New(p, backupservice.Config(*root, *engine, ""))
	if err != nil {
		panic(err)
	}
	p.logger, _ = s.Logger(nil)
	if err = s.Run(); err != nil {
		panic(err)
	}
}
