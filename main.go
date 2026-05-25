package main

import (
	"flag"
	"fmt"
	"net"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

type Result struct {
	Host     string
	Port     int
	Status   string
	RTT      time.Duration
	Error    error
}

func checkTCP(host string, port int, timeout time.Duration) Result {
	start := time.Now()
	addr := net.JoinHostPort(host, fmt.Sprintf("%d", port))
	conn, err := net.DialTimeout("tcp", addr, timeout)
	rtt := time.Since(start)

	result := Result{
		Host:   host,
		Port:   port,
		RTT:    rtt,
		Status: "通",
		Error:  err,
	}

	if err != nil {
		result.Status = "断"
	} else {
		conn.Close()
	}

	return result
}

func printResults(results []Result) {
	fmt.Printf("\n%s\n", time.Now().Format("2006-01-02 15:04:05"))
	fmt.Println(strings.Repeat("-", 60))
	fmt.Printf("%-20s %-8s %-8s %s\n", "HOST", "PORT", "STATUS", "RTT")
	fmt.Println(strings.Repeat("-", 60))
	for _, r := range results {
		if r.Error != nil {
			fmt.Printf("%-20s %-8d %-8s %v (错误: %v)\n", r.Host, r.Port, r.Status, r.RTT, r.Error)
		} else {
			fmt.Printf("%-20s %-8d %-8s %v\n", r.Host, r.Port, r.Status, r.RTT)
		}
	}
	fmt.Println(strings.Repeat("-", 60))
}

func hasFailure(results []Result) bool {
	for _, r := range results {
		if r.Error != nil {
			return true
		}
	}
	return false
}

func runChecks(hosts []string, ports []int, timeout time.Duration) []Result {
	total := len(hosts) * len(ports)
	resultsChan := make(chan Result, total)

	for _, host := range hosts {
		for _, port := range ports {
			go func(h string, p int) {
				resultsChan <- checkTCP(h, p, timeout)
			}(host, port)
		}
	}

	results := make([]Result, 0, total)
	for i := 0; i < total; i++ {
		results = append(results, <-resultsChan)
	}

	return results
}

func main() {
	hostsFlag := flag.String("hosts", "", "要检测的域名列表，用逗号分隔")
	timeoutFlag := flag.Int("timeout", 3, "超时时间（秒），默认3秒")
	intervalFlag := flag.Int("interval", 0, "持续检测间隔（秒），0表示只检测一次")

	flag.Parse()

	if *hostsFlag == "" {
		fmt.Println("错误: 必须指定 --hosts 参数")
		flag.Usage()
		os.Exit(1)
	}

	hosts := strings.Split(*hostsFlag, ",")
	for i := range hosts {
		hosts[i] = strings.TrimSpace(hosts[i])
	}

	ports := []int{80, 443}
	timeout := time.Duration(*timeoutFlag) * time.Second
	interval := time.Duration(*intervalFlag) * time.Second

	if interval > 0 {
		fmt.Printf("持续检测模式，每 %d 秒刷新一次，按 Ctrl+C 退出\n", *intervalFlag)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT)
		defer signal.Stop(sigCh)

		var lastResults []Result
		for {
			lastResults = runChecks(hosts, ports, timeout)
			printResults(lastResults)

			select {
			case <-ticker.C:
				continue
			case <-sigCh:
				fmt.Println("\n检测结束")
				if hasFailure(lastResults) {
					os.Exit(1)
				}
				os.Exit(0)
			}
		}
	} else {
		results := runChecks(hosts, ports, timeout)
		printResults(results)
		if hasFailure(results) {
			os.Exit(1)
		}
		os.Exit(0)
	}
}
