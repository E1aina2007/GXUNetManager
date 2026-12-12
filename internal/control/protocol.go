// Package control 提供用户进程间的单次请求与响应协议
package control

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"time"

	"github.com/E1aina2007/GXUNetManager/internal/network"
)

const (
	Protocol = 1
	Status   = "status"
	Refresh  = "refresh"
	Stop     = "stop"
	// 限制本机异常客户端占用的连接时间和数据量
	Timeout  = 3 * time.Second
	MaxBytes = 8192
)

var (
	ErrNotRunning = errors.New("后台服务尚未运行")
	ErrProtocol   = errors.New("服务版本不兼容，请使用同一版本的启动器与服务")
)

type Request struct {
	Version int    `json:"version"`
	Action  string `json:"action"`
}

type State struct {
	PID       int            `json:"pid"`
	StartedAt time.Time      `json:"startedAt"`
	CheckedAt time.Time      `json:"checkedAt"`
	Checking  bool           `json:"checking"`
	Network   network.Status `json:"network"`
}

type Response struct {
	Version int    `json:"version"`
	State   State  `json:"state"`
	Error   string `json:"error,omitempty"`
}

// Call 仅在端点明确不存在时返回 ErrNotRunning，其他错误不能触发自动拉起
func (e Endpoint) Call(ctx context.Context, action string) (State, error) {
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	conn, err := e.dial(ctx)
	if err != nil {
		return State{}, err
	}
	defer conn.Close()
	return exchange(ctx, conn, action)
}

func exchange(ctx context.Context, conn net.Conn, action string) (State, error) {
	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		return State{}, err
	}
	disconnect := context.AfterFunc(ctx, func() { conn.Close() })
	defer disconnect()
	if err := json.NewEncoder(conn).Encode(Request{Protocol, action}); err != nil {
		return State{}, err
	}
	var reply Response
	if err := json.NewDecoder(io.LimitReader(conn, MaxBytes)).Decode(&reply); err != nil {
		return State{}, err
	}
	if reply.Version != Protocol || reply.Error == "version" {
		return State{}, ErrProtocol
	}
	if reply.Error != "" || reply.State.PID <= 0 || reply.State.StartedAt.IsZero() {
		return State{}, errors.New("后台服务未确认操作")
	}
	return reply.State, nil
}
