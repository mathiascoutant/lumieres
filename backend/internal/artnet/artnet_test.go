package artnet

import (
	"context"
	"net"
	"testing"
	"time"
)

// The gateway answers over IPv6 when an iPhone shares its connection.
func TestNodeFoundOverIPv6ThenIPv4Preferred(t *testing.T) {
	s, err := New()
	if err != nil {
		t.Fatal(err)
	}
	if s.conn6 == nil {
		t.Skip("no IPv6 here")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go s.listen(ctx, s.conn)
	go s.listen(ctx, s.conn6)

	reply := make([]byte, 239)
	copy(reply, header)
	reply[8], reply[9] = byte(opPollReply&0xff), byte(opPollReply>>8)
	copy(reply[26:], "Lumieres DMX")
	answer := func(network, host string, to *net.UDPConn) {
		t.Helper()
		conn, err := net.DialUDP(network, nil, &net.UDPAddr{IP: net.ParseIP(host), Port: to.LocalAddr().(*net.UDPAddr).Port})
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		if _, err := conn.Write(reply); err != nil {
			t.Fatal(err)
		}
	}
	wait := func(want string) {
		t.Helper()
		for range 100 {
			if s.Status().NodeIP == want {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("node %q, want %q", s.Status().NodeIP, want)
	}
	answer("udp6", "::1", s.conn6)
	wait("::1")
	answer("udp4", "127.0.0.1", s.conn)
	wait("127.0.0.1")
}
