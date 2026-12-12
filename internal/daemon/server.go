package daemon

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"sync"
	"time"

	"github.com/E1aina2007/GXUNetManager/internal/config"
	"github.com/E1aina2007/GXUNetManager/internal/control"
	"github.com/E1aina2007/GXUNetManager/internal/network"
)

func Serve(ctx context.Context, listener net.Listener) error {
	m := newMonitor(network.Inspect)
	path, _ := config.Path()
	m.loadSettings(path)
	return serve(ctx, listener, m, m.state.Settings.Interval())
}

func serve(parent context.Context, listener net.Listener, monitor *monitor, interval time.Duration) error {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	monitor.refresh()

	var workers sync.WaitGroup
	workers.Go(func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		defer listener.Close()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				monitor.refresh()
			case <-monitor.changed:
				ticker.Reset(monitor.snapshot().Settings.Interval())
			}
		}
	})
	// 限制空闲连接数量，避免连续打开窗口挤占全部服务资源
	slots := make(chan struct{}, 16)
	for {
		conn, err := listener.Accept()
		if err != nil {
			if ctx.Err() != nil {
				workers.Wait()
				return nil
			}
			cancel()
			workers.Wait()
			return err
		}
		select {
		case slots <- struct{}{}:
			workers.Go(func() {
				defer func() { <-slots }()
				defer conn.Close()
				interrupted := context.AfterFunc(ctx, func() { conn.Close() })
				defer interrupted()
				if handle(conn, monitor) {
					cancel()
				}
			})
		default:
			conn.Close()
		}
	}
}

func handle(conn net.Conn, monitor *monitor) bool {
	if conn.SetDeadline(time.Now().Add(control.Timeout)) != nil {
		return false
	}
	decoder := json.NewDecoder(io.LimitReader(conn, control.MaxBytes))
	decoder.DisallowUnknownFields()
	var req control.Request
	reply := control.Response{Version: control.Protocol}
	stop := false
	switch {
	case decoder.Decode(&req) != nil:
		reply.Error = "invalid"
	case req.Version != control.Protocol:
		reply.Error = "version"
	case req.Action == control.Refresh:
		monitor.refresh()
	case req.Action == control.UpdateInterval:
		if monitor.setInterval(req.Seconds) != nil {
			reply.Error = "settings"
		}
	case req.Action == control.Stop:
		stop = true
	case req.Action != control.Status:
		reply.Error = "action"
	}
	// 先返回服务身份和当前状态，再关闭监听器
	reply.State = monitor.snapshot()
	return json.NewEncoder(conn).Encode(reply) == nil && stop
}
