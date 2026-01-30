package ping

import (
	"testing"
	"time"
)

func TestICMP2(t *testing.T) {
	icmp, err := NewPinger(NetworkIPv4ICMP, "", []byte("gogogogogogogogo"))
	if nil != err {
		t.Error(err)
		return
	}

	// 启动接收协程
	ch := make(chan *PingResult, 1)
	go func() {
		err := icmp.RunRecv(func(result *PingResult) {
			ch <- result
		})
		if err != nil {
			t.Logf("RunRecv error: %v", err)
		}
	}()

	err = icmp.Send("127.0.0.1", nil)
	if nil != err {
		t.Error(err)
		return
	}

	// 等待接收回复
	select {
	case result := <-ch:
		t.Logf("Received reply from %v, ID: %d, Seq: %d", result.Addr, result.ID, result.SeqNum)
	case <-time.After(1 * time.Second):
		t.Error("Timeout waiting for reply")
		return
	}

	err = icmp.Send("127.0.0.1", nil)
	if nil != err {
		t.Error(err)
		return
	}

	// 等待接收回复
	select {
	case result := <-ch:
		t.Logf("Received reply from %v, ID: %d, Seq: %d", result.Addr, result.ID, result.SeqNum)
	case <-time.After(1 * time.Second):
		t.Error("Timeout waiting for reply")
		return
	}

	// 关闭 Pinger
	icmp.Close()
}
