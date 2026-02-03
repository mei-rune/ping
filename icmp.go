package ping

import (
	"bytes"
	"errors"
	"fmt"
	"net"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
	"golang.org/x/net/ipv6"
)

var ResultPool = sync.Pool{New: func() interface{} {
	return &PingResult{}
}}

const (
	// Network types
	NetworkIPv4ICMP = "ip4:icmp"
	NetworkIPv6ICMP = "ip6:ipv6-icmp"
	NetworkIPv4UDP  = "udp4"
	NetworkIPv6UDP  = "udp6"

	// ICMP protocol numbers (from IANA)
	ProtocolICMP     = 1  // ICMPv4 protocol number
	ProtocolIPv6ICMP = 58 // ICMPv6 protocol number

	// ICMP types
	ICMP4_ECHO_REQUEST = ipv4.ICMPTypeEcho
	ICMP4_ECHO_REPLY   = ipv4.ICMPTypeEchoReply
	ICMP6_ECHO_REQUEST = ipv6.ICMPTypeEchoRequest
	ICMP6_ECHO_REPLY   = ipv6.ICMPTypeEchoReply
)

type PingResult struct {
	Addr      net.Addr
	ID        uint16
	SeqNum    uint16
	Bytes     []byte
	Err       error
	Timestamp time.Time
}

func (result *PingResult) SetRequestID(id uint32) {
	result.ID = uint16(id >> 16)
	result.SeqNum = uint16(id & 0xffff)
}

func (result *PingResult) GetRequestID() uint32 {
	id := uint32(result.ID) << 16
	id = id | uint32(result.SeqNum)
	return id
}

func Uint16ToUint32(high, low uint16) uint32 {
	id := uint32(high) << 16
	id = id | uint32(low)
	return id
}

func Uint32ToUint16(i uint32) (uint16, uint16) {
	return uint16(i >> 16), uint16(i & 0xffff)
}

type Pinger struct {
	network    string
	seqnum     uint16
	id         uint16
	echo       []byte
	conn       *icmp.PacketConn
	isClosed   int32
	isIPv6     bool
	proto      int
	privileged bool
}

func NewPinger(network, laddr string, echo []byte) (*Pinger, error) {
	if network != NetworkIPv4ICMP && network != NetworkIPv6ICMP && network != NetworkIPv4UDP && network != NetworkIPv6UDP {
		return nil, errors.New("unsupported network - " + network)
	}

	conn, err := icmp.ListenPacket(network, laddr)
	if err != nil {
		return nil, fmt.Errorf("ListenPacket(%q, %q) failed: %v", network, laddr, err)
	}

	if len(echo) == 0 {
		echo = bytes.Repeat([]byte("go"), 16)
	}

	isIPv6 := network == NetworkIPv6ICMP || network == NetworkIPv6UDP
	proto := ProtocolICMP
	if isIPv6 {
		proto = ProtocolIPv6ICMP
	}

	privileged := network == NetworkIPv4ICMP || network == NetworkIPv6ICMP

	icmp := &Pinger{
		network:    network,
		seqnum:     6145,
		id:         uint16(os.Getpid() & 0xffff),
		echo:       echo,
		conn:       conn,
		isClosed:   0,
		isIPv6:     isIPv6,
		proto:      proto,
		privileged: privileged,
	}
	return icmp, nil
}

func (pinger *Pinger) IsClose() bool {
	return atomic.LoadInt32(&pinger.isClosed) != 0
}

func (pinger *Pinger) Close() error {
	if atomic.CompareAndSwapInt32(&pinger.isClosed, 0, 1) {
		pinger.conn.Close()
	}
	return nil
}

func (pinger *Pinger) Send(raddr string, echo []byte) error {
	ra, err := net.ResolveIPAddr("ip", raddr)
	if err != nil {
		return fmt.Errorf("resolveIPAddr failed: %v", err)
	}
	return pinger.SendWithIPAddr(ra, pinger.id, pinger.seqnum, echo)
}

func (pinger *Pinger) SendWithIP(addr net.IP, echo []byte) error {
	return pinger.SendWithIPAddr(&net.IPAddr{IP: addr}, pinger.id, pinger.seqnum, echo)
}

