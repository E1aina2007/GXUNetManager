package network

import (
	"net"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	hintForInterface = windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetNetworkConnectivityHintForInterface")
	wlan             = windows.NewLazySystemDLL("wlanapi.dll")
	openHandle       = wlan.NewProc("WlanOpenHandle")
	queryInterface   = wlan.NewProc("WlanQueryInterface")
	freeMemory       = wlan.NewProc("WlanFreeMemory")
	closeHandle      = wlan.NewProc("WlanCloseHandle")
)

func inspectInterface(nic net.Interface) Status {
	index := uint32(nic.Index)
	status := Status{CampusUnknown, connectivity(index)}
	row := windows.MibIfRow2{InterfaceIndex: index}
	if windows.GetIfEntry2Ex(windows.MibIfEntryNormalWithoutStatistics, &row) == nil && row.Type == windows.IF_TYPE_IEEE80211 {
		status.Campus = currentWiFi(&row.InterfaceGuid)
	}
	return status
}

// 对应 nldef.h 中的 NL_NETWORK_CONNECTIVITY_HINT
type connectivityHint struct {
	Level, Cost                          uint32
	ApproachingLimit, OverLimit, Roaming byte
}

func connectivity(index uint32) Access {
	// 旧系统或禁用联网提示时保留未知状态
	if hintForInterface.Find() != nil {
		return Unknown
	}
	var hint connectivityHint
	result, _, _ := hintForInterface.Call(uintptr(index), uintptr(unsafe.Pointer(&hint)))
	if result != 0 {
		return Unknown
	}
	switch hint.Level {
	case 1, 2:
		return LocalOnly
	case 3:
		return Internet
	case 4:
		return Portal
	default:
		return Unknown
	}
}

// 只取 WLAN_CONNECTION_ATTRIBUTES 中截至 DOT11_SSID 的前缀
type connectionPrefix struct {
	State, Mode uint32
	Profile     [256]uint16
	Length      uint32
	SSID        [32]byte
}

func currentWiFi(id *windows.GUID) Campus {
	if openHandle.Find() != nil || queryInterface.Find() != nil || freeMemory.Find() != nil || closeHandle.Find() != nil {
		return CampusUnknown
	}
	var version uint32
	var client windows.Handle
	result, _, _ := openHandle.Call(2, 0, uintptr(unsafe.Pointer(&version)), uintptr(unsafe.Pointer(&client)))
	if result != 0 {
		return CampusUnknown
	}
	defer closeHandle.Call(uintptr(client), 0)

	// 只询问已连接的网络，拒绝位置权限时不枚举周边热点
	const currentConnection = 7
	var size uint32
	var info *connectionPrefix
	result, _, _ = queryInterface.Call(uintptr(client), uintptr(unsafe.Pointer(id)), currentConnection, 0,
		uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&info)), 0)
	if result != 0 || info == nil {
		return CampusUnknown
	}
	defer freeMemory.Call(uintptr(unsafe.Pointer(info)))
	if uintptr(size) < unsafe.Sizeof(*info) || info.State != 1 || info.Length == 0 || info.Length > 32 {
		return CampusUnknown
	}
	if string(info.SSID[:info.Length]) == "GXU-WLAN" {
		return CampusWiFi
	}
	return OtherWiFi
}
