package svc

import (
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestStartDoesNotWaitForInitialization(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	program := NewProgram("", func() *gin.Engine {
		close(started)
		<-release
		return gin.New()
	})

	if err := program.Start(nil); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("initialization did not start asynchronously")
	}

	close(release)
	if err := program.Stop(nil); err != nil {
		t.Fatalf("Stop() error = %v", err)
	}
}
