package rex

import (
	"net"
	"strings"
)

// privateIPv4 returns the address of this machine that devices on its
// local network reach it by: the default route's when that is a private
// one, else the first private address of an interface that is neither a
// tunnel, a bridge nor a virtual machine's. "" when it has none.
// Tests replace it.
var privateIPv4 = privateIPv4Of

func privateIPv4Of() string {
	type cand struct {
		ip   net.IP
		name string
	}
	ifs, err := net.Interfaces()
	if err != nil {
		return ""
	}
	var cands []cand
	for _, ifc := range ifs {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			n, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := n.IP.To4()
			if ip4 == nil || !n.IP.IsPrivate() {
				continue
			}
			cands = append(cands, cand{ip4, ifc.Name})
		}
	}
	if len(cands) == 0 {
		return ""
	}
	// The address the default route uses wins, when it is one of these
	// on a real interface: that is where the machine is, on the network
	// its other devices are too.
	if out := outboundIPv4(); out != "" {
		for _, c := range cands {
			if c.ip.String() == out && !virtualInterfaceName(c.name) {
				return out
			}
		}
	}
	for _, c := range cands {
		if !virtualInterfaceName(c.name) {
			return c.ip.String()
		}
	}
	return cands[0].ip.String()
}

// outboundIPv4 is the local address of the default route: a UDP dial
// sends nothing, and the kernel picks the address it would leave by.
func outboundIPv4() string {
	c, err := net.Dial("udp4", "8.8.8.8:53")
	if err != nil {
		return ""
	}
	defer c.Close()
	if u, ok := c.LocalAddr().(*net.UDPAddr); ok {
		if ip4 := u.IP.To4(); ip4 != nil {
			return ip4.String()
		}
	}
	return ""
}

// virtualInterfaceName tells interfaces of tunnels, bridges and virtual
// machines, which are not the local network other devices reach.
func virtualInterfaceName(name string) bool {
	n := strings.ToLower(name)
	for _, p := range []string{"loopback", "vethernet", "tailscale", "wg", "tun", "tap", "utun", "bridge", "vmnet", "vboxnet", "docker", "veth", "awdl", "llw", "anpi", "gif", "stf", "hyper-v", "vmware", "virtualbox", "npcap", "bluetooth"} {
		if strings.HasPrefix(n, p) {
			return true
		}
	}
	return false
}
