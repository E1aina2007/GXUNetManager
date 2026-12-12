package control

import (
	"context"
	"errors"
	"net"
	"os"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

type Endpoint struct {
	path string
	sid  string
}

// UserEndpoint 为每个 Windows 用户分配独立管道，两个入口共享相同地址
func UserEndpoint() (Endpoint, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return Endpoint{}, err
	}
	sid := user.User.Sid.String()
	return Endpoint{path: `\\.\pipe\GXUNetManager-` + sid, sid: sid}, nil
}

func (e Endpoint) Listen() (net.Listener, error) {
	// 仅允许当前用户连接，首个管道实例同时充当单实例锁
	return winio.ListenPipe(e.path, &winio.PipeConfig{
		SecurityDescriptor: "D:P(A;;GA;;;" + e.sid + ")",
		InputBufferSize:    MaxBytes, OutputBufferSize: MaxBytes,
	})
}

func (e Endpoint) dial(ctx context.Context) (net.Conn, error) {
	conn, err := winio.DialPipeContext(ctx, e.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNotRunning
	}
	return conn, err
}
