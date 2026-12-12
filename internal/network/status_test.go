package network

import (
	"net"
	"testing"
)

func TestAddress(t *testing.T) {
	for raw, want := range map[string]bool{"127.0.0.1": false, "169.254.0.7": false, "fe80::1": false, "::": false, "192.168.1.4": true, "fd00::1": true} {
		t.Run(raw, func(t *testing.T) {
			if got := hasAddress([]net.Addr{&net.IPNet{IP: net.ParseIP(raw)}}); got != want {
				t.Fatalf("got %v", got)
			}
		})
	}
	if hasAddress(nil) {
		t.Fatal("missing address")
	}
}

func TestPreferCampusOverOtherInternet(t *testing.T) {
	for _, a := range []Access{WaitingIP, LocalOnly, Portal, Unknown} {
		campus := Status{CampusWiFi, a}
		other := Status{CampusUnknown, Internet}
		if prefer(campus, other) != campus || prefer(other, campus) != campus {
			t.Errorf("lost campus signal %s", a)
		}
	}
}

func TestPreferReachableLinkWithoutKnownCampus(t *testing.T) {
	down := Status{CampusUnknown, Disconnected}
	other := Status{OtherWiFi, Internet}
	if prefer(down, other) != other || prefer(other, down) != other {
		t.Fatal("ignored live interface")
	}
}

func TestInspectLocalInterfaces(t *testing.T) {
	if s := Inspect(); s.Access == "" || s.Campus == "" {
		t.Fatalf("empty result: %+v", s)
	}
}
