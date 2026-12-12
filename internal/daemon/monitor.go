// Package daemon 管理唯一的检测任务和来自本机的控制请求
package daemon

import (
	"os"
	"sync"
	"time"

	"github.com/E1aina2007/GXUNetManager/internal/control"
	"github.com/E1aina2007/GXUNetManager/internal/network"
)

type monitor struct {
	mu      sync.Mutex
	inspect func() network.Status
	state   control.State
}

func newMonitor(inspect func() network.Status) *monitor {
	return &monitor{
		inspect: inspect,
		state: control.State{
			PID:       os.Getpid(),
			StartedAt: time.Now(),
			Network:   network.Status{Campus: network.CampusUnknown, Access: network.Unknown},
		},
	}
}

func (m *monitor) snapshot() control.State {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.state
}

// refresh 合并定时检测和手动请求，慢网卡不阻塞菜单和停止操作
func (m *monitor) refresh() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.state.Checking {
		return
	}
	m.state.Checking = true
	go func() {
		status := m.inspect()
		m.mu.Lock()
		defer m.mu.Unlock()
		m.state.Network = status
		m.state.CheckedAt = time.Now()
		m.state.Checking = false
	}()
}
