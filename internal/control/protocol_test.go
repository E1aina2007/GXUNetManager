package control

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"testing"
	"time"
)

func TestUserEndpoint(t *testing.T) {
	e, err := UserEndpoint()
	if err != nil {
		t.Fatal(err)
	}
	// 测试端点不碰用户正在运行的服务
	e.path += fmt.Sprintf("-%d", os.Getpid())
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if _, err := e.Call(ctx, Status); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("before start: %v", err)
	}
	l, err := e.Listen()
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if other, err := e.Listen(); err == nil {
		other.Close()
		t.Fatal("two listeners acquired the same endpoint")
	}
	finished := make(chan error, 1)
	go func() {
		c, err := l.Accept()
		if err != nil {
			finished <- err
			return
		}
		defer c.Close()
		var r Request
		if err := json.NewDecoder(c).Decode(&r); err != nil {
			finished <- err
			return
		}
		if r.Action != Status || r.Version != Protocol {
			finished <- fmt.Errorf("bad request: %+v", r)
			return
		}
		finished <- json.NewEncoder(c).Encode(Response{Version: Protocol, State: State{PID: 123, StartedAt: time.Now()}})
	}()
	s, err := e.Call(ctx, Status)
	if err != nil || s.PID != 123 {
		t.Fatalf("call: %+v %v", s, err)
	}
	if err := <-finished; err != nil {
		t.Fatal(err)
	}
}

func TestRefuseUnresponsiveAndMismatchedPeers(t *testing.T) {
	for _, reply := range []string{`{"version":0}`, `{"version":1,"state":{}}`, ""} {
		t.Run(reply, func(t *testing.T) {
			c, peer := net.Pipe()
			defer c.Close()
			defer peer.Close()
			go func() {
				var req Request
				if json.NewDecoder(peer).Decode(&req) == nil && reply != "" {
					fmt.Fprintln(peer, reply)
				}
			}()
			ctx, cancel := context.WithTimeout(t.Context(), 150*time.Millisecond)
			defer cancel()
			_, err := exchange(ctx, c, Request{Version: Protocol, Action: Status})
			if err == nil || errors.Is(err, ErrNotRunning) {
				t.Fatalf("unsafe start decision: %v", err)
			}
		})
	}
}
