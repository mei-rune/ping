//go:build linux

package ping

// NewPrivilegedPinger 创建一个使用特权模式的 Pinger
func NewPrivilegedPinger(ipVersion int, laddr string, echo []byte) (*Pinger, error) {
	network := NetworkIPv4ICMP
	if ipVersion == 6 {
		network = NetworkIPv6ICMP
	}
	return NewPinger(network, laddr, echo)
}

// NewUnprivilegedPinger 创建一个使用非特权模式的 Pinger
func NewUnprivilegedPinger(ipVersion int, laddr string, echo []byte) (*Pinger, error) {
	network := NetworkIPv4UDP
	if ipVersion == 6 {
		network = NetworkIPv6UDP
	}
	return NewPinger(network, laddr, echo)
}
