//go:build !windows

package network

import "net"

// 非 Windows 平台先保留链路和地址检查，不从 IP 地址推测校园网身份
func inspectInterface(_ net.Interface) Status {
	return Status{CampusUnknown, Unknown}
}
