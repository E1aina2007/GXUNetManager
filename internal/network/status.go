// Package network 将系统网络信号转换成不含设备标识的状态
package network

import (
	"net"
	"net/netip"
)

// 仅标识已确认的校园 Wi-Fi，不传出其他网络的名称
type Campus string

const (
	CampusUnknown Campus = "unknown"
	CampusWiFi    Campus = "gxu-wlan"
	OtherWiFi     Campus = "other-wifi"
)

type Access string

const (
	Unknown      Access = "unknown"
	Disconnected Access = "disconnected"
	WaitingIP    Access = "waiting-ip"
	LocalOnly    Access = "local-only"
	Portal       Access = "possible-portal"
	Internet     Access = "internet"
)

type Status struct {
	Campus Campus `json:"campus"`
	Access Access `json:"access"`
}

// Inspect 只读取本机网卡与操作系统的联网提示，不探测认证服务器
func Inspect() Status {
	interfaces, err := net.Interfaces()
	if err != nil {
		return Status{CampusUnknown, Unknown}
	}
	best := Status{CampusUnknown, Disconnected}
	for _, nic := range interfaces {
		if nic.Flags&net.FlagUp == 0 || nic.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := nic.Addrs()
		s := inspectInterface(nic)
		if err != nil {
			s.Access = Unknown
		} else if !hasAddress(addrs) {
			s.Access = WaitingIP
		}
		// 固定在同一网卡上判断接入环境和连通性，避免其他出口掩盖校园网掉线
		best = prefer(best, s)
	}
	return best
}

func hasAddress(addrs []net.Addr) bool {
	for _, addr := range addrs {
		ip, ok := addr.(*net.IPNet)
		if !ok {
			continue
		}
		if a, ok := netip.AddrFromSlice(ip.IP); ok && a.Unmap().IsGlobalUnicast() {
			return true
		}
	}
	return false
}

func prefer(current, candidate Status) Status {
	if (current.Campus == CampusWiFi) != (candidate.Campus == CampusWiFi) {
		if candidate.Campus == CampusWiFi {
			return candidate
		}
		return current
	}
	rank := func(s Status) int {
		switch s.Access {
		case Internet:
			return 5
		case Portal:
			return 4
		case LocalOnly:
			return 3
		case Unknown:
			return 2
		case WaitingIP:
			return 1
		default:
			return 0
		}
	}
	if rank(candidate) > rank(current) {
		return candidate
	}
	return current
}
