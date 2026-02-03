package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"time"

	"github.com/mei-rune/ping"
)

// IPInfo 存储每个 IP 地址的信息和结果
type IPInfo struct {
	IP           net.IP
	Count        int
	SuccessCount int
	Start        time.Time
	Elapsed      time.Duration
}

func main() {
	// 解析命令行参数
	var (
		count    int
		interval time.Duration
		timeout  time.Duration
		network  string
		laddr string
	)

	flag.IntVar(&count, "c", 4, "发送 ping 请求的数量")
	flag.DurationVar(&interval, "i", 1*time.Second, "发送 ping 请求的间隔")
	flag.DurationVar(&timeout, "t", 5*time.Second, "ping 请求的超时时间")
	flag.StringVar(&network, "n", ping.NetworkIPv4ICMP, "使用的网络类型")
	flag.StringVar(&laddr, "a", "", "ping 请求的本地地址")
	flag.Parse()

	// 获取要 ping 的 IP 地址列表
	ipStrings := flag.Args()
	if len(ipStrings) == 0 {
		fmt.Fprintln(os.Stderr, "错误: 请指定至少一个 IP 地址")
		flag.Usage()
		os.Exit(1)
	}

	// 创建 Pinger
	pinger, err := ping.NewPinger(network, laddr, nil)
	if err != nil {
		log.Fatalf("创建 Pinger 失败: %v", err)
	}

	// 解析 IP 地址
	ipInfos := make(map[string]*IPInfo)
	for _, ipStr := range ipStrings {
		ip := net.ParseIP(ipStr)
		if ip == nil {
			fmt.Fprintf(os.Stderr, "错误: 无效的 IP 地址: %s\n", ipStr)
			continue
		}
		ipInfos[ip.String()] = &IPInfo{
			IP:    ip,
			Count: count,
			Start: time.Now(),
		}
	}

	if len(ipInfos) == 0 {
		fmt.Fprintln(os.Stderr, "错误: 没有有效的 IP 地址")
		os.Exit(1)
	}

	var noblock ping.Noblock
	noblock.Callback = func(array []*ping.PingResult) {
		for _, result := range array {
			ipStr := result.Addr.String()
			if info, ok := ipInfos[ipStr]; ok {
				info.SuccessCount++
				info.Elapsed = time.Since(info.Start)
			} else {
				fmt.Println(ipStr)
			}
		}
	}

	// 启动发送协程
	go func() {
		for i := 0; i < count; i++ {
			for _, info := range ipInfos {
				err := pinger.SendWithIP(info.IP, nil)
				if err != nil {
					fmt.Printf("%s: 发送失败: %v\n", info.IP, err)
				} else {
					fmt.Printf("%s: 发送 ping 请求\n", info.IP)
				}
			}
			time.Sleep(interval)
		}

		// 等待所有回复或超时
		time.Sleep(timeout)
		pinger.Close()
	}()

	err = pinger.RunRecv(noblock.OnRecv)
	if err != nil {
		log.Printf("RunRecv 错误: %v", err)
	}
	// 统计结果
	for ipStr, info := range ipInfos {
		fmt.Printf("\n--- %s ping 统计 ---\n", ipStr)
		fmt.Printf("%d 个包发送, %d 个包接收, %.1f%% 丢失\n", info.Count, info.SuccessCount, float64(info.Count-info.SuccessCount)/float64(info.Count)*100)
		if info.SuccessCount > 0 {
			fmt.Printf("往返时间: 平均 = %v\n", info.Elapsed/time.Duration(info.SuccessCount))
		}
	}
}
