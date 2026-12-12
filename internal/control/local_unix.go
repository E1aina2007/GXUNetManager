//go:build linux || darwin

package control

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/unix"
)

type Endpoint struct{ path string }

func UserEndpoint() (Endpoint, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return Endpoint{}, err
	}
	dir := filepath.Join(base, "GXUNetManager")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return Endpoint{}, err
	}
	// 父目录必须是当前用户独占的真实目录
	info, err := os.Lstat(dir)
	if err != nil {
		return Endpoint{}, err
	}
	if !info.IsDir() || info.Mode().Perm()&0077 != 0 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Getuid()) {
		return Endpoint{}, errors.New("服务目录权限不安全")
	}
	return Endpoint{path: filepath.Join(dir, "agent.sock")}, nil
}

type lockedListener struct {
	net.Listener
	lock *os.File
}

func (l *lockedListener) Close() error {
	err := l.Listener.Close()
	l.lock.Close()
	return err
}

func (e Endpoint) Listen() (net.Listener, error) {
	lock, err := os.OpenFile(e.path+".lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	// 持有排他锁后才可清理异常退出留下的套接字
	if err := unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		lock.Close()
		return nil, err
	}
	if info, err := os.Lstat(e.path); err == nil && info.Mode()&os.ModeSocket != 0 {
		if err := os.Remove(e.path); err != nil {
			lock.Close()
			return nil, err
		}
	}
	listener, err := net.Listen("unix", e.path)
	if err != nil {
		lock.Close()
		return nil, err
	}
	return &lockedListener{listener, lock}, nil
}

func (e Endpoint) dial(ctx context.Context) (net.Conn, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", e.path)
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, unix.ECONNREFUSED) {
		return nil, ErrNotRunning
	}
	return conn, err
}
