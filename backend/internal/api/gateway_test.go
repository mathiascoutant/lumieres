package api

import (
	"net/url"
	"testing"
)

func TestHostURL(t *testing.T) {
	for ip, want := range map[string]string{"192.168.1.20": "192.168.1.20", "fe80::1%en0": "fe80::1%en0"} {
		u, err := url.Parse(hostURL(ip) + "/rdm/scan")
		if err != nil || u.Hostname() != want {
			t.Errorf("%s: %v, %v", ip, u, err)
		}
	}
}
