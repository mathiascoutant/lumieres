// Package announce gives the server a fixed name on the local network, so that the
// app finds it on any Wi-Fi without typing an address.
package announce

import (
	"context"
	"log"
	"net"
	"os/exec"
	"strconv"
	"time"
)

// Host is the name the app looks for by default.
const Host = "lumieres.local"

const checkEvery = 10 * time.Second

// Run keeps Host pointing at this Mac until ctx ends, through macOS's own Bonjour.
// The Mac may change network while the server runs.
func Run(ctx context.Context, port int) {
	if _, err := exec.LookPath("dns-sd"); err != nil {
		log.Printf("annonce : dns-sd absent, l'adresse du serveur devra être tapée dans l'app")
		return
	}
	ticker := time.NewTicker(checkEvery)
	defer ticker.Stop()
	var current string
	ended := make(chan struct{}, 1)
	stop := func() {}
	defer func() { stop() }()
	for {
		if ip := LocalIP(); ip != current {
			stop()
			stop, current = func() {}, ip
			if ip != "" {
				stop = register(ctx, ip, port, ended)
				log.Printf("annonce : http://%s:%d (%s)", Host, port, ip)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ended:
			current = "" // registered again at the next check
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		case <-ticker.C:
		}
	}
}

// register runs dns-sd in the background. ended is told when it dies by itself.
func register(ctx context.Context, ip string, port int, ended chan<- struct{}) (stop func()) {
	rctx, cancel := context.WithCancel(ctx)
	cmd := exec.CommandContext(rctx, "dns-sd", "-P", "Lumieres", "_lumieres._tcp", "local", strconv.Itoa(port), Host, ip)
	if err := cmd.Start(); err != nil {
		log.Printf("annonce : %v", err)
		return cancel
	}
	done := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		if rctx.Err() == nil {
			select {
			case ended <- struct{}{}:
			default:
			}
		}
		close(done)
	}()
	return func() {
		cancel()
		<-done
	}
}

// translated holds the IPv4 addresses a device gives itself on a network that is really
// IPv6 only, such as an iPhone sharing its connection (RFC 7335). Every device there has
// the same one: it leads nowhere on the local network.
var translated = net.IPNet{IP: net.IPv4(192, 0, 0, 0).To4(), Mask: net.CIDRMask(29, 32)}

// LocalIP is the address of this Mac on the local network, "" when it has none.
func LocalIP() string {
	// No packet is sent, this only picks the route.
	if conn, err := net.Dial("udp4", "8.8.8.8:80"); err == nil {
		defer conn.Close()
		ip := conn.LocalAddr().(*net.UDPAddr).IP
		if !translated.Contains(ip) {
			return ip.String()
		}
		return linkLocal(ip)
	}
	// A network without internet has no such route: take its private address.
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsPrivate() {
			return n.IP.String()
		}
	}
	return ""
}

// linkLocal is the IPv6 address of the interface holding ip that its neighbours reach
// directly, even when the network has no internet.
func linkLocal(ip net.IP) string {
	ifaces, _ := net.Interfaces()
	for _, iface := range ifaces {
		addrs, _ := iface.Addrs()
		var found string
		holds := false
		for _, a := range addrs {
			n, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			if n.IP.Equal(ip) {
				holds = true
			} else if n.IP.To4() == nil && n.IP.IsLinkLocalUnicast() {
				found = n.IP.String()
			}
		}
		if holds {
			return found
		}
	}
	return ""
}
