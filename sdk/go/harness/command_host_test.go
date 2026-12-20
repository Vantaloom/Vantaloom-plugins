package harness

import (
	"context"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestCommandHostReconnect(t *testing.T) {
	host := NewCommandHost()
	defer host.Close()
	server := httptest.NewServer(host)
	defer server.Close()
	connect := func() *CommandClient {
		return &CommandClient{HTTP: server.Client(), Endpoint: func(context.Context) (string, string, error) {
			return server.Listener.Addr().String(), "", nil
		}}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	ctx = WithConversationID(ctx, "test")
	command := "echo before; sleep 0.3; echo after"
	if runtime.GOOS == "windows" {
		command = "echo before; Start-Sleep -Milliseconds 300; echo after"
	}
	first, err := connect().Start(ctx, ExecSpec{Command: command, Background: true, WaitDuration: time.Millisecond, Cwd: t.TempDir()})
	if err != nil || !first.Running {
		t.Fatalf("start: %v %+v", err, first)
	}
	next := connect()
	list, err := next.List(ctx, "test")
	if err != nil || len(list) != 1 || list[0].ShellID != first.ShellID {
		t.Fatalf("list: %v %+v", err, list)
	}
	event, err := next.NextEvent(ctx)
	if err != nil || event == nil || event.Kind != "exited" {
		t.Fatalf("exit: %v %+v", err, event)
	}
	last, err := next.ReadOutput(ctx, first.ShellID, 0, 0, 1024)
	if err != nil || last.ExitCode == nil || *last.ExitCode != 0 || !strings.Contains(last.Output, "before") || !strings.Contains(last.Output, "after") {
		t.Fatalf("output: %v %+v", err, last)
	}
}
