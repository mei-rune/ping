//go:build linux

package ping

import (
	"testing"
	"time"
)

func TestPrivilegedPinger(t *testing.T) {
	// 测试特权模式的 Pinger
	icmp, err := NewPrivilegedPinger(4, "", []byte("gogogogogogogogo"))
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
		t.Logf("Privileged Pinger: Received reply from %v, ID: %d, Seq: %d", result.Addr, result.ID, result.SeqNum)
	case <-time.After(1 * time.Second):
		t.Error("Privileged Pinger: Timeout waiting for reply")
		return
	}
	
	// 关闭 Pinger
	icmp.Close()
}

func TestUnprivilegedPinger(t *testing.T) {
	// 测试非特权模式的 Pinger
	icmp, err := NewUnprivilegedPinger(4, "", []byte("gogogogogogogogo"))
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
		t.Logf("Unprivileged Pinger: Received reply from %v, ID: %d, Seq: %d", result.Addr, result.ID, result.SeqNum)
	case <-time.After(1 * time.Second):
		t.Error("Unprivileged Pinger: Timeout waiting for reply")
		return
	}
	
	// 关闭 Pinger
	icmp.Close()
}
