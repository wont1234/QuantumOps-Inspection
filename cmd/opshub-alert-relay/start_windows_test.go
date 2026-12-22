package main

import (
	"context"
	"golang.org/x/sys/windows/svc"
	"log"
	"os"
	"path/filepath"
	"testing"
)

func TestServiceLocalStartup(t *testing.T) {
	old, oldDir, oldLog := *configDir, dir, log.Writer()
	defer func() { *configDir = old; dir = oldDir; log.SetOutput(oldLog) }()
	path := t.TempDir()
	*configDir = path
	verify := func(expected uint32) {
		t.Helper()
		states := make(chan svc.Status, 4)
		specific, code := (runner{}).Execute(nil, nil, states)
		if !specific || code != expected || len(states) != 1 || (<-states).State != svc.StartPending {
			t.Fatalf("startup %v/%d expected %d", specific, code, expected)
		}
	}
	verify(103)
	if e := os.WriteFile(filepath.Join(path, "relay.dat"), []byte("invalid"), 0600); e != nil {
		t.Fatal(e)
	}
	verify(104)
	c := config{BotID: "example", Secret: "dummy", Token: "dummy", Platform: "https://example.invalid"}
	if e := persist(c); e != nil {
		t.Fatal(e)
	}
	verify(106)
	c.User, c.Binding = "user", "binding"
	if e := persist(c); e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	ready := make(chan struct{})
	if e := launch(ctx, true, ready); e != nil {
		t.Fatal(e)
	}
	select {
	case <-ready:
	default:
		t.Fatal("expected initialized state")
	}
}
