package daemon

import (
	"context"
	"encoding/json"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/E1aina2007/GXUNetManager/internal/control"
	"github.com/E1aina2007/GXUNetManager/internal/network"
)

func TestConcurrentRefresh(t *testing.T) {
	var calls atomic.Int32
	ready := make(chan struct{})
	m := newMonitor(func() network.Status {
		calls.Add(1)
		<-ready
		return network.Status{Campus: network.CampusWiFi, Access: network.LocalOnly}
	})
	var group sync.WaitGroup
	for range 40 {
		group.Go(m.refresh)
	}
	group.Wait()
	if !m.snapshot().Checking {
		t.Fatal("probe did not start")
	}
	close(ready)
	deadline := time.Now().Add(2 * time.Second)
	for m.snapshot().Checking && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	s := m.snapshot()
	if s.Network.Access != network.LocalOnly || s.CheckedAt.IsZero() || calls.Load() != 1 {
		t.Fatalf("state %+v, calls %d", s, calls.Load())
	}
}

func TestRejectInvalidCommands(t *testing.T) {
	cases := map[string]string{
		`{"version":0,"action":"stop"}`:           "version",
		`{"version":1,"action":"unknown"}`:        "action",
		`{"version":1,"action":"stop","extra":1}`: "invalid",
		strings.Repeat("a", control.MaxBytes+1):   "invalid",
	}
	for raw, want := range cases {
		client, server := net.Pipe()
		client.SetDeadline(time.Now().Add(2 * time.Second))
		stop := make(chan bool, 1)
		go func() {
			defer server.Close()
			stop <- handle(server, newMonitor(nil))
		}()
		go func() { _, _ = client.Write([]byte(raw + "\n")) }()
		var r control.Response
		err := json.NewDecoder(client).Decode(&r)
		client.Close()
		if err != nil || r.Error != want || <-stop {
			t.Fatalf("%v: %v", r, err)
		}
	}
}

func TestTimerAndGracefulStop(t *testing.T) {
	// 回环端口仅用于测试控制协议，发行版只用系统本机端点
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	var ticks atomic.Int32
	m := newMonitor(func() network.Status {
		ticks.Add(1)
		return network.Status{Campus: network.OtherWiFi, Access: network.Internet}
	})
	done := make(chan error, 1)
	go func() { done <- serve(ctx, l, m, 20*time.Millisecond) }()
	for ticks.Load() < 2 && ctx.Err() == nil {
		time.Sleep(time.Millisecond)
	}
	if ctx.Err() != nil {
		t.Fatal("no background polling")
	}
	idle, err := net.DialTimeout("tcp", l.Addr().String(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer idle.Close()
	for _, action := range []string{control.Status, control.Refresh, control.Stop} {
		c, err := net.DialTimeout("tcp", l.Addr().String(), time.Second)
		if err != nil {
			t.Fatal(err)
		}
		c.SetDeadline(time.Now().Add(time.Second))
		if err = json.NewEncoder(c).Encode(control.Request{Version: control.Protocol, Action: action}); err != nil {
			t.Fatal(err)
		}
		var r control.Response
		err = json.NewDecoder(c).Decode(&r)
		c.Close()
		if err != nil || r.Error != "" || r.State.CheckedAt.IsZero() {
			t.Fatalf("%s: %+v, %v", action, r, err)
		}
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("idle client blocked stop")
	}
}