func (pinger *Pinger) SendWithIPAddr(ra *net.IPAddr, id, seqnum uint16, echo []byte) error {
	pinger.seqnum++
	filler := echo
	if nil == filler {
		filler = pinger.echo
	}

	var msg icmp.Message
	msg.Code = 0
	msg.Body = &icmp.Echo{
		ID:   int(id),
		Seq:  int(seqnum),
		Data: filler,
	}
	if pinger.isIPv6 {
		msg.Type = ICMP6_ECHO_REQUEST
	} else {
		msg.Type = ICMP4_ECHO_REQUEST
	}

	data, err := msg.Marshal(nil)
	if err != nil {
		return fmt.Errorf("marshal failed: %v", err)
	}

	if pinger.privileged {
		_, err = pinger.conn.WriteTo(data, ra)
	} else {
		ua := &net.UDPAddr{
				IP: ra.IP,
				Port: 0,
			}
		_, err = pinger.conn.WriteTo(data, ua)
	}
	if err != nil {
		return fmt.Errorf("writeTo failed: %v", err)
	}
	return nil
}

func (pinger *Pinger) RunRecv(cb func(*PingResult)) error {
	defer pinger.Close()

	reply := make([]byte, 2048)
	for {
		l, ra, err := pinger.conn.ReadFrom(reply)
		if err != nil {
			if atomic.LoadInt32(&pinger.isClosed) != 0 {
				return nil
			}
			return err
		}

		msg, err := icmp.ParseMessage(pinger.proto, reply[:l])
		if err != nil {
			pingResult := ResultPool.Get().(*PingResult)
			pingResult.Err = err
			if pinger.privileged {
				pingResult.Addr = ra
			} else if ua, ok := ra.(*net.UDPAddr); ok {
				pingResult.Addr = &net.IPAddr{
					IP: ua.IP,
				}
			}
			pingResult.Timestamp = time.Now()

			cb(pingResult)
			continue
		}

		if pinger.isIPv6 {
			if msg.Type != ICMP6_ECHO_REPLY {
				// fmt.Println("====", msg.Type)
				continue
			}
		} else {
			if msg.Type != ICMP4_ECHO_REPLY {
				// fmt.Println("====", msg.Type)
				continue
			}
		}

		echo, ok := msg.Body.(*icmp.Echo)
		if !ok {
			// fmt.Println("====", msg.Type)
			continue
		}

		pingResult := ResultPool.Get().(*PingResult)
		pingResult.Err = nil

		if pinger.privileged {
			pingResult.Addr = ra
		} else if ua, ok := ra.(*net.UDPAddr); ok {
			pingResult.Addr = &net.IPAddr{
				IP: ua.IP,
			}
		}
		pingResult.ID = uint16(echo.ID)
		pingResult.SeqNum = uint16(echo.Seq)
		pingResult.Bytes = echo.Data
		pingResult.Timestamp = time.Now()

		cb(pingResult)
	}
}

type Noblock struct {
	LogPrint        func(msg string, args ...interface{})
	Callback        func(data []*PingResult)
	RunInThreadPool func(data []*PingResult, release func([]*PingResult))

	sending int32
	cached  []*PingResult
}

func (nb *Noblock) SetCallbackWithChan(c chan *PingResult) *Noblock {
	nb.Callback = func(data []*PingResult) {
		for _, pr := range data {
			c <- pr
		}
	}
	return nb
}

var ResultArrayPool = sync.Pool{New: func() interface{} {
	return make([]*PingResult, 0, 10)
}}

func (nb *Noblock) OnRecv(pingResult *PingResult) {
	if nb.cached == nil {
		nb.cached = ResultArrayPool.Get().([]*PingResult)
	}

	nb.cached = append(nb.cached, pingResult)

	if atomic.CompareAndSwapInt32(&nb.sending, 0, 1) {
		if nb.RunInThreadPool == nil {
			nb.RunInThreadPool = func(all []*PingResult, release func([]*PingResult)) {
				go func() {
					defer release(all)

					if nb.Callback != nil {
						nb.Callback(all)
					}
				}()
			}
		}
		nb.RunInThreadPool(nb.cached, func(all []*PingResult) {
			defer atomic.StoreInt32(&nb.sending, 0)

			if len(all) > 10 && nb.LogPrint != nil {
				nb.LogPrint("队列有点堵了 - ", len(all))
			}
			if cap(all) < 1024 {
				ResultArrayPool.Put(all[:0])
			}
		})

		nb.cached = ResultArrayPool.Get().([]*PingResult)
		if nb.cached != nil {
			nb.cached = nb.cached[:0]
		}
	}
}

func NewNoblockWithChan(c chan *PingResult) *Noblock {
	nb := &Noblock{}
	return nb.SetCallbackWithChan(c)
}

func InitNoblockWithChan(nb *Noblock, c chan *PingResult) *Noblock {
	return nb.SetCallbackWithChan(c)
}
