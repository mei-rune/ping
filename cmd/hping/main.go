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
}

func main() {
	// 解析命令行参数
	var (
		count    int
		interval time.Duration
		timeout  time.Duration
		network  string
	)

	flag.IntVar(&count, "c", 4, "发送 ping 请求的数量")
	flag.DurationVar(&interval, "i", 1*time.Second, "发送 ping 请求的间隔")
	flag.DurationVar(&timeout, "t", 5*time.Second, "ping 请求的超时时间")
	flag.StringVar(&network, "n", ping.NetworkIPv4ICMP, "使用的网络类型")
	flag.Parse()

	// 获取要 ping 的 IP 地址列表
	ipStrings := flag.Args()
	if len(ipStrings) == 0 {
		fmt.Fprintln(os.Stderr, "错误: 请指定至少一个 IP 地址")
		flag.Usage()
		os.Exit(1)
	}

	// 验证网络类型
	if network != ping.NetworkIPv4ICMP && network != ping.NetworkIPv6ICMP && network != ping.NetworkIPv4UDP && network != ping.NetworkIPv6UDP {
		fmt.Fprintln(os.Stderr, "错误: 不支持的网络类型")
		os.Exit(1)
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

	// 创建 Pinger
	pinger, err := ping.NewPinger(network, "", nil)
	if err != nil {
		log.Fatalf("创建 Pinger 失败: %v", err)
	}

	// 创建通道
	resultCh := make(chan *ping.PingResult, 100)
	// 创建 NoblockWithChan
	noblock := ping.NewNoblockWithChan(resultCh)

	// 启动接收协程
	go func() {
		err := pinger.RunRecv(noblock.OnRecv)
		if err != nil {
			log.Printf("RunRecv 错误: %v", err)
		}
	}()

	// 启动处理结果协程
	go func() {
		for result := range resultCh {
			ipStr := result.Addr.String()
			if info, ok := ipInfos[ipStr]; ok {
				info.SuccessCount++
			}
		}
	}()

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
		close(resultCh)
	}()

	// 等待发送完成
	time.Sleep(time.Duration(count)*interval + timeout + 1*time.Second)

	// 统计结果
	for ipStr, info := range ipInfos {
		elapsed := time.Since(info.Start)
		fmt.Printf("\n--- %s ping 统计 ---\n", ipStr)
		fmt.Printf("%d 个包发送, %d 个包接收, %.1f%% 丢失\n", info.Count, info.SuccessCount, float64(info.Count-info.SuccessCount)/float64(info.Count)*100)
		if info.SuccessCount > 0 {
			fmt.Printf("往返时间: 平均 = %v\n", elapsed/time.Duration(info.SuccessCount))
		}
	}
}
